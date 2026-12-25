package admin

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/httpserver"
)

// Handler exposes HTTP endpoints for administrative operations.
type Handler struct {
	service     *Service
	auditLogger *audit.PGLogger
	logger      *slog.Logger
}

// NewHandler constructs an admin HTTP handler.
func NewHandler(service *Service, auditLogger *audit.PGLogger, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		service:     service,
		auditLogger: auditLogger,
		logger:      logger,
	}
}

// RegisterRoutes mounts strictly admin-only endpoints under /api/v1/admin.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Group(func(admin chi.Router) {
		admin.Use(auth.RequireRoles(h.auditLogger, auth.RoleAdmin))
		admin.Get("/admin/audit-logs", h.QueryAuditLogs)
		admin.Get("/admin/audit-logs/verify", h.VerifyAuditChain)
		admin.Get("/admin/organizations", h.ListOrganizations)
		admin.Get("/admin/users", h.ListUsers)
		admin.Post("/admin/users", h.CreateUser)
		admin.Patch("/admin/users/{id}/status", h.UpdateUserStatus)
		admin.Patch("/admin/users/{id}/roles", h.UpdateUserRoles)
		admin.Post("/admin/medications", h.CreateMedication)
		admin.Patch("/admin/medications/{id}", h.UpdateMedication)
	})
}

// QueryAuditLogs handles GET /api/v1/admin/audit-logs.
func (h *Handler) QueryAuditLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := AuditLogFilter{
		Action:     q.Get("action"),
		EntityType: q.Get("entity_type"),
		Limit:      parseIntDefault(q.Get("limit"), 50),
		Offset:     parseIntDefault(q.Get("offset"), 0),
	}

	if actorStr := strings.TrimSpace(q.Get("actor_id")); actorStr != "" {
		id, err := uuid.Parse(actorStr)
		if err != nil {
			httpserver.Error(w, http.StatusBadRequest, "INVALID_ACTOR_ID", "actor_id must be a valid UUID")
			return
		}
		filter.ActorID = &id
	}
	if fromStr := strings.TrimSpace(q.Get("from")); fromStr != "" {
		t, err := parseFlexibleTime(fromStr)
		if err != nil {
			httpserver.Error(w, http.StatusBadRequest, "INVALID_TIME_RANGE", "from must be RFC3339 or YYYY-MM-DD")
			return
		}
		filter.From = &t
	}
	if toStr := strings.TrimSpace(q.Get("to")); toStr != "" {
		t, err := parseFlexibleTime(toStr)
		if err != nil {
			httpserver.Error(w, http.StatusBadRequest, "INVALID_TIME_RANGE", "to must be RFC3339 or YYYY-MM-DD")
			return
		}
		if isDateOnly(toStr) {
			t = t.Add(24*time.Hour - time.Nanosecond)
		}
		filter.To = &t
	}

	res, err := h.service.QueryAuditLogs(r.Context(), filter)
	if err != nil {
		h.writeError(w, "query_audit_logs", err)
		return
	}
	httpserver.JSON(w, http.StatusOK, res)
}

// VerifyAuditChain handles GET /api/v1/admin/audit-logs/verify.
func (h *Handler) VerifyAuditChain(w http.ResponseWriter, r *http.Request) {
	res, err := h.service.VerifyAuditChain(r.Context())
	if err != nil {
		h.writeError(w, "verify_audit_chain", err)
		return
	}
	httpserver.JSON(w, http.StatusOK, res)
}

// ListOrganizations handles GET /api/v1/admin/organizations.
func (h *Handler) ListOrganizations(w http.ResponseWriter, r *http.Request) {
	res, err := h.service.ListOrganizations(r.Context(), r.URL.Query().Get("type"))
	if err != nil {
		h.writeError(w, "list_organizations", err)
		return
	}
	httpserver.JSON(w, http.StatusOK, res)
}

// ListUsers handles GET /api/v1/admin/users.
func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	res, err := h.service.ListUsers(r.Context(), UserFilter{
		Role:   q.Get("role"),
		Query:  q.Get("q"),
		Limit:  parseIntDefault(q.Get("limit"), 20),
		Offset: parseIntDefault(q.Get("offset"), 0),
	})
	if err != nil {
		h.writeError(w, "list_users", err)
		return
	}
	httpserver.JSON(w, http.StatusOK, res)
}

// CreateUser handles POST /api/v1/admin/users.
func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}

	var req CreateUserRequest
	if err := httpserver.DecodeJSON(w, r, &req); err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	created, err := h.service.CreateUser(r.Context(), actor, req)
	if err != nil {
		h.writeError(w, "create_user", err)
		return
	}
	httpserver.JSON(w, http.StatusCreated, created)
}

// UpdateUserStatus handles PATCH /api/v1/admin/users/{id}/status.
func (h *Handler) UpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}

	userID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_USER_ID", "invalid user UUID")
		return
	}

	var req UpdateUserStatusRequest
	if err := httpserver.DecodeJSON(w, r, &req); err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	updated, err := h.service.UpdateUserStatus(r.Context(), actor, userID, req)
	if err != nil {
		h.writeError(w, "update_user_status", err)
		return
	}
	httpserver.JSON(w, http.StatusOK, updated)
}

// UpdateUserRoles handles PATCH /api/v1/admin/users/{id}/roles.
func (h *Handler) UpdateUserRoles(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}

	userID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_USER_ID", "invalid user UUID")
		return
	}

	var req UpdateUserRolesRequest
	if err := httpserver.DecodeJSON(w, r, &req); err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	updated, err := h.service.UpdateUserRoles(r.Context(), actor, userID, req)
	if err != nil {
		h.writeError(w, "update_user_roles", err)
		return
	}
	httpserver.JSON(w, http.StatusOK, updated)
}

// CreateMedication handles POST /api/v1/admin/medications.
func (h *Handler) CreateMedication(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}

	var req CreateMedicationRequest
	if err := httpserver.DecodeJSON(w, r, &req); err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	created, err := h.service.CreateMedication(r.Context(), actor, req)
	if err != nil {
		h.writeError(w, "create_medication", err)
		return
	}
	httpserver.JSON(w, http.StatusCreated, created)
}

// UpdateMedication handles PATCH /api/v1/admin/medications/{id}.
func (h *Handler) UpdateMedication(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.ActorFromContext(r.Context())
	if !ok {
		httpserver.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}

	medID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_MEDICATION_ID", "invalid medication UUID")
		return
	}

	var req UpdateMedicationRequest
	if err := httpserver.DecodeJSON(w, r, &req); err != nil {
		httpserver.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	updated, err := h.service.UpdateMedication(r.Context(), actor, medID, req)
	if err != nil {
		h.writeError(w, "update_medication", err)
		return
	}
	httpserver.JSON(w, http.StatusOK, updated)
}

func (h *Handler) writeError(w http.ResponseWriter, op string, err error) {
	switch {
	case errors.Is(err, ErrInvalidAdminInput), errors.Is(err, ErrUnknownRole):
		httpserver.Error(w, http.StatusBadRequest, "INVALID_ADMIN_REQUEST", err.Error())
	case errors.Is(err, ErrDuplicateUser):
		httpserver.Error(w, http.StatusConflict, "DUPLICATE_USER", err.Error())
	case errors.Is(err, ErrDuplicateMedication):
		httpserver.Error(w, http.StatusConflict, "DUPLICATE_MEDICATION", err.Error())
	case errors.Is(err, ErrMedicationReferenced):
		httpserver.Error(w, http.StatusConflict, "MEDICATION_REFERENCED", err.Error())
	case errors.Is(err, ErrLastActiveAdmin):
		httpserver.Error(w, http.StatusConflict, "LAST_ACTIVE_ADMIN", err.Error())
	case errors.Is(err, ErrUserNotFound),
		errors.Is(err, ErrMedicationNotFound),
		errors.Is(err, ErrMedicationFormNotFound),
		errors.Is(err, ErrOrganizationNotFound):
		httpserver.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error())
	default:
		h.logger.Error("admin handler error", "op", op, "error", err)
		httpserver.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
	}
}

func parseIntDefault(raw string, def int) int {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return def
	}
	return v
}

func isDateOnly(raw string) bool {
	_, err := time.Parse("2006-01-02", raw)
	return err == nil
}

func parseFlexibleTime(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	return time.Parse("2006-01-02", raw)
}
