# Development of a Centralized Electronic Medical Prescription Platform

A platform for issuing, verifying, and dispensing **EDS-signed electronic prescriptions** for prescription-only medicines in Kazakhstan. A doctor signs the prescription with their ЭЦП (EDS). The patient shows a rotating QR code from the mobile app. Any registered pharmacy verifies it in seconds and records the dispense. A prescription cannot be forged, edited after signing, or dispensed twice.

> Diploma project · Astana IT University · Software Engineering · Group SE-2414 · 2026–2027

---

## Problem statement

Kazakhstan already uses e-prescriptions for **state-funded** medicines (ГОБМП/ОСМС) through the Ministry of Health system and the eGov Social Wallet QR. **Prescription-only medicines bought with the patient's own money** are outside that system. In this paid segment:

1. **Paper prescriptions can be forged or reused.** The pharmacist cannot check authenticity or whether another pharmacy has already dispensed the prescription.
2. **Prescription-only drugs are sold without a prescription.** Antibiotics are the most visible case; the MoH announced stricter control in June 2026.
3. **Patients lose their prescription history.** Neither the patient nor the next doctor can see what was prescribed and dispensed.
4. **There is no overall picture** of how prescription-only medicines move from prescription to dispensing.

Details and evidence: [Proposal](docs/01-project-proposal.md) · [Evidence of relevance](docs/02-evidence-of-relevance.md)

## Target users

| User | What the platform gives them |
|---|---|
| **Doctors** | Issue structured prescriptions and sign them with EDS via NCALayer; see the patient's prescription history |
| **Patients** | All prescriptions in a mobile app; rotating QR / short code to show at any pharmacy; full dispense history |
| **Pharmacists** | Scan QR → instant result (valid / expired / cancelled / already dispensed / invalid signature) → full or partial dispense |
| **Administrators** | Verify clinics, pharmacies, and clinicians; manage the medicine catalogue; audit log and statistics |

## Expected outcomes

- A working MVP deployed on a VPS: web portals (doctor, pharmacist, admin) and a mobile app (patient).
- Server-side verification of NCA RK EDS signatures (certificate chain and revocation).
- Anti-reuse by design: short-lived opaque QR tokens + atomic, row-locked dispensing.
- Append-only, hash-chained audit trail.
- Evaluation against the paper process: forgery detection, repeat dispensing, verification time, SUS usability ([plan](docs/09-verification-and-evaluation-plan.md)).

## Team

| Member | GitHub | Role | Responsibilities |
|---|---|---|---|
| **Mysyrgaliyev Mirzhan** | [`@astmirzhan`](https://github.com/astmirzhan) | Team lead, backend developer, repository owner | Repository administration, project management, system architecture, database design, Go API core, authentication and EDS integration, prescription module, CI/CD and VPS deployment |
| **Muratbayuly Abylaykhan** | [`@xJam-byte`](https://github.com/xJam-byte) | Backend and mobile developer | Dispensing, QR token, audit, and admin modules; OpenAPI specification; React Native patient app |
| **Ibragim Nurkasym** | [`@spohgeboq`](https://github.com/spohgeboq) | Frontend developer | Next.js portals for doctors, pharmacists, and administrators; NCALayer integration in the browser; QR scanning; UI prototype |

**Supervisor:** Хаймульдин Асқар Ғазизұлы — reviews key deliverables at checkpoints.

Full allocation, milestones, and risks: [Project management](docs/10-project-management-and-risks.md)

## Scope

**In the MVP:** EDS login for doctors and pharmacists, OTP login for patients (with IIN + password supported as fallback/dev login); prescription creation from a catalogue with structured dosage; clinical decision support (allergies, bidirectional drug-drug interactions, duplicate active therapy, pediatric age contraindications, and ICD-10 antibiotic stewardship); EDS signing; cancellation with mandatory reason; patient app with active prescriptions, history, and QR; pharmacist verification and full/partial dispensing; admin verification of organisations and users; medicine catalogue; hash-chained audit log.

**Out of scope:** integration with state systems (ИСЛО, eGov, e-Densaulyk) — an adapter boundary only; free/subsidised medicines; narcotic and psychotropic substances; payments and pharmacy stock. The MVP uses synthetic data and NCA RK test certificates only.

See [Proposal §7](docs/01-project-proposal.md#7-scope) and [Requirements](docs/06-requirements-specification.md).

## Current status

| Stage | Status |
|---|---|
| Analysis: proposal, literature review, system and technology comparison | ✅ v0.1 done |
| User interviews | 🔄 in progress |
| Requirements v0.1 | ✅ done |
| Architecture and diagrams (draft) | ✅ done |
| UI prototype (Figma) | 🔄 in progress |
| Verification and evaluation plan | ✅ done |
| Implementation | 🔄 Sprint 2 Backend Core & Query/Dispense API implemented (`src/backend`) |

Submitted versions are tagged: `pre-defense-1`, `pre-defense-2`, `final-pre-defense`.

## Selected technologies

| Layer | Technology |
|---|---|
| Backend | Go (chi, pgx/sqlc), modular monolith |
| Database | PostgreSQL 16 |
| Web | Next.js + TypeScript (doctor, pharmacist, admin portals) |
| Mobile | React Native + Expo (patient app) |
| EDS | NCALayer (signing on the client) + NCANode (server-side verification) |
| Auth | JWT access tokens + rotating refresh tokens, RBAC |
| API | REST, OpenAPI 3 |
| Infrastructure | Docker Compose on a VPS, Caddy (TLS), GitHub Actions |

Why these choices: [Technology comparison](docs/05-technology-comparison.md)

## Documentation

| # | Document |
|---|---|
| 01 | [Project proposal and scope](docs/01-project-proposal.md) |
| 02 | [Evidence of relevance (interviews)](docs/02-evidence-of-relevance.md) |
| 03 | [Literature review](docs/03-literature-review.md) |
| 04 | [Existing systems comparison](docs/04-existing-systems-comparison.md) |
| 05 | [Technology comparison](docs/05-technology-comparison.md) |
| 06 | [Requirements specification](docs/06-requirements-specification.md) |
| 07 | [Architecture and diagrams](docs/07-architecture.md) |
| 08 | [UX / prototype](docs/08-ux-prototype.md) |
| 09 | [Verification and evaluation plan](docs/09-verification-and-evaluation-plan.md) |
| 10 | [Project management and risks](docs/10-project-management-and-risks.md) |
| 11 | [Supervisor feedback](docs/11-supervisor-feedback.md) |

**YouTrack:** https://erx-se2414.youtrack.cloud/projects/DIP (project key `DIP`)

## Repository structure

```
.
├── docs/            Project documentation (01–11), interview notes
├── diagrams/
│   ├── src/         Editable PlantUML sources
│   └── export/      Rendered PNG / SVG
├── prototype/       UI prototype screenshots (Figma link in docs/08)
├── src/
│   ├── backend/     Go API
│   ├── web/         Next.js portals
│   └── mobile/      React Native patient app
├── tests/           E2E, load, security, evaluation materials
├── config/          Configuration examples
├── .env.example     Environment variables (placeholders only)
└── CONTRIBUTING.md  Branching, commits, pull requests
```

## Setup, run, and test

### 1. Environment & Database

Copy `.env.example` to `.env` and start PostgreSQL 16 (or the full Compose stack):

```bash
cp .env.example .env
docker compose up -d postgres
```

Apply SQL migrations (`src/backend/migrations/000001_init_schema.up.sql` and `000002_search_indexes.up.sql`), seed synthetic data, and launch the API:

```bash
cd src/backend
go run ./cmd/seed
go run ./cmd/api
```

### 2. API Documentation (OpenAPI 3.1 / Swagger UI)

- **Swagger UI:** `http://localhost:8080/swagger`
- **OpenAPI 3.1 YAML:** `http://localhost:8080/api/v1/openapi.yaml`
- **Health Check:** `http://localhost:8080/health`

### 3. Synthetic Demo Credentials (`DemoPass123!`)

All seeded accounts share the local development password `DemoPass123!` (`seed.DemoPassword`):

| Role | IIN | Phone | Email |
|---|---|---|---|
| `admin` | `790510300182` | `+77010000001` | `admin@demo.erx.kz` |
| `doctor` | `840315301294` | `+77010000002` | `doctor@demo.erx.kz` |
| `pharmacist` | `920721402851` | `+77010000003` | `pharmacist@demo.erx.kz` |
| `patient` (adult) | `981105303419` | `+77010000004` | `patient@demo.erx.kz` |
| `patient` (pediatric) | `150510500112` | `+77010000005` | `child.patient@demo.erx.kz` |

### 4. End-to-End Smoke Flow (`curl`)

```bash
# 1. Authenticate as doctor and extract JWT access token
TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"iin":"840315301294","password":"DemoPass123!"}' | jq -r .access_token)

# 2. Search ICD-10 diagnosis & patient allergies
curl -s "http://localhost:8080/api/v1/catalogs/icd10?q=J18" -H "Authorization: Bearer $TOKEN"
curl -s "http://localhost:8080/api/v1/patients/981105303419" -H "Authorization: Bearer $TOKEN"

# 3. Verify hash-chained audit logs as admin
ADMIN_TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"iin":"790510300182","password":"DemoPass123!"}' | jq -r .access_token)
curl -s http://localhost:8080/api/v1/admin/audit-logs/verify -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 5. Verification & Known Limitations

- **Tests & Coverage:** Run `go vet ./...` and `go test -count=1 -cover ./...` inside `src/backend` (see [tests/README.md](tests/README.md) for current numbers).
- **EDS Verification Mode:** When `NCA_TEST_MODE=true` (blocked in `APP_ENV=production`), `pki.MockVerifier` validates deterministic HMAC-SHA256 CMS envelopes using `NCA_MOCK_SECRET`; production setups point `NCANODE_URL` to a live NCANode container (`docker compose --profile eds up`).
- **Race Detector on Windows:** `go test -race` requires CGO/`gcc` locally on Windows; full `-race` and PostgreSQL 16 integration checks run automatically on Linux in GitHub Actions (`.github/workflows/backend-ci.yml`).
- **OTP Storage:** Patient SMS OTP challenges are currently stored in-memory with a 5-minute TTL and 5-attempt lockout suitable for single-instance MVP deployment.

## Contributing

Branches, commit messages, and pull requests follow [CONTRIBUTING.md](CONTRIBUTING.md). Every change is linked to a YouTrack task, e.g. `DIP-21: Add row-locked dispense transaction`.