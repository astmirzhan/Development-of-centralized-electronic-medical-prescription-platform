# Backend (Go API)

Go 1.23 modular monolith built on `chi/v5`, `pgx/v5`, and PostgreSQL 16. See [docs/07-architecture.md](../../docs/07-architecture.md).

## Packages

- `cmd/api`: HTTP API entrypoint with graceful shutdown
- `cmd/seed`: Idempotent synthetic dataset & demo account seeder
- `api`: Embedded OpenAPI 3.1 specification (`openapi.yaml`)
- `internal/audit`: Tamper-evident SHA-256 hash-chained `audit_logs` logger and verifier
- `internal/auth`: HS256 JWT + opaque refresh token rotation, IIN/password, EDS, SMS OTP, RBAC (`RequireRoles`)
- `internal/catalogs`: `<100ms` trigram autocomplete for `icd10_codes` and batch-loaded `medicines`
- `internal/cds`: Parallel `errgroup` clinical safety checks (DDI, allergies, pediatric age, antibiotic stewardship)
- `internal/patients`: Clinician/admin patient profile, allergy, and prescription history lookup
- `internal/prescriptions`: Lifecycle (`POST`, `GET`, `/me/prescriptions`, `PATCH /cancel`), canonical JSON, EDS activation
- `internal/qr`: Rotating single-use opaque QR token issuance (`90s` accept window, `60s` rotation)
- `internal/pharmacy`: Pharmacist QR preview (diagnosis-minimized) & row-locked (`FOR UPDATE`) atomic dispensing
- `internal/pki`: NCANode HTTP verifier + HMAC-SHA256 `MockVerifier` (disabled when `APP_ENV=production`)
- `internal/admin`: Audit log search + chain verification, user lifecycle/role management, INN catalog CRUD

## Quick Start

1. Apply PostgreSQL 16 migrations (`migrations/000001_init_schema.up.sql`, `migrations/000002_search_indexes.up.sql`).
2. Seed synthetic data (uses `DemoPass123!` for demo users):
   ```bash
   go run ./cmd/seed
   ```
3. Run the API server (default port `8080`):
   ```bash
   go run ./cmd/api
   ```
4. Inspect interactive API docs at `http://localhost:8080/swagger` or raw YAML at `http://localhost:8080/api/v1/openapi.yaml`.

## Testing

```bash
go vet ./...
TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" go test -count=1 -cover ./...
```

See [tests/README.md](../../tests/README.md) for the test suite and coverage summary.
