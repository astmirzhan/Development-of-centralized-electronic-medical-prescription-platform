# Tests

- `e2e/` - Playwright scenarios (doctor issue, pharmacist dispense)
- `load/` - k6 scripts (AT-09 concurrency, NFR-PERF01)
- `security/` - ZAP / gitleaks configs
- `evaluation/` - evaluation study materials (no personal data)

Go unit and integration tests live next to the code (`*_test.go`) inside `src/backend/`. See [docs/09-verification-and-evaluation-plan.md](../docs/09-verification-and-evaluation-plan.md).

## Running Backend Tests

Requires a running PostgreSQL 16 instance reachable via `TEST_DATABASE_URL`:

```bash
cd src/backend
gofmt -l .
go vet ./...
TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" go test -count=1 -cover ./...
```

On Linux (and GitHub Actions `.github/workflows/backend-ci.yml`), also enable the race detector (`go test -race -count=1 ./...`).

## Observed Backend Statement Coverage

Verified against local PostgreSQL 16.11 (`go test -count=1 -cover -coverprofile=coverage.out ./...`):

| Package | Coverage | Notes |
|---|---|---|
| `internal/httpserver` | `85.6%` | Router, health, CORS/logging, Swagger UI, `/api/v1/openapi.yaml` |
| `internal/cds` | `84.5%` | Clinical checks (DDI, allergies, pediatric age, stewardship) |
| `internal/pki` | `84.3%` | NCANode HTTP verifier, HMAC-SHA256 `MockVerifier` |
| `internal/pharmacy` | `83.3%` | QR preview data minimization + verified pharmacist, 20-goroutine replay race, partial/full dispense |
| `internal/auth` | `82.5%` | Password, EDS challenge, OTP lockout + resend cooldown, refresh rotation, scoped logout, RBAC + `auth:forbidden` |
| `internal/qr` | `80.4%` | Single-use opaque token generation & cross-patient isolation |
| `internal/catalogs` | `80.2%` | `<100ms` trigram ICD-10 and batch-loaded INN medication autocomplete |
| `internal/audit` | `75.0%` | Tamper-evident hash-chained `audit_logs` append & `VerifyChain` |
| `internal/admin` | `71.5%` | Audit query/verify, user CRUD with role profiles, status/roles, INN catalog CRUD |
| `internal/patients` | `71.2%` | Patient demographics, allergy lookup & paginated Rx history |
| `internal/prescriptions` | `69.2%` | Lifecycle (`POST`, `GET`, `/me/prescriptions`, cancel + QR expiry), list param validation, canonical JSON, EDS signing |
| `internal/config` | `63.9%` | Typed env config parsing and production guards |
| `internal/database` | `20.6%` | Schema migrations (`000001`, `000002`) up/down/up cycle (24 tables) |
| `internal/seed` | `4.7%` | Idempotent synthetic data seeding |
| `api` | — | Contract test: OpenAPI request/response schemas match Go structs |
| **Total (`coverage.out`)** | **`70.1%`** | Includes `cmd/api`, `cmd/seed`, `internal/testutil` (`0.0%`) |
