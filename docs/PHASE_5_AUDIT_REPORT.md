# PHASE 5 — AUDIT REPORT (Pra-implementasi)

**Bab: Audit laporan**  
**Tanggal audit:** 2026-11-24  
**Tujuan:** Dasar implementasi Phase 5 (Public Invitation Renderer & Publication) tanpa mengubah kode yang sudah berfungsi.

> Prinsip: mengaudit kode aktual, bukan asumsi. Tidak ada perubahan kode yang dilakukan dalam sesi audit ini.

---

## 1. Hasil audit awal

### 1.1 Kondisi repository

| Aspek | Status |
|---|---|
| Cabang aktif | `main` (1 commit di bawah baseline: `0de7ca0` "Complete invitation builder UX stabilization") |
| Branch terpisah | `origin/sukamoto-checkout-payment-system-f7952` — **identik** dengan `main` (diffstat kosong, merge PR sudah dibawa ke main) |
| Stack | Go 1.26, chi router, templ, SQLite (`modernc.org/sqlite`), SQLC, Goose, Tailwind CSS, vanilla JS |
| Build | `go build ./...` ✅ |
| Test | `go test ./...` ✅ (storage ok 23.269s, web ok 32.408s) |
| Go vet | ✅ lulus |
| ARM64 build | ✅ `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./cmd/sukamoto` — menghasilkan binary statis ~18 MB |
| CSS | `npm run css:build` ✅ (`app/static/css/app.css`, 23 KB) |
| Database | `app/data/sukamoto.db` — 7 migrasi diterapkan, 3 package, 5 template, 9 order, 2 admin user, 0 media/music track |

### 1.2 Data model aktual (13 modul builder)

Berdasarkan `app/internal/web/invitation_builder.go` (`invitation_module_specs`) dan `app/db/migrations/00007_invitation_builder.sql`, data draft disimpan dalam `orders.draft_data` (JSON) dengan struktur:

```json
{
  "schema_version": 1,
  "modules": {
    "basic": { "fields": { "bride_name": "", "bride_parent": "", "groom_name": "", "groom_parent": "" } },
    "cover":  { "fields": { "title": "", "subtitle": "", "cover_media_id": "" } },
    "quotes": { "fields": { "quote_text": "", "quote_source": "", "prayer": "", "quote_extra": "" } },
    "story":  { "fields": { "intro": "" }, "items": [ { "title": "", "date": "", "description": "", "media_id": "" } ] },
    "events": { "fields": {}, "items": [ { "name": "", "date": "", "start_time": "", "end_time": "", "timezone": "", "location": "", "address": "", "maps_url": "", "description": "" } ] },
    "gallery":{"fields": {}, "items": [ { "caption": "", "media_id": "" } ] },
    "video":  { "fields": {}, "items": [ { "title": "", "url": "" } ] },
    "music":  { "fields": { "enabled": "", "track_id": "", "media_id": "" } },
    "rsvp":   { "fields": { "enabled": "", "title": "", "description": "", "deadline": "", "max_guests": "" } },
    "guestbook":{ "fields": { "enabled": "", "title": "", "description": "", "moderation": "" } },
    "envelope":{ "fields": { "enabled": "", "bank_name": "", "account_holder": "", "account_number": "", "note": "" } },
    "greetings":{ "fields": { "enabled": "", "opening": "", "guest_name": "" } },
    "settings":{ "fields": { "slug": "", "background": "", "surface": "", "accent": "", "text": "", "heading_font": "", "body_font": "", "layout": "", "cover_style": "", "section_cover": "", "section_couple": "", "section_story": "", "section_events": "", "section_gallery": "", "section_rsvp": "", "section_gift": "" } }
  }
}
```

Daftar 13 modul:
1. `basic` — Informasi dasar (bride/groom + parents)
2. `cover` — Sampul (title, subtitle, cover_media_id)
3. `quotes` — Kutipan & doa (quote_text, quote_source, prayer, quote_extra)
4. `story` — Kisah pasangan (intro + item: title/date/description/media_id) — entitlement `couple_story`
5. `events` — Acara & lokasi (item: name/date/start_time/end_time/timezone/location/address/maps_url/description)
6. `gallery` — Galeri foto (item: caption/media_id)
7. `video` — Video (item: title/url youtube/vimeo)
8. `music` — Musik (enabled/track_id/media_id) — entitlement `background_music`
9. `rsvp` — Konfirmasi kehadiran (enabled/title/description/deadline/max_guests) — entitlement `rsvp_enabled`
10. `guestbook` — Buku tamu (enabled/title/description/moderation) — entitlement `guestbook_enabled`
11. `envelope` — Amplop digital (enabled/bank_name/account_holder/account_number/note) — entitlement `digital_envelope`
12. `greetings` — Ucapan tamu (enabled/opening/guest_name) — entitlement `guest_greeting`
13. `settings` — Tampilan & tautan (slug, colors, fonts, layout, cover_style, section_* x7)

Beberapa modul bersifat entitlement (tidak semua paket memilikinya): `story`, `music`, `rsvp`, `guestbook`, `envelope`, `greetings`, dan sebagian `settings` (customColors/customFonts/customLayout/customCover/customSections/customWording/customURL). Paket Silver punya entitlement: RSVP, Cerita pasangan, Galeri foto (+ background_music sesuai seed). Gold & Platinum punya semua fitur.

### 1.3 Mekanisme preview privat yang ada (fundasi renderer)

`app/internal/web/invitation_builder.go` + `app/internal/web/template_preview.go` + `app/internal/web/pages_invitation_builder.templ` + `app/internal/web/pages_invitation_builder_templ.go`:
- `handleInvitationPreview` (GET `/orders/{no}/preview`) → private preview (membutuhkan cookie akses pesanan).
- `invitationPreviewSample()` → membaca data draft menjadi `InvitationSample` (couple, story, events, gallery, video, greeting, rsvp, guestbook, envelope, musicURL, thumbnail).
- `applyInvitationPreviewSettings()` → menerapkan draft settings ke `PreviewConfig` (palet, tipografi, layout, cover_style, sections).
- `template_preview.go` `decodePreviewConfig()` → validasi konfigurasi template (hex color, font whitelist, layout, cover_style, sections, media path local).
- Templ `InvitationPreview()` + `InvitationSample` → shell rendering dengan variabel CSS custom (--preview-bg/surface/accent/text/heading/body).
- `builderModuleAvailable()` + `moduleIsComplete()` → entitlement & completeness.
- Section filtering: `story` dihapus kalau `!CoupleStory`, `rsvp` kalau `!RSVPEnabled`, `gift` kalau `!DigitalEnvelope`.

**Kesimpulan:** fondasi penampil publik (renderer template + sample builder + settings apply) **sudah ada**, tetapi dirancang khusus "private preview" — belum ada endpoint publik, belum ada publication management, belum ada slug → route.

---

## 2. Arsitektur yang digunakan (Phase 1–4.1)

```
app/
├── cmd/
│   ├── sukamoto/     # HTTP server (main.go) — config, storage, session, graceful shutdown
│   └── sukamoto-db/  # CLI: backup | restore | create-admin
├── db/
│   ├── migrations/   # 7 goose migrations (SQLite)
│   ├── query/        # SQLC source queries
│   └── generated/    # SQLC-generated typed query layer
├── internal/
│   ├── auth/         # scs session, bcrypt, CSRF, sqliteStore
│   ├── config/       # env config
│   ├── storage/      # SQLite repo (guest_orders.go, invitations.go, db.go, repo.go, guest_orders_test.go, invitations_test.go)
│   └── web/          # chi router (server.go), handlers (guest_orders.go, invitation_builder.go,
│                     #   admin_invitation.go, admin_music.go, template_preview.go, track_limiter.go,
│                     #   format.go, helpers.go), templ pages (.templ + _templ.go generated)
└── static/           # css/input.css → app.css, js/invitation-builder.js
```

**Route publik yang sudah ada** (internal/web/server.go):
`GET /` (landing), `/templates` (+filters/search/sort/pagination), `/templates/{id}` (detail), `/templates/{id}/use` (+POST), `/orders/{orderNumber}` (checkout ringkasan), `/orders/{orderNumber}/builder` (+/{module}) [+POST save, media upload/details/delete], `/orders/{orderNumber}/preview` (+media/{id}, music/{id}), `/orders/{orderNumber}/payment` (+POST), `/track` (+POST), `/track/{code}`.

**Route admin** (semua butuh admin role):
`/admin/login`, `/admin`, `/admin/music` (+POST upload/active), `/admin/orders` (+GET detail/{no}/invitation/{preview,media/{id},music/{id}}, POST review/status/notes), `/admin/payments/{id}/proof`(+POST approve/reject).

**Status yang berlaku (orders):**
- payment_status: `pending_payment` | `payment_submitted` | `payment_rejected` | `paid` | `refunded`
- work_status: `draft` | `waiting_payment` | `processing` | `published` | `expired` | `cancelled`

---

## 3. Temuan kritis & prioritas

### Kritis (blokir implementasi Phase 5)

| # | Temuan | Lokasi | Dampak |
|---|---|---|---|
| K1 | **Tidak ada route publik `/wedding/{slug}`**, belum ada handler pemuatan draft berdasarkan slug, dan tidak ada endpoint pembuatan/validasi slug. | `app/internal/web/server.go` (route table), `app/db/schema` (orders.invitation_slug ada tipe UNIQUE) | Implementasi Phase 5 tidak bisa dimulai tanpa handler ini. |
| K2 | **Tidak ada "publication status" terisolasi.** `work_status='published'` ada, tapi tidak ada UI/admin endpoint untuk menyalakan/menyalakan publikasi, tidak ada slug yang dipublikasikan, dan tidak ada validasi admin. | `app/internal/web/server.go`, `app/internal/storage/invitations.go` (tidak ada publication handler) | Phasa 5.3 (publication management) belum ada. |
| K3 | **Data draft yang dirender preview privat belum dipisah dari publik.** `handleInvitationPreview` menggunakan `getBuilderOrder()` → memerlukan cookie order access. Public renderer butuh `getPublishedOrderBySlug()` yang menjamin `work_status='published'` tanpa akses cookie. | `app/internal/web/invitation_builder.go` `getBuilderOrder()`, `app/internal/storage/invitations.go` `GetInvitationOrder()` | Riset ulang: publik renderer butuh loader baru, bukan mematok `getBuilderOrder`. |
| K4 | **Media public belum di-resolve dengan aman.** Saat ini media dilayankan lewat `/orders/{no}/builder/media/{id}` (butuh cookie) dan `/admin/orders/{no}/invitation/media/{id}` (admin). Public page butuh resolver yang mem-verifikasi publikasi + slug + media->order. | `app/internal/web/invitation_builder.go` `handleInvitationMedia()`, `app/internal/web/admin_invitation.go` | Risiko IDOR jika di-reuse tanpa validasi publikasi. |
| K5 | **No SEO metadata** pada preview privat (hanya `<title>` + `<meta name=description>`). Spec butuh Open Graph, canonical, theme-color, escape data. | `app/internal/web/layout.templ` | Perlu penambahan metadata tags di public renderer. |
| K6 | **Countdown belum ada** di renderer preview / template. Spec butuh countdown yang aman (tampil 0 kalau tanggal lewat). | `InvitationSample` (tidak ada countdown field), `InvitationPreview` templ | Perlu field baru di templ + logic render. |

### Sedang (penting, perlu diperbaiki)

| # | Temuan | Lokasi | Dampak |
|---|---|---|---|
| S1 | Public media resolver butuh *not expose other orders' media* — `GetInvitationMedia` mem-filter oleh `order_id`, tapi public resolver harus filter `order_number → published + slug`. | `app/db/query/invitations.sql` `GetInvitationMedia` (filter `WHERE id=? AND order_id=?`) | Solusi: query baru `GetPublishedMediaBySlug(slug, mediaID)` + public handler yang validasi slug & published status. |
| S2 | Preview privat tidak me-redaksi `reject_reason`/`internal_note` — seharusnya publik tidak pernah membacanya. Saat ini `GetGuestOrderByNumber` mem-parsing `reject_reason` ke `GuestOrder.RejectReason`, tapi internal notes tidak di-render di preview. Perlu memastikan publik renderer *tidak membaca* field ini. | `app/internal/storage/guest_orders.go` `GetGuestOrderByNumber` | Low risk (private preview), tapi publik handler harus khusus menyeleksi kolom. |
| S3 | `handleInvitationPreview` hanya validasi order access cookie — belum ada "published" check. Public handler harus memisahkan validasi (published + slug) dari private (order access). | `app/internal/web/invitation_builder.go` `getBuilderOrder()` | Riset ulang loader. |

### Ringan (quality / maintenance)

| # | Temuan | Lokasi | Dampak |
|---|---|---|---|
| L1 | `invitation-preview` menggunakan preview config dari template `config` (hardcode di DB) — public renderer harus menerima template config + draft settings; sudah ada mekanisme `applyInvitationPreviewSettings` (bisa dipakai ulang). | `app/internal/web/invitation_builder.go` `applyInvitationPreviewSettings` | Bisa dipakai, cek validasi color dari draft (sudah `configColor` whitelist). |
| L2 | `app.css` (Tailwind build) menggunakan design tokens dark/gold; public invitation needs a *separate* lighter "postcard" theme (S01/S02) — currently only `InvitationPreview` shell exists for private preview. | `app/static/css/input.css`, `app/internal/web/template_preview.go` `PreviewConfig`, `app/internal/web/pages_invitation_builder.templ` | Perlu theme CSS baru (ringan, mobile-first, postcard) + templ renderer baru. |
| L3 | `InvitationPreview` templ currently renders all sections from `config.Sections` + `sample` — for public, need to reuse same templ but route/loader changes + *no private media endpoints*. | `app/internal/web/template_preview.go` `InvitationPreview` | Modular: buat `public` package/theme renderer yang berbeda, memanggil template yang sama dengan mode public. |

---

## 4. Perbandingan draft vs publik (celah yang harus ditutup)

| Aspek | Draft (Private Builder) | Publik (/wedding/{slug}) |
|---|---|---|
| Akses | Cookie akses pesanan (32-byte hash) | Public, tidak ada cookie |
| Data | Draft data + internal notes + reject reason + review status | Hanya data terpublik: couple, story, events, gallery, video, rsvp, guestbook, envelope, music, settings (palette/fonts/layout) |
| Media | Private upload (`invitation-media/`) | Public media (uploads/public or published media) |
| Status | draft / waiting_payment / processing (work_status) | published (work_status + explicit publication toggle) |
| Token | `draft_access_hash` (32 bytes) — **harus TIDAK pernah keluar** | Tidak ada |
| Payment | `payment_status`, `proof` — **tidak boleh keluar** | Tidak ada |
| Slug | `invitation_slug` (UNIQUE) | Berfungsi sebagai route |
| Review | `invitation_review_status/note` | Tidak dirender |

---

## 5. Rekomendasi solusi (minimal, tanpa merubah stack)

1. **Bungkus public renderer** — buat `internal/web/public/` (atau `internal/invitation/public/`) yang memisahkan:
   - `loader.go`: `GetPublishedOrderBySlug(ctx, slug) (order, published bool, err)` — query di DB (new SQLC query + migration: UNIQUE index sudah ada di `orders.invitation_slug`).
   - `render.go`: `RenderPublicInvitation(w, r, order)` — memanggil templ `InvitationPublic` (mode public, no private links).
   - `media.go`: `ServePublicMedia(w, r, slug, mediaID)` — resolve media ID → order → verify published → serve file, 404/403 jika publikasi disabled/offline.
   - `middleware.go`: slug validation + normalization (trim, lowercase, punya hyphens) — existing `invitationSlugPattern` (3-32 lowercase alnum+hyphen) sudah cukup; tambahkan public check.
2. **Publication management** — tambahkan field `published_at` (TEXT, nullable) di `orders`? OR use `work_status='published'` + add `published_slug`? 
   *Saran minimum:* reuse existing `work_status` + *add* `admin_press_publish`? No — minimal: add `published_at` column (new goose migration 00008) and an admin route `/admin/orders/{no}/publish` (POST) that sets `work_status='published'`, `published_at=CURRENT_TIMESTAMP`, and generates/validates slug if empty. Also `/admin/orders/{no}/unpublish` (POST) sets `work_status='draft'` (or keep work_status but clear published_at). Actually, spec says "Undangan yang dinonaktifkan atau kedaluwarsa harus mengikuti status publikasi yang berlaku" — simplest: `published` (toggle on) vs `unpublished` (toggle off). Keep work_status for internal (processing/expired). 
   *Decision:* Add `published_at TEXT` (nullable) on orders; `GET /admin/orders/{no}/publish` sets `published_at=now` (requires payment verified + review ready); `POST /admin/orders/{no}/unpublish` sets `published_at=NULL`. Verify: payment verified (paid) + review status ready → publish allowed.
3. **Templ baru** — `internal/web/templ_invitation_public.templ` (or add to template_preview.go) `InvitationPublicPage` reusing `InvitationPreview` shell with public mode + SEO metadata + countdown. Use existing `PreviewConfig`/`InvitationSample` structures (public renderer reuses them, with extra fields: `publishedAt` for countdown logic).
4. **Route** — `GET /wedding/{slug}` (public); `POST /admin/orders/{orderNumber}/publish` + `POST /admin/orders/{orderNumber}/unpublish` (admin); `GET /admin/orders/{orderNumber}/publish/preview` (public preview with slug).
5. **Media resolver** — new SQLC query `GetPublishedMediaBySlug(slug, mediaID) → stored_name, mime_type, size_bytes, order_published`; public handler serves from `invitation-media/` (keep private dir) — for simplicity, public media = private media but *only* when published. Add upload to public? No — spec says don't move media to BLOB; keep private dir, but public handler serves *only published* orders' media.

**Batasan Phase 5 v1:** public renderer + publication management + route + media serving. RSVP/guestbook public save endpoints are OUT OF SCOPE (spec note: "Fitur RSVP dan Guestbook publik boleh disiapkan secara bertahap, tetapi jangan mengklaim operasional jika endpoint penyimpanan, validasi, keamanan, dan moderasinya belum selesai").

---

## 6. File baru yang diusulkan

| File | Isi |
|---|---|
| `app/internal/web/public_loader.go` | `GetPublishedOrderBySlug`, slug normalization, published check |
| `app/internal/web/public_media.go` | `ServePublicMedia` (slug+mediID → order → published → serve) |
| `app/internal/web/public_routes.go` | route registration (`/wedding/{slug}`, admin publish/unpublish) |
| `app/internal/storage/querier.go` (generated) | new SQLC queries (`GetPublishedOrderBySlug`, `GetPublishedMediaBySlug`) — generated by sqlc |
| `app/db/migrations/00008_publication.sql` | new table/column for publication control (published_at, publication feature flag) |
| `app/db/query/_public.sql` (sqlc) | GROUP of public queries |
| `app/internal/web/templ_invitation_public.templ` | Templ public renderer (reuse samples, adds SEO, countdown, public mode) |
| `app/internal/web/public_test.go` | Tests: published/unpublished 404, slug duplicate, media 404, slug validation |

---

## 7. Migration baru (usulan)

`00008_publication.sql`:
- Add `published_at TEXT` (nullable) to `orders` (only when publication feature is active; keep `work_status` for internal).
- Add `publication_status` check? Minimal: use `published_at IS NOT NULL` as published flag, `work_status` keeps internal state. New SQLC query: `GetPublishedOrderBySlug` joins orders where `invitation_slug=? AND published_at IS NOT NULL`.

Also consider: slug generation — admin sets slug at publish time; default = sanitized public name (English transliteration?) or user input. Spec mentions slugs like `ahmad-aisyah`. In code, `settings` module has `slug` field (custom_url entitlement). Public publication uses that slug; admin can edit at publish time. Validate: `invitationSlugPattern` (3-32, lowercase alnum+hyphen), UNIQUE constraint (new SQLC `IsSlugAvailable` already exists in `invitations.sql`), 404 if not found.

---

## 8. Route baru

| Method | Route | Handler | Opasitas |
|---|---|---|---|
| GET | `/wedding/{slug}` | `handlePublicInvitation` | Public (published only) |
| GET | `/wedding/{slug}/media/{mediaID}` | `handlePublicMedia` | Public (published only) |
| POST | `/admin/orders/{orderNumber}/publish` | `handleAdminPublish` | Admin (payment verified + review ready; sets published_at) |
| POST | `/admin/orders/{orderNumber}/unpublish` | `handleAdminUnpublish` | Admin (clears published_at) |
| GET | `/admin/orders/{orderNumber}/publish` | `handleAdminPublishPage` | Admin (show publish form + preview) |

---

## 9. Fitur yang berhasil (sudah ada, bisa dipakai)

- ✅ Draft & autosave (13 modules, versioning, conflict handling)
- ✅ 5 templates + 3 package entitlements (SQLite)
- ✅ Media secure upload (private dir, signature validation, 5 MiB)
- ✅ Music library (admin upload, active flag)
- ✅ Preview privat (private invitation preview, settings apply, section filtering)
- ✅ Payment flow (pending → submitted → verified/rejected)
- ✅ Admin review panel (status review: in_progress/revision_requested/ready)
- ✅ Tracking code (read-only, redacted logs)
- ✅ ARM64 build (CGO disabled)
- ✅ Temporary session DB, backup/restore CLI, admin user creation

---

## 10. Fitur yang belum selesai (Phase 5)

- ❌ Public invitation route `/wedding/{slug}`
- ❌ Publication management (admin toggle, slug)
- ❌ Public renderer (reuse preview shell, add SEO + countdown)
- ❌ Safe public media serving
- ❌ Slug validation & unique check API
- ❌ (Future) RSVP/guestbook public save
- ❌ (Future) Countdown component (can be in v1)

---

## 11. Hasil Testing

| Command | Hasil |
|---|---|
| `go test ./...` | ✅ storage ok (23.269s), web ok (32.408s) |
| `go build ./...` | ✅ |
| `go vet ./...` | ✅ lulus |
| `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./cmd/sukamoto` | ✅ static ARM64 binary (~18 MB) |
| `npm run css:build` | ✅ `app/static/css/app.css` |
| `go test -count=1 ./...` | Not yet run after this audit (pre-implementation baseline: `go test ./...` already passing) |

---

## 12. Potensi masalah keamanan (periksa saat implementasi)

1. **Public media IDOR** — URL `/wedding/{slug}/media/{id}` menggunakan media ID, bukan order-scoped. Handler wajib memaksa: `media.order_number == published_order.order_number` (query `GetPublishedMediaBySlug`).
2. **Slug enumeration** — 404 untuk slug tidak ditemukan *dan* untuk undangan tidak dipublikasikan harus konsisten (tidak membrane 200 vs 404).
3. **Token leakage** — `draft_access_hash` tidak boleh dibaca handler publik; `getPublishedOrderBySlug` hanya memilih kolom publik (order_number, public_name, template, price, work_status, published_at, slug, plus media). **Jangan** JOIN ke `payments.reject_reason` atau `orders.internal_note` di public query.
4. **Media file path traversal** — `safeInvitationStoredName` whitelist (`^[a-f0-9]{36}\.(jpg|png|webp|mp3|ogg)$` + `filepath.Base(name) == name`) sudah ada di `invitation_builder.go`; public media handler harus memakai yang sama.
5. **Cross-origin** — media app / public app; set `Cross-Origin-Opener-Policy`/`Cross-Origin-Embedder-Policy` opsional; jangan leak media ke domain lain tanpa CORS allowlist (for audio autoplay, OPA/COOP recommended).
6. **Metadata escape** — templ auto-escapes HTML; confirm no `template.HTMLEscaper` needed on `Title`/`Couple` etc (templ already escapes by default). The `InvitationSample` fields are injected via `{ }` templates → auto-escaped. Confirm no `SafeURL` misuse for user data (media URLs are server-generated).
7. **Rate limiting** — `/track` has per-IP rate limit; `/wedding/{slug}` public renderer should have a light GET rate limit (trackLimiter exists but only for `/track/` path). Add GET rate limit for `/wedding/` (spec: "Rate limiting untuk endpoint publik yang rawan disalahgunakan").

---

## 13. Instruksi menjalankan aplikasi (sebelum implementasi)

```sh
cd app
# build CSS
npm ci
npm run css:build

# build binary (host)
go build ./cmd/sukamoto

# build binary ARM64 (HG680P)
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/sukamoto-arm64 ./cmd/sukamoto

# seed admin (one-time)
SUKAMOTO_ADMIN_PASSWORD='***' go run ./cmd/sukamoto-db create-admin data/sukamoto.db 'Nama Admin' admin@example.com

# run
./sukamoto
# -> http://localhost:8080
```

---

## 14. Rekomendasi Phase 5.1

Setelah Phase 5 v1 (public renderer + publication) selesai:
1. **Phase 5.1** — RSVP publik save + guestbook publik save (backend + frontend draft + moderation). Scope: new tables `rsvp_answers`, `guestbook_entries`, public endpoints, validation, rate limit, moderation flags.
2. **Phase 5.2** — Countdown public component + SEO improvements + social sharing (WhatsApp share, OG image per order).
3. **Phase 5.3** — Mobile app / landing publish (spec earlier mentions `www.invite.sukamoto.web.id`; current `www.invite.sukamoto.web.id` is a placeholder domain; need DNS/HTTPS + canonical URL config for production).

---

*Audit disusun dari kode aktual di `/home/najin/MyLab/SUKAMOTOS/hadddint-code` (branch main). Tidak ada perubahan kode yang dilakukan. Buat laporan ini sebagai baseline sebelum implementasi Phase 5.*
