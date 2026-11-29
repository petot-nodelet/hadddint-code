-- Name queries use the SQLC convention: GetPublishedOrderBySlug, GetPublishedMediaBySlug.
-- These return ONLY public fields. Do not join to payments/reject_reason/internal_note.

-- name: GetPublishedOrderBySlug :one
SELECT o.id,
       o.order_number,
       o.package_id,
       p.name AS package_name,
       o.template_id,
       t.name AS template_name,
       t.config AS template_config,
       o.invitation_slug,
       o.work_status,
       o.published_at,
       o.activated_at,
       o.expires_at,
       o.renewed_at,
       o.public_name
FROM orders AS o
JOIN packages AS p ON p.id = o.package_id
JOIN templates AS t ON t.id = o.template_id
WHERE o.invitation_slug = ? AND o.published_at IS NOT NULL
  AND o.work_status = 'published'
  AND o.payment_status = 'paid'
  AND o.activated_at IS NOT NULL
  AND o.expires_at IS NOT NULL
  AND o.expires_at > datetime('now')
LIMIT 1;

-- name: GetPublishedMediaBySlug :one
SELECT m.id,
       m.order_id,
       m.media_type,
       m.stored_name,
       m.mime_type,
       m.size_bytes,
       m.caption,
       m.sort_order,
       m.created_at
FROM invitation_media AS m
JOIN orders AS o ON o.id = m.order_id
WHERE o.invitation_slug = ? AND o.published_at IS NOT NULL
  AND o.work_status = 'published'
  AND o.payment_status = 'paid'
  AND o.activated_at IS NOT NULL
  AND o.expires_at IS NOT NULL
  AND o.expires_at > datetime('now')
  AND m.id = ?
LIMIT 1;
