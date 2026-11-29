package storage

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"

	"github.com/sukamoto/app/db/generated"
)

var InvitationSlugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,30}[a-z0-9])$`)

// PublishedOrder is the subset of order data safe for public rendering.
// It deliberately excludes: draft_access_hash, reject_reason, internal_note,
// invitation_review_note, payment details, and admin review state.
type PublishedOrder struct {
	ID             int64
	OrderNumber    string
	PackageID      string
	PackageName    string
	TemplateID     string
	TemplateName   string
	TemplateConfig string
	InvitationSlug string
	WorkStatus     string
	PublishedAt    string
	ActivatedAt    string
	ExpiresAt      string
	RenewedAt      string
	PublicName     string
}

// PublishedOrderFromRow converts a SQLC public row into the public DTO.
func PublishedOrderFromRow(row generated.GetPublishedOrderBySlugRow) PublishedOrder {
	return PublishedOrder{
		ID:             row.ID,
		OrderNumber:    row.OrderNumber.String,
		PackageID:      row.PackageID,
		PackageName:    row.PackageName,
		TemplateID:     row.TemplateID,
		TemplateName:   row.TemplateName,
		TemplateConfig: row.TemplateConfig,
		InvitationSlug: row.InvitationSlug.String,
		WorkStatus:     row.WorkStatus,
		PublishedAt:    row.PublishedAt.String,
		ActivatedAt:    row.ActivatedAt.String,
		ExpiresAt:      row.ExpiresAt.String,
		RenewedAt:      row.RenewedAt.String,
		PublicName:     row.PublicName,
	}
}

// IsPublished reports whether the order is currently published.
func (o PublishedOrder) IsPublished() bool {
	return o.PublishedAt != ""
}

const activationWindowDays = 30

func (db *DB) ExpireDueInvitations(ctx context.Context) (int64, error) {
	tx, err := db.SQL.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `
		UPDATE orders
		SET work_status = 'expired',
		    published_at = NULL,
		    updated_at = CURRENT_TIMESTAMP
		WHERE work_status = 'published'
		  AND expires_at IS NOT NULL
		  AND expires_at <= datetime('now')`)
	if err != nil {
		return 0, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return rows, nil
}

func (db *DB) RenewInvitation(ctx context.Context, orderID int64, adminID int64) error {
	tx, err := db.SQL.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var paymentStatus, workStatus, expiresAt string
	err = tx.QueryRowContext(ctx,
		`SELECT payment_status, work_status, COALESCE(expires_at, '')
		 FROM orders WHERE id = ?`, orderID,
	).Scan(&paymentStatus, &workStatus, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if paymentStatus != "paid" || (workStatus != "expired" && workStatus != "published") {
		return ErrInvalidOrderTransition
	}

	baseExpression := "datetime('now', '+30 days')"
	if expiresAt != "" {
		baseExpression = `CASE WHEN datetime(expires_at) > datetime('now')
		                       THEN datetime(expires_at, '+30 days')
		                       ELSE datetime('now', '+30 days')
		                  END`
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE orders
		SET expires_at = `+baseExpression+`,
		    renewed_at = CURRENT_TIMESTAMP,
		    renewal_count = renewal_count + 1,
		    published_at = CASE WHEN work_status = 'expired' THEN CURRENT_TIMESTAMP ELSE published_at END,
		    activated_at = COALESCE(activated_at, CURRENT_TIMESTAMP),
		    work_status = 'published',
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = ?`, orderID)
	if err != nil {
		return err
	}
	if rows, err := result.RowsAffected(); err != nil || rows != 1 {
		if err != nil {
			return err
		}
		return ErrInvalidOrderTransition
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO order_status_history (
			order_id, actor_user_id, actor_type,
			old_payment_status, new_payment_status,
			old_work_status, new_work_status, note
		) VALUES (?, ?, 'admin', 'paid', 'paid', ?, 'published', 'Masa aktif undangan diperpanjang 30 hari.')`,
		orderID, adminID, workStatus); err != nil {
		return err
	}
	return tx.Commit()
}

// NormalizeSlug validates and normalizes a public slug.
// Accepts 3-32 lowercase alphanumeric characters and hyphens only.
func NormalizeSlug(raw string) (string, bool) {
	slug := strings.ToLower(strings.TrimSpace(raw))
	if len(slug) < 3 || len(slug) > 32 {
		return "", false
	}
	if !InvitationSlugPattern.MatchString(slug) {
		return "", false
	}
	return slug, true
}
