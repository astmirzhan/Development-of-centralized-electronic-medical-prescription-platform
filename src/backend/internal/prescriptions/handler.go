package prescriptions

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/httpserver"
	"github.com/xjam-byte/erx-platform/backend/internal/pki"
)

// Handler exposes HTTP endpoints for prescription canonicalization and EDS signing.
type Handler struct {
	service     *Service
	lifecycle   *LifecycleService
	auditLogger *audit.PGLogger
	logger      *slog.Logger
}

// SetLifecycleService attaches prescription create/list/detail/cancel handling.
func (h *Handler) SetLifecycleService(l *LifecycleService) {
	h.lifecycle = l
}

// SetAuditLogger attaches an audit logger for RBAC 403 logging.
func (h *Handler) SetAuditLogger(l *audit.PGLogger) {
	h.auditLogger = l
}

// NewHandler creates a prescription HTTP handler.
func NewHandler(service *Service, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: service, logger: logger}
}

// RegisterRoutes mounts prescription query, creation, cancellation, and signing endpoints under /api/v1.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.With(auth.RequireRoles(h.auditLogger, auth.RoleDoctor)).Post("/prescriptions", h.Create)
	r.With(auth.RequireRoles(h.auditLogger, auth.RoleDoctor, auth.RolePatient, auth.RoleAdmin)).Get("/prescriptions", h.List)
	r.With(auth.RequireRoles(h.auditLogger, auth.RolePatient)).Get("/me/prescriptions", h.ListMine)
	r.With(auth.RequireRoles(h.auditLogger, auth.RoleDoctor, auth.RolePatient, auth.RoleAdmin)).Get("/prescriptions/{id}", h.GetByID)
	r.With(auth.RequireRoles(h.auditLogger, auth.RoleDoctor, auth.RoleAdmin)).Patch("/prescriptions/{id}/cancel", h.Cancel)
	r.With(auth.RequireRoles(h.auditLogger, auth.RoleDoctor, auth.RoleAdmin)).Post("/prescriptions/{id}/canonical", h.Canonical)
	r.With(auth.RequireRoles(h.auditLogger, auth.RoleDoctor)).Post("/prescriptions/{id}/sign", h.Sign)
}

type signRequest struct {
	CMSSignature string `json:"cms_signature"`
}

// Canonical handles POST /api/v1/prescriptions/{id}/canonical.
func (h *Handler) Canonical(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated actor context is required")
		return
	}

	prescriptionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_PRESCRIPTION_ID", "invalid prescription UUID")
		return
	}

	payload, err := h.service.GetCanonical(r.Context(), prescriptionID, actor)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpserver.JSON(w, http.StatusOK, payload)
}

// Sign handles POST /api/v1/prescriptions/{id}/sign.
func (h *Handler) Sign(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated actor context is required")
		return
	}

	prescriptionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_PRESCRIPTION_ID", "invalid prescription UUID")
		return
	}

	var req signRequest
	if err := httpserver.DecodeJSON(w, r, &req); err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	res, err := h.service.Sign(r.Context(), prescriptionID, actor, req.CMSSignature)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpserver.JSON(w, http.StatusOK, res)
}

// Create handles POST /api/v1/prescriptions.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	if h.lifecycle == nil {
		httpserver.Error(w, http.StatusServiceUnavailable, "LIFECYCLE_UNAVAILABLE", "prescription lifecycle service not configured")
		return
	}
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated actor context is required")
		return
	}

	var req CreatePrescriptionRequest
	if err := httpserver.DecodeJSON(w, r, &req); err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	created, err := h.lifecycle.Create(r.Context(), actor, req)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpserver.JSON(w, http.StatusCreated, created)
}

// List handles GET /api/v1/prescriptions.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	if h.lifecycle == nil {
		httpserver.Error(w, http.StatusServiceUnavailable, "LIFECYCLE_UNAVAILABLE", "prescription lifecycle service not configured")
		return
	}
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated actor context is required")
		return
	}

	page, ok := parseListParams(w, r)
	if !ok {
		return
	}
	filter := ListFilter{
		Status:     page.status,
		PatientIIN: r.URL.Query().Get("patient_iin"),
		Limit:      page.limit,
		Offset:     page.offset,
	}
	if docStr := strings.TrimSpace(r.URL.Query().Get("doctor_id")); docStr != "" {
		docID, err := uuid.Parse(docStr)
		if err != nil {
			httpserver.Error(w, http.StatusBadRequest, "INVALID_DOCTOR_ID", "invalid doctor_id UUID")
			return
		}
		filter.DoctorID = &docID
	}

	res, err := h.lifecycle.List(r.Context(), actor, filter)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpserver.JSON(w, http.StatusOK, res)
}

// ListMine handles GET /api/v1/me/prescriptions for authenticated patients.
func (h *Handler) ListMine(w http.ResponseWriter, r *http.Request) {
	if h.lifecycle == nil {
		httpserver.Error(w, http.StatusServiceUnavailable, "LIFECYCLE_UNAVAILABLE", "prescription lifecycle service not configured")
		return
	}
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated actor context is required")
		return
	}

	page, ok := parseListParams(w, r)
	if !ok {
		return
	}
	res, err := h.lifecycle.List(r.Context(), actor, ListFilter{
		Status: page.status,
		Limit:  page.limit,
		Offset: page.offset,
	})
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpserver.JSON(w, http.StatusOK, res)
}

// GetByID handles GET /api/v1/prescriptions/{id}.
func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	if h.lifecycle == nil {
		httpserver.Error(w, http.StatusServiceUnavailable, "LIFECYCLE_UNAVAILABLE", "prescription lifecycle service not configured")
		return
	}
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated actor context is required")
		return
	}

	prescriptionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_PRESCRIPTION_ID", "invalid prescription UUID")
		return
	}

	res, err := h.lifecycle.GetFullDetail(r.Context(), prescriptionID, actor, auth.ClientIP(r), r.UserAgent())
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpserver.JSON(w, http.StatusOK, res)
}

// Cancel handles PATCH /api/v1/prescriptions/{id}/cancel.
func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	if h.lifecycle == nil {
		httpserver.Error(w, http.StatusServiceUnavailable, "LIFECYCLE_UNAVAILABLE", "prescription lifecycle service not configured")
		return
	}
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated actor context is required")
		return
	}

	prescriptionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_PRESCRIPTION_ID", "invalid prescription UUID")
		return
	}

	var req CancelRequest
	if r.Body != nil {
		if err := httpserver.DecodeJSON(w, r, &req); err != nil && !errors.Is(err, io.EOF) {
			httpserver.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
			return
		}
	}

	res, err := h.lifecycle.Cancel(r.Context(), prescriptionID, actor, req.Reason)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpserver.JSON(w, http.StatusOK, res)
}

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	var cdsErr *CDSBlockedError
	switch {
	case errors.As(err, &cdsErr):
		httpserver.ErrorWithDetails(w, http.StatusUnprocessableEntity, "CDS_BLOCKED", err.Error(), map[string]any{
			"cds_result": cdsErr.Result,
		})
	case errors.Is(err, ErrInvalidSigningRequest),
		errors.Is(err, ErrInvalidCreateRequest),
		errors.Is(err, ErrCancellationReasonRequired),
		errors.Is(err, ErrDiagnosisNotFound),
		errors.Is(err, ErrMedicineFormNotFound):
		httpserver.Error(w, http.StatusBadRequest, "INVALID_PRESCRIPTION_REQUEST", err.Error())
	case errors.Is(err, ErrForbiddenActor),
		errors.Is(err, ErrDoctorNotVerified),
		errors.Is(err, ErrClinicMembershipDenied):
		httpserver.Error(w, http.StatusForbidden, "FORBIDDEN", err.Error())
	case errors.Is(err, ErrPrescriptionNotFound),
		errors.Is(err, ErrPatientNotFound):
		httpserver.Error(w, http.StatusNotFound, "PRESCRIPTION_NOT_FOUND", err.Error())
	case errors.Is(err, ErrInvalidStatusTransition),
		errors.Is(err, ErrCannotCancelStatus),
		errors.Is(err, ErrPrescriptionExpired):
		httpserver.Error(w, http.StatusConflict, "INVALID_PRESCRIPTION_STATUS", err.Error())
	case errors.Is(err, pki.ErrInvalidSignature),
		errors.Is(err, pki.ErrCertificateRevoked),
		errors.Is(err, pki.ErrSignerIINMismatch),
		errors.Is(err, pki.ErrPayloadMismatch):
		httpserver.Error(w, http.StatusUnprocessableEntity, "EDS_VERIFICATION_FAILED", err.Error())
	case errors.Is(err, pki.ErrVerifierUnavailable):
		httpserver.Error(w, http.StatusServiceUnavailable, "EDS_VERIFIER_UNAVAILABLE", err.Error())
	default:
		h.logger.Error("prescription signing request failed", "error", err)
		httpserver.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to process prescription signature")
	}
}

var listStatuses = map[string]struct{}{
	"":                    {},
	"draft":               {},
	"active":              {},
	"partially_dispensed": {},
	"fully_dispensed":     {},
	"expired":             {},
	"cancelled":           {},
}

type listParams struct {
	status string
	limit  int
	offset int
}

func parseListParams(w http.ResponseWriter, r *http.Request) (listParams, bool) {
	q := r.URL.Query()
	p := listParams{status: strings.ToLower(strings.TrimSpace(q.Get("status")))}
	if _, ok := listStatuses[p.status]; !ok {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_STATUS", "unsupported prescription status filter")
		return p, false
	}
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v <= 0 {
			httpserver.Error(w, http.StatusBadRequest, "INVALID_LIMIT", "limit must be a positive integer")
			return p, false
		}
		p.limit = v
	}
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			httpserver.Error(w, http.StatusBadRequest, "INVALID_OFFSET", "offset must be a non-negative integer")
			return p, false
		}
		p.offset = v
	}
	return p, true
}
