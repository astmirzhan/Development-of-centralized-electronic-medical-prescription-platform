package patients

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/httpserver"
)

// DoctorVerifier checks whether an authenticated doctor holds a verified profile and clinic link.
type DoctorVerifier interface {
	IsVerifiedDoctor(ctx context.Context, doctorID uuid.UUID) (bool, error)
}

var allowedPrescriptionStatuses = map[string]struct{}{
	"":                    {},
	"draft":               {},
	"active":              {},
	"partially_dispensed": {},
	"fully_dispensed":     {},
	"expired":             {},
	"cancelled":           {},
}

// Handler exposes HTTP endpoints for patient profile and history lookup.
type Handler struct {
	repo           Repository
	doctorVerifier DoctorVerifier
	auditLogger    *audit.PGLogger
	logger         *slog.Logger
}

// SetDoctorVerifier attaches a verifier ensuring non-admin doctors have a verified profile and clinic.
func (h *Handler) SetDoctorVerifier(v DoctorVerifier) {
	h.doctorVerifier = v
}

// NewHandler creates a patients HTTP handler.
func NewHandler(repo Repository, auditLogger *audit.PGLogger, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		repo:        repo,
		auditLogger: auditLogger,
		logger:      logger,
	}
}

// RegisterRoutes mounts clinician/admin patient lookup endpoints under /api/v1.
func (h *Handler) RegisterRoutes(r chi.Router) {
	guard := auth.RequireRoles(h.auditLogger, auth.RoleDoctor, auth.RoleAdmin)
	r.With(guard).Get("/patients/{iin}", h.GetByIIN)
	r.With(guard).Get("/patients/{iin}/prescriptions", h.ListPrescriptions)
}

// GetByIIN handles GET /api/v1/patients/{iin}.
func (h *Handler) GetByIIN(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	if !h.ensureVerifiedDoctor(w, r, actor) {
		return
	}

	iin := strings.TrimSpace(chi.URLParam(r, "iin"))
	if !auth.IsValidIIN(iin) {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_IIN", "IIN must be exactly 12 digits")
		return
	}

	profile, err := h.repo.GetByIIN(r.Context(), iin)
	if err != nil {
		if errors.Is(err, ErrPatientNotFound) {
			httpserver.Error(w, http.StatusNotFound, "PATIENT_NOT_FOUND", err.Error())
			return
		}
		h.logger.Error("patient lookup failed", "iin", iin, "error", err)
		httpserver.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to lookup patient profile")
		return
	}

	if h.auditLogger != nil {
		actorID := actor.UserID
		patientID := profile.ID
		_ = h.auditLogger.Record(r.Context(), nil, audit.Entry{
			ActorID:    &actorID,
			Action:     "patient:viewed",
			EntityType: "patient",
			EntityID:   &patientID,
			Payload:    map[string]any{"patient_iin": profile.IIN},
			IPAddress:  auth.ClientIP(r),
			UserAgent:  r.UserAgent(),
		})
	}

	httpserver.JSON(w, http.StatusOK, profile)
}

// ListPrescriptions handles GET /api/v1/patients/{iin}/prescriptions.
func (h *Handler) ListPrescriptions(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	if !h.ensureVerifiedDoctor(w, r, actor) {
		return
	}

	iin := strings.TrimSpace(chi.URLParam(r, "iin"))
	if !auth.IsValidIIN(iin) {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_IIN", "IIN must be exactly 12 digits")
		return
	}

	status := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("status")))
	if _, ok := allowedPrescriptionStatuses[status]; !ok {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_STATUS", "unsupported prescription status filter")
		return
	}

	limit, ok := parseNonNegInt(r.URL.Query().Get("limit"), 20)
	if !ok || limit <= 0 {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_LIMIT", "limit must be a positive integer")
		return
	}
	offset, ok := parseNonNegInt(r.URL.Query().Get("offset"), 0)
	if !ok {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_OFFSET", "offset must be a non-negative integer")
		return
	}

	res, err := h.repo.ListPrescriptionsByIIN(r.Context(), iin, status, limit, offset)
	if err != nil {
		if errors.Is(err, ErrPatientNotFound) {
			httpserver.Error(w, http.StatusNotFound, "PATIENT_NOT_FOUND", err.Error())
			return
		}
		h.logger.Error("patient prescriptions lookup failed", "iin", iin, "error", err)
		httpserver.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list patient prescriptions")
		return
	}

	httpserver.JSON(w, http.StatusOK, res)
}

func (h *Handler) ensureVerifiedDoctor(w http.ResponseWriter, r *http.Request, actor auth.ActorContext) bool {
	if actor.HasRole(auth.RoleDoctor) && !actor.HasRole(auth.RoleAdmin) && h.doctorVerifier != nil {
		verified, err := h.doctorVerifier.IsVerifiedDoctor(r.Context(), actor.UserID)
		if err != nil {
			h.logger.Error("doctor verification check failed", "actor_id", actor.UserID, "error", err)
			httpserver.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to verify doctor clinical access")
			return false
		}
		if !verified {
			httpserver.Error(w, http.StatusForbidden, "FORBIDDEN", "doctor profile or clinic is not verified")
			return false
		}
	}
	return true
}

func parseNonNegInt(raw string, def int) (int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return def, true
	}
	v, err := strconv.Atoi(trimmed)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}
