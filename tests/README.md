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
| `internal/cds` | `87.4%` | Clinical checks (DDI, allergies, pediatric age, stewardship) |
| `internal/httpserver` | `86.4%` | Router, health, CORS/logging, Swagger UI, `/api/v1/openapi.yaml` |
| `internal/pki` | `86.1%` | NCANode HTTP verifier, HMAC-SHA256 `MockVerifier` |
| `internal/auth` | `83.7%` | Password, EDS, OTP + lockout, refresh rotation, RBAC + `auth:forbidden` |
| `internal/pharmacy` | `83.7%` | QR preview data minimization, 20-goroutine replay race, partial/full dispense |
| `internal/catalogs` | `83.2%` | `<100ms` trigram ICD-10 and batch-loaded INN medication autocomplete |
| `internal/qr` | `81.6%` | Single-use opaque token generation & cross-patient isolation |
| `internal/audit` | `77.5%` | Tamper-evident hash-chained `audit_logs` append & `VerifyChain` |
| `internal/patients` | `74.0%` | Patient demographics, allergy lookup & paginated Rx history |
| `internal/admin` | `71.9%` | Audit query/verify, user CRUD/status/roles, INN catalog CRUD |
| `internal/prescriptions` | `71.3%` | Lifecycle (`POST`, `GET`, `/me/prescriptions`, cancel), canonical JSON, EDS signing |
| `internal/config` | `63.8%` | Typed env config parsing and production guards |
| `internal/database` | `17.1%` | Schema migrations (`000001`, `000002`) up/down/up cycle (24 tables) |
| `internal/seed` | `4.3%` | Idempotent synthetic data seeding |
| **Total (`coverage.out`)** | **`66.4%`** | Includes `cmd/api`, `cmd/seed`, `internal/testutil` (`0.0%`) |
