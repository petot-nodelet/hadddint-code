package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/sukamoto/app/db/generated"
	"github.com/sukamoto/app/internal/storage"
)

// PublicInvitationPageData is the payload for the public invitation renderer.
// It contains ONLY data intended to be published: order info, draft content,
// template config, generated sample, and safe URL resolvers.
type PublicInvitationPageData struct {
	Page           PageData
	Order          storage.PublishedOrder
	Draft          InvitationDraft
	Config         PreviewConfig
	Sample         InvitationSample
	Countdown      int64
	DaysUntilEvent int64
	HasCountdown   bool
	MediaURL       func(int64) string
	MusicURL       func(int64) string
	CanonicalURL   string
}

// handlePublicInvitation renders the public wedding invitation at /wedding/{slug}.
// A slug that is missing, malformed, or not published yields HTTP 404.
func (s *Server) handlePublicInvitation(w http.ResponseWriter, r *http.Request) {
	slug, ok := storage.NormalizeSlug(chi.URLParam(r, "slug"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if _, err := s.DB.ExpireDueInvitations(r.Context()); err != nil {
		s.fail(w, "expire invitation publications", err)
		return
	}

	row, err := s.DB.Queries.GetPublishedOrderBySlug(r.Context(), sql.NullString{String: slug, Valid: true})
	if errors.Is(err, sql.ErrNoRows) {
		var workStatus string
		var expiresAt sql.NullString
		lifecycleErr := s.DB.SQL.QueryRowContext(r.Context(), `
			SELECT work_status, expires_at
			FROM orders
			WHERE invitation_slug = ?`, slug).Scan(&workStatus, &expiresAt)
		if lifecycleErr == nil && (workStatus == "expired" ||
			(expiresAt.Valid && expiresAt.String != "" && expiresAt.String <= time.Now().UTC().Format("2006-01-02 15:04:05"))) {
			http.Error(w, "Masa aktif undangan telah berakhir.", http.StatusGone)
			return
		}
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, "load published order", err)
		return
	}
	order := storage.PublishedOrderFromRow(row)

	draftOrder, err := s.DB.GetInvitationOrder(r.Context(), order.OrderNumber)
	if errors.Is(err, storage.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, "load invitation draft", err)
		return
	}

	features, err := s.DB.GetInvitationFeatures(r.Context(), order.PackageID)
	if err != nil {
		s.fail(w, "load invitation features", err)
		return
	}

	decodedDraft, err := decodeInvitationDraft(draftOrder.DraftData)
	if err != nil {
		s.fail(w, "decode invitation draft", err)
		return
	}

	template := storage.Template{
		ID:         order.TemplateID,
		ConfigJSON: []byte(order.TemplateConfig),
	}
	config, err := decodePreviewConfig(template)
	if err != nil {
		s.fail(w, "decode template config", err)
		return
	}
	if err := applyInvitationPreviewSettings(&config, decodedDraft, features); err != nil {
		s.fail(w, "apply public invitation settings", err)
		return
	}

	mediaURL := func(mediaID int64) string {
		return "/wedding/" + slug + "/media/" + strconv.FormatInt(mediaID, 10)
	}
	musicURL := func(trackID int64) string {
		return "/wedding/" + slug + "/music/" + strconv.FormatInt(trackID, 10)
	}

	sample := invitationPreviewSample(draftOrder, decodedDraft, features, mediaURL, musicURL)

	countdown, hasCountdown := computeCountdown(decodedDraft, features)
	daysUntilEvent := int64(0)
	if hasCountdown {
		daysUntilEvent = countdown / 86400
	}

	page, err := BuildPageData(r, s.Auth, order.PublicName+" | SUKAMOTO", "Undangan pernikahan digital: "+order.PublicName)
	if err != nil {
		s.fail(w, "build public page data", err)
		return
	}

	canonical := ""
	if r.TLS != nil {
		canonical = "https://" + r.Host + "/wedding/" + url.PathEscape(slug)
	} else {
		canonical = "http://" + r.Host + "/wedding/" + url.PathEscape(slug)
	}
	page.Canonical = canonical
	data := PublicInvitationPageData{
		Page:           page,
		Order:          order,
		Draft:          decodedDraft,
		Config:         config,
		Sample:         sample,
		Countdown:      countdown,
		DaysUntilEvent: daysUntilEvent,
		HasCountdown:   hasCountdown,
		MediaURL:       mediaURL,
		MusicURL:       musicURL,
		CanonicalURL:   canonical,
	}

	s.render(w, r, http.StatusOK, InvitationPublicPage(data))
}

// handlePublicMedia serves a published order's media by slug + media ID.
// The media is only served when the order is published and the slug matches.
func (s *Server) handlePublicMedia(w http.ResponseWriter, r *http.Request) {
	slug, ok := storage.NormalizeSlug(chi.URLParam(r, "slug"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if _, err := s.DB.ExpireDueInvitations(r.Context()); err != nil {
		s.fail(w, "expire invitation publications", err)
		return
	}
	mediaID, err := strconv.ParseInt(chi.URLParam(r, "mediaID"), 10, 64)
	if err != nil || mediaID < 1 {
		http.NotFound(w, r)
		return
	}

	media, err := s.DB.Queries.GetPublishedMediaBySlug(r.Context(), generated.GetPublishedMediaBySlugParams{InvitationSlug: sql.NullString{String: slug, Valid: true}, ID: mediaID})
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, "load public media", err)
		return
	}
	if !safeInvitationStoredName(media.StoredName) || s.DB.UploadDir == "" {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(s.DB.UploadDir, "invitation-media", media.StoredName)
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, "open public media", err)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", media.MimeType)
	w.Header().Set("Content-Length", strconv.FormatInt(media.SizeBytes, 10))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "inline")
	if _, err := io.CopyN(w, file, media.SizeBytes); err != nil && !errors.Is(err, io.EOF) {
		s.fail(w, "serve public media", err)
	}
}

// handlePublicMusic serves an active music track only while its order slug is published.
func (s *Server) handlePublicMusic(w http.ResponseWriter, r *http.Request) {
	slug, ok := storage.NormalizeSlug(chi.URLParam(r, "slug"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if _, err := s.DB.ExpireDueInvitations(r.Context()); err != nil {
		s.fail(w, "expire invitation publications", err)
		return
	}
	trackID, err := strconv.ParseInt(chi.URLParam(r, "trackID"), 10, 64)
	if err != nil || trackID < 1 {
		http.NotFound(w, r)
		return
	}
	var storedName, mimeType string
	var sizeBytes int64
	err = s.DB.SQL.QueryRowContext(r.Context(), `
		SELECT mt.stored_name, mt.mime_type, mt.size_bytes
		FROM music_tracks mt
		JOIN orders o ON o.invitation_slug = ? AND o.published_at IS NOT NULL
		    AND o.work_status = 'published' AND o.payment_status = 'paid'
		WHERE mt.id = ? AND mt.is_active = 1
		LIMIT 1`,
		slug, trackID,
	).Scan(&storedName, &mimeType, &sizeBytes)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, "load public music", err)
		return
	}
	if !safeInvitationStoredName(storedName) || s.DB.UploadDir == "" {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(s.DB.UploadDir, "music-library", storedName)
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, "open public music", err)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Length", strconv.FormatInt(sizeBytes, 10))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "inline")
	if _, err := io.CopyN(w, file, sizeBytes); err != nil && !errors.Is(err, io.EOF) {
		s.fail(w, "serve public music", err)
	}
}

// --- Publication management (admin) ---

func (s *Server) handleAdminPublishPage(w http.ResponseWriter, r *http.Request) {
	orderNumber := chi.URLParam(r, "orderNumber")
	order, err := s.DB.GetAdminOrder(r.Context(), orderNumber)
	if errors.Is(err, storage.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, "load order for publish", err)
		return
	}
	draftOrder, err := s.DB.GetInvitationOrder(r.Context(), orderNumber)
	if err != nil {
		s.fail(w, "load draft for publish", err)
		return
	}
	slug := resolvePublishSlug(draftOrder)
	var activatedAt, expiresAt, renewedAt sql.NullString
	var renewalCount int64
	if err := s.DB.SQL.QueryRowContext(r.Context(), `
		SELECT COALESCE(activated_at,''), COALESCE(expires_at,''),
		       COALESCE(renewed_at,''), renewal_count
		FROM orders WHERE id = ?`, order.ID).Scan(&activatedAt, &expiresAt, &renewedAt, &renewalCount); err != nil {
		s.fail(w, "load invitation lifecycle", err)
		return
	}
	page, err := BuildPageData(r, s.Auth, "Publikasi undangan | SUKAMOTO", "Aktifkan undangan agar dapat diakses publik.")
	if err != nil {
		s.fail(w, "build publish page", err)
		return
	}
	s.render(w, r, http.StatusOK, AdminPublishPage(
		AdminPublishPageData{
			Page:          page,
			Order:         order,
			Slug:          slug,
			PublicURL:     publicURL(slug, orderNumber),
			ReviewStatus:  order.InvitationReviewStatus,
			PaymentStatus: order.PaymentStatus,
			WorkStatus:    order.WorkStatus,
			CanPublish:    canPublish(order),
			ActivatedAt:   activatedAt.String,
			ExpiresAt:     expiresAt.String,
			RenewedAt:     renewedAt.String,
			RenewalCount:  renewalCount,
		},
	))
}

func (s *Server) handleAdminPublish(w http.ResponseWriter, r *http.Request) {
	orderNumber := chi.URLParam(r, "orderNumber")
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Form tidak valid.", http.StatusBadRequest)
		return
	}
	rawSlug := strings.TrimSpace(r.PostForm.Get("slug"))
	draftOrder, err := s.DB.GetInvitationOrder(r.Context(), orderNumber)
	if err != nil {
		s.fail(w, "load draft for publication", err)
		return
	}
	if rawSlug == "" {
		rawSlug = resolvePublishSlug(draftOrder)
	}
	normalized, ok := storage.NormalizeSlug(rawSlug)
	if !ok {
		http.Error(w, "Slug tidak valid. Gunakan huruf kecil, angka, dan tanda hubung saja.", http.StatusBadRequest)
		return
	}

	order, err := s.DB.GetAdminOrder(r.Context(), orderNumber)
	if errors.Is(err, storage.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, "load order for publish", err)
		return
	}
	if !canPublish(order) {
		http.Error(w, "Undangan belum dapat dipublikasikan. Pastikan review 'Siap ditinjau' dan pembayaran 'Lunas'.", http.StatusBadRequest)
		return
	}

	available, err := s.DB.InvitationSlugAvailable(r.Context(), normalized, order.ID)
	if err != nil {
		s.fail(w, "validate publication slug", err)
		return
	}
	if !available {
		http.Error(w, "Slug undangan sudah digunakan oleh pesanan lain.", http.StatusConflict)
		return
	}
	if err := persistSlugToDraft(r.Context(), s.DB, orderNumber, normalized); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			http.Error(w, "Slug undangan sudah digunakan oleh pesanan lain.", http.StatusConflict)
			return
		}
		s.fail(w, "save slug to draft", err)
		return
	}

	if _, err := s.DB.SQL.ExecContext(r.Context(), `
		UPDATE orders
		SET published_at = CURRENT_TIMESTAMP,
		    work_status = 'published',
		    activated_at = COALESCE(activated_at, CURRENT_TIMESTAMP),
		    expires_at = COALESCE(expires_at, datetime(CURRENT_TIMESTAMP, '+30 days')),
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = ? AND payment_status = 'paid'
		  AND invitation_review_status = 'ready'`, order.ID); err != nil {
		s.fail(w, "publish order", err)
		return
	}
	http.Redirect(w, r, "/admin/orders/"+url.PathEscape(orderNumber)+"/publish", http.StatusSeeOther)
}

func (s *Server) handleAdminUnpublish(w http.ResponseWriter, r *http.Request) {
	orderNumber := chi.URLParam(r, "orderNumber")
	order, err := s.DB.GetAdminOrder(r.Context(), orderNumber)
	if errors.Is(err, storage.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, "load order for unpublish", err)
		return
	}
	if _, err := s.DB.SQL.ExecContext(r.Context(), `
		UPDATE orders
		SET published_at = NULL,
		    work_status = CASE WHEN payment_status = 'paid' THEN 'processing' ELSE 'waiting_payment' END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = ?`, order.ID); err != nil {
		s.fail(w, "unpublish order", err)
		return
	}
	http.Redirect(w, r, "/admin/orders/"+url.PathEscape(orderNumber), http.StatusSeeOther)
}

func (s *Server) handleAdminRenew(w http.ResponseWriter, r *http.Request) {
	orderNumber := chi.URLParam(r, "orderNumber")
	order, err := s.DB.GetAdminOrder(r.Context(), orderNumber)
	if errors.Is(err, storage.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, "load order for renewal", err)
		return
	}
	adminID, ok := s.Auth.CurrentUserID(r.Context())
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if err := s.DB.RenewInvitation(r.Context(), order.ID, adminID); err != nil {
		if errors.Is(err, storage.ErrInvalidOrderTransition) {
			http.Error(w, "Perpanjangan hanya tersedia untuk pesanan lunas yang aktif atau kedaluwarsa.", http.StatusConflict)
			return
		}
		s.fail(w, "renew invitation", err)
		return
	}
	http.Redirect(w, r, "/admin/orders/"+url.PathEscape(orderNumber)+"/publish", http.StatusSeeOther)
}

// resolvePublishSlug returns the current slug from the draft's settings module,
// falling back to a generated slug from the order number.
func resolvePublishSlug(draftOrder storage.InvitationOrder) string {
	decoded, err := decodeInvitationDraft(draftOrder.DraftData)
	if err == nil {
		if slug := strings.TrimSpace(decoded.Modules["settings"].Fields["slug"]); slug != "" {
			return slug
		}
	}
	return slugFromOrderNumber(draftOrder.OrderNumber)
}

// slugFromOrderNumber derives a normalized slug from the order number
// (for example "SKM-ORD-20261123-A3VYW6QH" → "skm-ord-20261123-a3vYW6QH").
func slugFromOrderNumber(orderNumber string) string {
	name := strings.ToLower(strings.ReplaceAll(orderNumber, "SKM-ORD-", ""))
	name = strings.ReplaceAll(name, "-", " ")
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.TrimSpace(name)
	name = strings.ToLower(strings.ReplaceAll(name, " ", "-"))
	if name == "" {
		name = "undangan"
	}
	return name
}

// publicURL builds the public URL for an order number + slug.
func publicURL(slug, orderNumber string) string {
	return "/wedding/" + slug
}

// canPublish reports whether an order is eligible for publication.
func canPublish(order *storage.AdminOrder) bool {
	return order.InvitationReviewStatus == "ready" && order.PaymentStatus == "paid"
}

// persistSlugToDraft loads the draft, updates the settings module slug, and
// saves it with the current draft version (optimistic concurrency).
func persistSlugToDraft(ctx context.Context, db *storage.DB, orderNumber, slug string) error {
	order, err := db.GetInvitationOrder(ctx, orderNumber)
	if err != nil {
		return err
	}
	decodedDraft, err := decodeInvitationDraft(order.DraftData)
	if err != nil {
		return err
	}
	if decodedDraft.Modules == nil {
		decodedDraft.Modules = map[string]InvitationModule{}
	}
	settings := decodedDraft.Modules["settings"]
	if settings.Fields == nil {
		settings.Fields = map[string]string{}
	}
	settings.Fields["slug"] = slug
	decodedDraft.Modules["settings"] = settings
	jsonData, err := json.Marshal(decodedDraft)
	if err != nil {
		return err
	}
	return db.SaveInvitationDraft(ctx, order.ID, order.DraftVersion, string(jsonData), slug)
}

// computeCountdown returns the seconds until the first event, or (0, false) if
// no event is set or the date has already passed.
func computeCountdown(draft InvitationDraft, features storage.InvitationFeatures) (int64, bool) {
	events := draft.Modules["events"].Items
	if len(events) == 0 {
		return 0, false
	}
	event := events[0]
	date := strings.TrimSpace(event["date"])
	if date == "" {
		return 0, false
	}
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return 0, false
	}
	startTime := strings.TrimSpace(event["start_time"])
	if startTime != "" {
		loc := time.FixedZone("WIB", 7*60*60)
		t2, err := time.ParseInLocation("15:04", startTime, loc)
		if err != nil {
			return 0, false
		}
		t = time.Date(t.Year(), t.Month(), t.Day(), t2.Hour(), t2.Minute(), 0, 0, loc)
	}
	now := time.Now().In(t.Location())
	secs := t.Sub(now).Seconds()
	if secs < 0 {
		return 0, false
	}
	return int64(secs), true
}
