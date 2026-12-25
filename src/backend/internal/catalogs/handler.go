package catalogs

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/httpserver"
)

// Handler exposes HTTP endpoints for ICD-10 and INN/brand medication catalogs.
type Handler struct {
	repo        Repository
	auditLogger *audit.PGLogger
	logger      *slog.Logger
}

// NewHandler creates a catalogs HTTP handler.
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

// RegisterRoutes mounts catalog search routes under /api/v1.
func (h *Handler) RegisterRoutes(r chi.Router) {
	guard := auth.RequireRoles(h.auditLogger, auth.RoleDoctor, auth.RolePharmacist, auth.RoleAdmin)
	r.With(guard).Get("/catalogs/icd10", h.SearchICD10)
	r.With(guard).Get("/catalogs/medications", h.SearchMedications)
}

// SearchICD10 handles GET /api/v1/catalogs/icd10.
func (h *Handler) SearchICD10(w http.ResponseWriter, r *http.Request) {
	limit, ok := parseLimitParam(r.URL.Query().Get("limit"), 20)
	if !ok {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_LIMIT", "limit must be a positive integer")
		return
	}

	items, err := h.repo.SearchICD10(r.Context(), r.URL.Query().Get("q"), limit)
	if err != nil {
		h.logger.Error("catalog icd10 search failed", "error", err)
		httpserver.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to query ICD-10 catalog")
		return
	}

	httpserver.JSON(w, http.StatusOK, map[string]any{
		"items": items,
		"count": len(items),
	})
}

// SearchMedications handles GET /api/v1/catalogs/medications.
func (h *Handler) SearchMedications(w http.ResponseWriter, r *http.Request) {
	limit, ok := parseLimitParam(r.URL.Query().Get("limit"), 20)
	if !ok {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_LIMIT", "limit must be a positive integer")
		return
	}

	includeInactive := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("include_inactive")), "true")
	if includeInactive {
		actor, ok := auth.ActorFromContext(r.Context())
		if !ok || !actor.HasRole(auth.RoleAdmin) {
			includeInactive = false
		}
	}

	items, err := h.repo.SearchMedicationsWithOptions(r.Context(), r.URL.Query().Get("q"), limit, includeInactive)
	if err != nil {
		h.logger.Error("catalog medications search failed", "error", err)
		httpserver.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to query medications catalog")
		return
	}

	httpserver.JSON(w, http.StatusOK, map[string]any{
		"items": items,
		"count": len(items),
	})
}

func parseLimitParam(raw string, def int) (int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return def, true
	}
	v, err := strconv.Atoi(trimmed)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}
