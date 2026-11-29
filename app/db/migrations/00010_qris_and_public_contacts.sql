-- +goose Up
UPDATE payment_methods
SET account_number = 'ID1020037665285',
    account_holder = 'Griya Cellular',
    instructions = '1. Scan QRIS SUKAMOTO pada halaman ini. 2. Bayar tepat sesuai nominal termasuk tiga digit kode unik. 3. Simpan bukti pembayaran. 4. Unggah bukti pada halaman pesanan.'
WHERE id = 'qris';

-- +goose Down
UPDATE payment_methods
SET account_number = 'Statik SUKAMOTO',
    account_holder = 'PT SukaMoto Kreasi Digital',
    instructions = '1. Minta QR statis melalui WhatsApp resmi SUKAMOTO. 2. Bayar sesuai total menggunakan aplikasi apa pun. 3. Simpan tangkapan layar bukti bayar. 4. Unggah bukti pada halaman ini.'
WHERE id = 'qris';
