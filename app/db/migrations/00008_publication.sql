-- +goose Up
-- Publication management: tandai undangan yang sudah dipublikasikan.
-- published_at ditenagai admin via /admin/orders/{orderNumber}/publish.
-- Nilai NULL = belum dipublikasikan (ditampilkan sebagai draft/private).
ALTER TABLE orders ADD COLUMN published_at TEXT;

-- +goose Down
-- "Down" sederhana: trickle-undangan yang dipublikasikan (publikasi dihapus).
UPDATE orders SET published_at = NULL;
