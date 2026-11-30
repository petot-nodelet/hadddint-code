# REPORT.md — Laporan Bug Hunting
## SUKAMOTO INVINITE

**Target kode:** `hadddint-code.zip` (sesuai PRD SUKAMOTO INVINITE v1.0)
**Target live:** `https://hunt-hottest-neon-generic.trycloudflare.com` (tidak bisa diuji langsung — lihat Catatan Metodologi)
**Metodologi:** Static code audit menyeluruh terhadap source Go (`internal/`, `cmd/`, `db/`) dan artefak yang ikut terbundel dalam zip.

---

## Catatan Metodologi

Percobaan mengakses `https://hunt-hottest-neon-generic.trycloudflare.com` secara langsung **ditolak oleh `robots.txt` situs tersebut**, sehingga pengujian dinamis (live request) terhadap domain itu tidak dapat dilakukan dari sisi saya. Seluruh temuan di bawah berasal dari **audit kode sumber** yang diberikan (`hadddint-code.zip`), termasuk isi database SQLite dan folder upload yang ikut terbundel di dalamnya. Karena backend adalah satu binary Go monolitik yang sama persis dengan apa yang di-deploy (sesuai `PHASE_5_AUDIT_REPORT.md`: build ARM64 dari source ini), temuan pada kode = temuan pada aplikasi yang live.

---

## RINGKASAN EKSEKUTIF

Secara umum kualitas kode **jauh di atas rata-rata** untuk ukuran proyek ini: parameterized query di semua tempat, magic-byte validation untuk semua upload (gambar & audio), token akses tamu di-hash dengan SHA-256 + `subtle.ConstantTimeCompare`, harga selalu dihitung ulang di server, IDOR pada media/undangan sudah di-scope dengan benar ke `order_id`/slug/status publikasi, dan CSRF sudah diterapkan secara global.

Namun ditemukan **dua temuan kritis**:

| # | Temuan | Severity |
|---|---|---|
| 1 | **Tidak ada rate limiting / lockout pada `/admin/login`** → admin panel bisa di-brute-force tanpa batas | 🔴 **KRITIS** |
| 2 | **Kebocoran data produksi nyata (kredensial admin + bukti pembayaran pelanggan) ikut terbundel dalam arsip kode** yang diserahkan untuk audit | 🔴 **KRITIS** |

Ditambah beberapa temuan sedang (lihat Bagian 3).

---

## 1. TEMUAN KRITIS #1 — Tidak Ada Rate Limiting pada Login Admin

**Lokasi:** `app/internal/web/server.go` baris 100–101, `app/internal/web/guest_orders.go` fungsi `handleAdminLogin` (baris 76–93).

### Deskripsi

```go
r.Get("/admin/login", s.handleAdminLoginPage)
r.Post("/admin/login", s.handleAdminLogin)
```

```go
func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	email := strings.ToLower(strings.TrimSpace(r.PostForm.Get("email")))
	password := r.PostForm.Get("password")
	user, err := s.DB.GetUserByEmail(r.Context(), email)
	if errors.Is(err, storage.ErrNotFound) || (err == nil && (user.Role != auth.RoleAdmin || ... || !auth.CheckPassword(user.PasswordHash, password))) {
		s.renderAdminLogin(w, r, "Email atau password admin tidak valid.", http.StatusUnauthorized)
		return
	}
	...
}
```

Endpoint ini **tidak dibungkus middleware pembatas percobaan apa pun**. Bandingkan dengan `/track/{code}` (pencarian status pesanan tanpa akun) yang justru **sudah** dilindungi `trackLimiter` (10 percobaan/menit per IP, lihat `track_limiter.go`). Artinya tim developer *tahu* cara menerapkan rate limiting dan menerapkannya pada endpoint yang risikonya jauh lebih rendah (sekadar melihat status order), tapi **lupa menerapkannya pada endpoint yang risikonya tertinggi di seluruh aplikasi**: login administrator.

Karena fitur akun pelanggan sudah sengaja dihapus (`/register`, `/dashboard` return `410 Gone` — "Fitur akun pelanggan sudah tidak tersedia"), **satu-satunya pintu masuk berbasis password di seluruh aplikasi adalah `/admin/login`**. Siapa pun yang membobol endpoint ini mendapat akses penuh ke:

- Semua data pelanggan (nama, kontak/WhatsApp, email).
- Semua bukti pembayaran (`/admin/payments/{id}/proof`) — termasuk data finansial.
- Kemampuan menyetujui/menolak pembayaran (`ReviewGuestPayment`) — **fraud finansial langsung**: admin palsu bisa meng-approve pembayaran fiktif sehingga undangan dipublikasikan tanpa pembayaran nyata.
- Kemampuan publish/unpublish/renew undangan siapa saja.
- Audit log dan catatan internal pesanan.

### Pembuktian Konsep (PoC)

Secara logis (tidak diuji live karena `robots.txt`, lihat Catatan Metodologi), serangan berikut akan berhasil terhadap kode ini:

```bash
for pass in $(cat rockyou-subset.txt); do
  curl -s -c cookies.txt -b cookies.txt \
    -d "email=admin@sukamoto.local&password=${pass}&csrf_token=${TOKEN}" \
    https://TARGET/admin/login
done
```

Tidak ada:
- Pembatasan jumlah percobaan per IP atau per akun.
- Exponential backoff / lockout akun setelah N kegagalan.
- CAPTCHA atau tantangan tambahan.
- Delay buatan (artificial delay) yang menyamakan waktu respons sukses vs gagal.

Satu-satunya "hambatan" adalah biaya komputasi `bcrypt.CompareHashAndPassword` itu sendiri (~60–100 ms/percobaan single-thread) — tidak cukup untuk menahan serangan terdistribusi atau wordlist pendek/password lemah.

### Temuan tambahan terkait (user/email enumeration via timing)

```go
user, err := s.DB.GetUserByEmail(r.Context(), email)
if errors.Is(err, storage.ErrNotFound) || (err == nil && (... || !auth.CheckPassword(user.PasswordHash, password))) {
```

Karena `bcrypt.CompareHashAndPassword` **hanya dipanggil jika email ditemukan**, respons untuk "email tidak terdaftar" akan jauh lebih cepat (tanpa hashing) dibanding "email terdaftar, password salah" (dengan hashing bcrypt ~60-100ms). Ini adalah **timing side-channel** yang memungkinkan penyerang mengenumerasi alamat email admin yang valid sebelum melakukan brute force password — memperburuk dampak temuan #1 di atas.

### Dampak

- **Account Takeover** admin tanpa batas percobaan.
- Begitu satu akun admin jebol: akses penuh ke PII pelanggan, bukti pembayaran, dan kontrol penuh status pembayaran/publikasi undangan (fraud finansial).

### Pelanggaran terhadap requirement PRD sendiri

PRD bagian 13 (Keamanan), poin 4, secara eksplisit mensyaratkan:
> "Login dan registrasi memiliki rate limit."

Implementasi saat ini **tidak memenuhi requirement ini sendiri**.

### Rekomendasi Perbaikan

1. Terapkan rate limiter (pola yang sama seperti `trackLimiter`, atau idealnya lebih ketat) pada `POST /admin/login`, per-IP **dan** per-email yang dicoba.
2. Tambahkan lockout bertingkat per akun (mis. 5 gagal → tunda 1 menit, 10 gagal → tunda 15 menit), dicatat di DB agar bertahan antar-restart proses.
3. Samakan waktu respons antara "email tidak ditemukan" dan "password salah" (selalu panggil `bcrypt.CompareHashAndPassword` terhadap hash dummy bila user tidak ditemukan) untuk menutup timing side-channel.
4. Pertimbangkan 2FA untuk akun admin mengingat akun ini adalah satu-satunya pintu autentikasi di seluruh sistem.
5. Tambahkan audit log khusus untuk percobaan login gagal (bukan hanya aksi setelah login berhasil).

---

## 2. TEMUAN KRITIS #2 — Data Produksi Nyata Ikut Terbundel dalam Arsip yang Diserahkan untuk Audit

**Lokasi:** `hadddint-code/app/data/sukamoto.db`, `hadddint-code/app/data/uploads/payment-proofs/*.jpeg`

### Deskripsi

`.gitignore` proyek ini sebenarnya **sudah benar**:

```gitignore
# Local SQLite database & WAL files
app/data/*.db
app/data/*.db-shm
app/data/*.db-wal

# Local user uploads
app/data/uploads/
```

Artinya file-file ini **memang tidak pernah masuk ke Git** — ini bukan bug kode. Tetapi file-file lokal tersebut **ikut ter-zip dan diserahkan ke pihak ketiga (saya, sebagai bug hunter eksternal)** bersama kode sumber. Saat dibuka, database tersebut berisi **data produksi yang tampak nyata**, bukan data dummy:

```
(1, 'Senja-tani',           'sukanyamoto05@gmail.com', 'admin', 'active', '$2a$10$g1.G4e0lV1gw1.fobsprT.io0ejZfoTkkeQYicQxfBwn695DN31Ii')
(2, 'Sukamoto_invinite',    'rantauulung@gmail.com',   'admin', 'active', '$2a$10$0IxYtZhDbdd70xqmFXI28eAM3IYEoXgAf2JdqWZvQ0YxHvV7RGad2')
```

- **2 akun admin dengan alamat Gmail nyata** dan **bcrypt hash password asli** (bukan hash dummy/seed).
- Folder `app/data/uploads/payment-proofs/` berisi **file gambar bukti transfer pembayaran pelanggan asli** (`e6c2381b....jpeg`, `cf3b9da7....jpeg`).
- Database juga berisi baris `orders` sungguhan (nama pelanggan, kontak WhatsApp/email, status pembayaran) sesuai catatan di `docs/PHASE_5_AUDIT_REPORT.md` ("9 order, 2 admin user").

### Dampak

- **Kebocoran kredensial**: dua bcrypt hash password admin nyata kini berada di luar kendali tim (di tangan auditor/bug hunter eksternal). Jika salah satu password admin tersebut lemah atau dipakai ulang di tempat lain, hash ini bisa di-crack offline (jauh lebih cepat tanpa rate limit jaringan) atau dicocokkan dengan kebocoran password di layanan lain (credential stuffing berbasis email Gmail yang sama).
- **Kebocoran PII & data finansial pelanggan**: foto bukti transfer bank/QRIS pelanggan asli ikut terbuka ke pihak yang seharusnya hanya mengaudit *kode*, bukan *data pelanggan*.
- Ini melanggar semangat aturan PRD bagian 18, poin 11: **"Jangan memasukkan secret atau kredensial ke Git"** — meski secara teknis git aman, proses operasional *packaging/sharing* kode untuk audit/deploy jelas tidak aman karena menyertakan folder `data/` yang seharusnya tidak pernah ikut tersalin keluar dari server produksi/dev.

### Rekomendasi Perbaikan

1. **Segera**: rotasi (ganti) password kedua akun admin tersebut, dan audit log akses admin untuk periode setelah file ini dibagikan.
2. Buat prosedur baku untuk packaging kode (mis. script `scripts/package-for-review.sh` yang eksplisit meng-exclude `app/data/`) sehingga tidak bergantung pada kehati-hatian manual saat zip-and-share.
3. Tambahkan pre-commit/pre-package hook yang menolak proses archiving bila folder `app/data/*.db` atau `app/data/uploads/` terdeteksi di staging area.
4. Pertimbangkan mengenkripsi bukti pembayaran saat disimpan di disk (PRD bagian 12.7 sudah mensyaratkan backup terenkripsi — prinsip yang sama berlaku untuk data at rest secara umum).

---

## 3. TEMUAN TAMBAHAN (Sedang — untuk kelengkapan, bukan blocker)

### 3.1 Tidak ada penguncian akun per-user setelah N kegagalan beruntun
Berkaitan dengan #1 — bahkan dengan rate limit per-IP, penyerang dengan banyak IP (botnet/proxy) tetap bisa mencoba password terhadap satu email admin tanpa batas selama tidak melewati rate limit per-IP. Lockout per-akun (independen dari IP) tetap diperlukan sebagai lapisan kedua.

### 3.2 Admin login form tidak memiliki proteksi terhadap automated form-filling / bot sama sekali
Tidak ada honeypot field maupun CAPTCHA. Dikombinasikan dengan #1, ini mempermudah automated credential stuffing.

### 3.3 `requireRole` tidak membedakan sesi admin yang expired vs tidak ada
Ini minor — perilaku (redirect ke `/admin/login`) sudah benar secara fungsional, tidak ada bypass, hanya dicatat untuk kelengkapan audit.

---

## 4. YANG SUDAH BENAR (Positif — agar tidak dianggap tidak diperiksa)

Untuk konteks, hal-hal berikut diperiksa secara eksplisit dan **ditemukan aman**:

- **Harga tidak pernah dipercaya dari klien** — `CreateGuestOrder` selalu memuat ulang harga paket dari DB di server (`db.GetPackage`), sesuai requirement PRD 7.1.
- **IDOR pada media/undangan** — seluruh akses media builder (`getBuilderOrder`), media admin (`getAdminInvitation`), dan media publik (`GetPublishedMediaBySlug`) selalu di-scope ketat ke `order_id` atau kombinasi slug+status publikasi (`published_at IS NOT NULL AND work_status='published' AND payment_status='paid' AND expires_at > now()`).
- **Validasi file upload berbasis magic-bytes**, bukan sekadar ekstensi, untuk gambar (JPEG/PNG/WEBP) dan audio (MP3/OGG), dengan nama file acak 128-bit di server (`crypto/rand`), disimpan di luar akses publik langsung dan disajikan lewat handler yang mem-validasi MIME/`Content-Type` sekali lagi.
- **Token akses pesanan tamu** (`DraftAccessHash`) di-hash SHA-256 dan dibandingkan dengan `subtle.ConstantTimeCompare` (anti timing-attack), disimpan sebagai cookie `HttpOnly` + `SameSite=Strict`.
- **CSRF middleware global** di semua route POST, dengan `subtle.ConstantTimeCompare`.
- **SQL Injection**: seluruh query memakai parameter binding (SQLC generated code), tidak ditemukan string concatenation pada SQL mentah.
- **Harga payment code** (`allocatePaymentReference`) di-generate acak dan dicek keunikan untuk anti-collision antar transfer bank manual.

---

## PRIORITAS PERBAIKAN

1. 🔴 **Tambahkan rate limiting + lockout pada `/admin/login` SEKARANG JUGA** — ini satu-satunya pintu auth di seluruh sistem dan saat ini sepenuhnya terbuka untuk brute force.
2. 🔴 **Rotasi kedua password admin** yang bocor lewat `sukamoto.db` dalam arsip ini, dan perbaiki proses packaging/sharing kode.
3. 🟡 Tutup timing side-channel enumerasi email admin.
4. 🟡 Tambahkan lockout per-akun sebagai lapisan kedua di luar rate-limit per-IP.
