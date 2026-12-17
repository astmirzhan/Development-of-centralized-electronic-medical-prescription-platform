// Package auth provides authentication context, JWT issuance/validation, and RBAC contracts.
package auth

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

// Role constants matching seeded roles in PostgreSQL.
const (
	RoleDoctor     = "doctor"
	RolePharmacist = "pharmacist"
	RolePatient    = "patient"
	RoleAdmin      = "admin"
)

// ActorContext represents the authenticated caller stored in request context.
type ActorContext struct {
	UserID uuid.UUID
	IIN    string
	Role   string
	Roles  []string
}

// EffectiveRoles returns normalized lowercase roles held by the actor.
func (a ActorContext) EffectiveRoles() []string {
	out := make([]string, 0, len(a.Roles)+1)
	seen := make(map[string]struct{}, len(a.Roles)+1)
	add := func(r string) {
		norm := strings.ToLower(strings.TrimSpace(r))
		if norm == "" {
			return
		}
		if _, ok := seen[norm]; !ok {
			seen[norm] = struct{}{}
			out = append(out, norm)
		}
	}
	add(a.Role)
	for _, r := range a.Roles {
		add(r)
	}
	return out
}

// HasRole checks case-insensitively whether the actor holds targetRole.
func (a ActorContext) HasRole(targetRole string) bool {
	target := strings.ToLower(strings.TrimSpace(targetRole))
	if target == "" {
		return false
	}
	for _, r := range a.EffectiveRoles() {
		if r == target {
			return true
		}
	}
	return false
}

type actorCtxKey struct{}

// WithActor attaches an ActorContext to ctx.
func WithActor(ctx context.Context, actor ActorContext) context.Context {
	return context.WithValue(ctx, actorCtxKey{}, actor)
}

// ActorFromContext extracts the authenticated ActorContext from ctx, if present.
func ActorFromContext(ctx context.Context) (ActorContext, bool) {
	actor, ok := ctx.Value(actorCtxKey{}).(ActorContext)
	if !ok || actor.UserID == uuid.Nil {
		return ActorContext{}, false
	}
	return actor, true
}
