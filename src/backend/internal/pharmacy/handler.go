package pharmacy

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/httpserver"
	"github.com/xjam-byte/erx-platform/backend/internal/pki"
	"github.com/xjam-byte/erx-platform/backend/internal/qr"
)

// Handler exposes HTTP endpoints for atomic medication dispensing.
type Handler struct {
	service     *Service
	auditLogger *audit.PGLogger
	logger      *slog.Logger
}

// SetAuditLogger attaches an audit logger for RBAC 403 logging.
func (h *Handler) SetAuditLogger(l *audit.PGLogger) {
	h.auditLogger = l
}

// NewHandler creates a pharmacy HTTP handler.
func NewHandler(service *Service, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: service, logger: logger}
}

// RegisterRoutes mounts pharmacy verification, preview, and dispensing endpoints under /api/v1.
func (h *Handler) RegisterRoutes(r chi.Router) {
	guard := auth.RequireRoles(h.auditLogger, auth.RolePharmacist)
	r.With(guard).Post("/pharmacy/qr/preview", h.PreviewQR)
	r.With(guard).Post("/pharmacy/dispensing/canonical", h.DispensingCanonical)
	r.With(guard).Get("/prescriptions/verify/{token}", h.VerifyQR)
	r.With(guard).Post("/dispensing", h.Dispense)
	r.With(guard).Post("/pharmacy/dispense", h.Dispense)
	r.With(guard).Patch("/prescriptions/{id}/dispense", h.DispensePrescription)
}

// DispensingCanonical handles POST /api/v1/pharmacy/dispensing/canonical.
func (h *Handler) DispensingCanonical(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated actor context is required")
		return
	}

	var req DispensingCanonicalRequest
	if err := httpserver.DecodeJSON(w, r, &req); err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	res, err := h.service.GetDispensingCanonical(r.Context(), actor, req)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpserver.JSON(w, http.StatusOK, res)
}

// Dispense handles POST /api/v1/dispensing.
func (h *Handler) Dispense(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated actor context is required")
		return
	}

	var req DispenseRequest
	if err := httpserver.DecodeJSON(w, r, &req); err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	req.ClientIP = auth.ClientIP(r)
	req.UserAgent = r.UserAgent()

	res, err := h.service.Dispense(r.Context(), actor, req)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpserver.JSON(w, http.StatusOK, res)
}

// DispensePrescription handles PATCH /api/v1/prescriptions/{id}/dispense.
func (h *Handler) DispensePrescription(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated actor context is required")
		return
	}

	rxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_PRESCRIPTION_ID", "invalid prescription UUID")
		return
	}

	var req DispenseRequest
	if err := httpserver.DecodeJSON(w, r, &req); err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	req.ExpectedPrescriptionID = &rxID
	req.ClientIP = auth.ClientIP(r)
	req.UserAgent = r.UserAgent()

	res, err := h.service.Dispense(r.Context(), actor, req)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpserver.JSON(w, http.StatusOK, res)
}

// PreviewQR handles POST /api/v1/pharmacy/qr/preview.
func (h *Handler) PreviewQR(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated actor context is required")
		return
	}
	var req PreviewRequest
	if err := httpserver.DecodeJSON(w, r, &req); err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	res, err := h.service.PreviewQR(r.Context(), actor, req.Token)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpserver.JSON(w, http.StatusOK, res)
}

// VerifyQR handles GET /api/v1/prescriptions/verify/{token}.
// Prefer POST /pharmacy/qr/preview: tokens in URLs end up in proxy logs.
func (h *Handler) VerifyQR(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated actor context is required")
		return
	}
	token := chi.URLParam(r, "token")
	res, err := h.service.PreviewQR(r.Context(), actor, token)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpserver.JSON(w, http.StatusOK, res)
}

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	var consumedErr *TokenConsumedError
	switch {
	case errors.As(err, &consumedErr):
		httpserver.ErrorWithDetails(w, http.StatusConflict, "QR_TOKEN_ALREADY_CONSUMED", err.Error(), map[string]any{
			"prior_dispense": consumedErr.PriorDispense,
		})
	case errors.Is(err, ErrInvalidDispenseRequest),
		errors.Is(err, ErrInvalidPreviewRequest),
		errors.Is(err, ErrBrandMismatch):
		httpserver.Error(w, http.StatusBadRequest, "INVALID_DISPENSE_REQUEST", err.Error())
	case errors.Is(err, ErrForbiddenPharmacist):
		httpserver.Error(w, http.StatusForbidden, "FORBIDDEN", err.Error())
	case errors.Is(err, qr.ErrTokenNotFound):
		httpserver.Error(w, http.StatusNotFound, "QR_TOKEN_NOT_FOUND", err.Error())
	case errors.Is(err, qr.ErrTokenExpired):
		httpserver.Error(w, http.StatusGone, "QR_TOKEN_EXPIRED", err.Error())
	case errors.Is(err, qr.ErrTokenAlreadyConsumed),
		errors.Is(err, ErrPrescriptionNotActive),
		errors.Is(err, ErrItemAlreadyDispensed),
		errors.Is(err, ErrInsufficientQuantity),
		errors.Is(err, ErrPrescriptionIDMismatch):
		httpserver.Error(w, http.StatusConflict, "DISPENSE_CONFLICT", err.Error())
	case errors.Is(err, pki.ErrInvalidSignature),
		errors.Is(err, pki.ErrCertificateRevoked),
		errors.Is(err, pki.ErrSignerIINMismatch),
		errors.Is(err, pki.ErrPayloadMismatch):
		httpserver.Error(w, http.StatusUnprocessableEntity, "EDS_VERIFICATION_FAILED", err.Error())
	default:
		h.logger.Error("dispensing failed", "error", err)
		httpserver.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to dispense medication")
	}
}
