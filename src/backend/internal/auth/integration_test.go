package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/httpserver"
	"github.com/xjam-byte/erx-platform/backend/internal/pki"
	"github.com/xjam-byte/erx-platform/backend/internal/qr"
	"github.com/xjam-byte/erx-platform/backend/internal/seed"
	"github.com/xjam-byte/erx-platform/backend/internal/testutil"
)

const (
	testJWTSigningKey = "integration-test-jwt-signing-key-32-chars"
	testNCASecret     = "integration-test-nca-mock-secret"
)

type authTestHarness struct {
	pool        *pgxpool.Pool
	auditLogger *audit.PGLogger
	server      *httptest.Server
	clockOffset *atomic.Int64
}

func newAuthTestHarness(t *testing.T) *authTestHarness {
	t.Helper()
	pool := testutil.SetupSeededDB(t)
	auditLogger := audit.NewPGLoggerWithPool(pool)

	verifier, err := pki.NewMockVerifier("test", true, testNCASecret)
	if err != nil {
		t.Fatalf("NewMockVerifier: %v", err)
	}

	repo := auth.NewPGRepository(pool)
	jwtSvc := auth.NewJWTService(testJWTSigningKey, 15*time.Minute, 24*time.Hour)
	authSvc := auth.NewService(repo, jwtSvc, verifier, auditLogger, "test", "console", nil)
	clockOffset := new(atomic.Int64)
	authSvc.SetClock(func() time.Time {
		return time.Now().UTC().Add(time.Duration(clockOffset.Load()))
	})
	authHandler := auth.NewHandler(authSvc, nil)

	qrRepo := qr.NewPGRepository(pool)
	qrSvc := qr.NewService(qrRepo, 60*time.Second, 90*time.Second)
	qrHandler := qr.NewHandler(qrSvc, nil)
	qrHandler.SetAuditLogger(auditLogger)

	router := httpserver.NewRouter(httpserver.RouterDeps{
		CORSAllowedOrigins: []string{"http://localhost:3000"},
		AuthMiddleware:     auth.RequireAuth(testJWTSigningKey),
		RegisterPublicRoutes: func(r chi.Router) {
			authHandler.RegisterPublicRoutes(r)
		},
		RegisterRoutes: func(r chi.Router) {
			authHandler.RegisterProtectedRoutes(r)
			qrHandler.RegisterRoutes(r)
			r.With(auth.RequireRoles(auditLogger, auth.RoleDoctor)).Get("/test/doctor-only", func(w http.ResponseWriter, r *http.Request) {
				httpserver.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
			})
		},
	})

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &authTestHarness{
		pool:        pool,
		auditLogger: auditLogger,
		server:      srv,
		clockOffset: clockOffset,
	}
}

func (h *authTestHarness) advanceClock(d time.Duration) {
	h.clockOffset.Add(int64(d))
}

func (h *authTestHarness) edsChallenge(t *testing.T) string {
	t.Helper()
	resp := h.doJSON(t, http.MethodPost, "/api/v1/auth/login/eds/challenge", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on EDS challenge, got %d", resp.StatusCode)
	}
	ch := decodeBody[auth.EDSChallengeResponse](t, resp)
	if ch.Challenge == "" {
		t.Fatal("empty EDS challenge")
	}
	return ch.Challenge
}

func (h *authTestHarness) doJSON(t *testing.T, method, path, bearer string, body any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request body: %v", err)
		}
	}
	req, err := http.NewRequest(method, h.server.URL+path, &buf)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, path, err)
	}
	return resp
}

func decodeBody[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	defer resp.Body.Close()
	var out T
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	return out
}

func TestAuthPasswordRefreshLogoutAndMe(t *testing.T) {
	h := newAuthTestHarness(t)
	ctx := context.Background()

	// 1. Invalid IIN format -> 400.
	resp := h.doJSON(t, http.MethodPost, "/api/v1/auth/login", "", auth.LoginPasswordRequest{
		IIN:      "123",
		Password: seed.DemoPassword,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid IIN, got %d", resp.StatusCode)
	}

	// 2. Wrong password -> 401.
	resp = h.doJSON(t, http.MethodPost, "/api/v1/auth/login", "", auth.LoginPasswordRequest{
		IIN:      "840315301294",
		Password: "WrongPassword999!",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad password, got %d", resp.StatusCode)
	}

	// 3. Valid doctor password login -> 200 with JWT + refresh token.
	resp = h.doJSON(t, http.MethodPost, "/api/v1/auth/login", "", auth.LoginPasswordRequest{
		IIN:        "840315301294",
		Password:   seed.DemoPassword,
		DeviceInfo: "test-browser",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on doctor login, got %d", resp.StatusCode)
	}
	loginPair := decodeBody[auth.TokenPairResponse](t, resp)
	if loginPair.AccessToken == "" || loginPair.RefreshToken == "" {
		t.Fatalf("expected non-empty access and refresh tokens")
	}
	if loginPair.User.ID != seed.DoctorUserID || loginPair.User.IIN != "840315301294" {
		t.Fatalf("unexpected user profile: %+v", loginPair.User)
	}

	// 4. GET /api/v1/auth/me without token -> 401; with valid token -> 200.
	respNoAuth := h.doJSON(t, http.MethodGet, "/api/v1/auth/me", "", nil)
	respNoAuth.Body.Close()
	if respNoAuth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for /auth/me without token, got %d", respNoAuth.StatusCode)
	}

	respMe := h.doJSON(t, http.MethodGet, "/api/v1/auth/me", loginPair.AccessToken, nil)
	if respMe.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /auth/me, got %d", respMe.StatusCode)
	}
	me := decodeBody[auth.UserProfileDTO](t, respMe)
	if me.ID != seed.DoctorUserID || len(me.Roles) == 0 || me.Roles[0] != auth.RoleDoctor {
		t.Fatalf("unexpected /auth/me payload: %+v", me)
	}

	// 5. Refresh rotation -> 200 with rotated token; reusing old refresh token -> 401.
	respRefresh := h.doJSON(t, http.MethodPost, "/api/v1/auth/refresh", "", auth.RefreshRequest{
		RefreshToken: loginPair.RefreshToken,
	})
	if respRefresh.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on refresh, got %d", respRefresh.StatusCode)
	}
	rotated := decodeBody[auth.TokenPairResponse](t, respRefresh)
	if rotated.RefreshToken == "" || rotated.RefreshToken == loginPair.RefreshToken {
		t.Fatalf("expected new rotated refresh token")
	}

	respReuse := h.doJSON(t, http.MethodPost, "/api/v1/auth/refresh", "", auth.RefreshRequest{
		RefreshToken: loginPair.RefreshToken,
	})
	respReuse.Body.Close()
	if respReuse.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on reused refresh token, got %d", respReuse.StatusCode)
	}

	// 5a. Another user cannot revoke this refresh token via logout.
	respPatientLogin := h.doJSON(t, http.MethodPost, "/api/v1/auth/login", "", auth.LoginPasswordRequest{
		IIN:      "981105303419",
		Password: seed.DemoPassword,
	})
	if respPatientLogin.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on patient login, got %d", respPatientLogin.StatusCode)
	}
	patientPair := decodeBody[auth.TokenPairResponse](t, respPatientLogin)
	respForeignLogout := h.doJSON(t, http.MethodPost, "/api/v1/auth/logout", patientPair.AccessToken, auth.LogoutRequest{
		RefreshToken: rotated.RefreshToken,
	})
	respForeignLogout.Body.Close()
	if respForeignLogout.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on logout with another user's refresh token, got %d", respForeignLogout.StatusCode)
	}

	// 6. Logout revokes rotated refresh token -> subsequent refresh returns 401.
	respLogout := h.doJSON(t, http.MethodPost, "/api/v1/auth/logout", rotated.AccessToken, auth.LogoutRequest{
		RefreshToken: rotated.RefreshToken,
	})
	respLogout.Body.Close()
	if respLogout.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", respLogout.StatusCode)
	}

	respAfterLogout := h.doJSON(t, http.MethodPost, "/api/v1/auth/refresh", "", auth.RefreshRequest{
		RefreshToken: rotated.RefreshToken,
	})
	respAfterLogout.Body.Close()
	if respAfterLogout.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout revocation, got %d", respAfterLogout.StatusCode)
	}

	// 7. Inactive account rejected with 403.
	if _, err := h.pool.Exec(ctx, `UPDATE users SET is_active = false WHERE id = $1`, seed.PatientUserID); err != nil {
		t.Fatalf("deactivate user: %v", err)
	}
	respInactive := h.doJSON(t, http.MethodPost, "/api/v1/auth/login", "", auth.LoginPasswordRequest{
		IIN:      "981105303419",
		Password: seed.DemoPassword,
	})
	respInactive.Body.Close()
	if respInactive.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for inactive user, got %d", respInactive.StatusCode)
	}
}

func TestAuthEDSLoginAndOTPFlow(t *testing.T) {
	h := newAuthTestHarness(t)
	ctx := context.Background()

	// 1. Valid doctor EDS login -> 200.
	challenge := h.edsChallenge(t)
	cms, err := pki.CreateTestEnvelope(testNCASecret, "840315301294", "DOC-CERT-01", []byte(challenge))
	if err != nil {
		t.Fatalf("CreateTestEnvelope: %v", err)
	}
	respEDS := h.doJSON(t, http.MethodPost, "/api/v1/auth/login/eds", "", auth.LoginEDSRequest{
		IIN:          "840315301294",
		Challenge:    challenge,
		CMSSignature: cms,
	})
	if respEDS.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on doctor EDS login, got %d", respEDS.StatusCode)
	}
	edsPair := decodeBody[auth.TokenPairResponse](t, respEDS)
	if edsPair.User.ID != seed.DoctorUserID {
		t.Fatalf("expected DoctorUserID, got %s", edsPair.User.ID)
	}

	// 2. Replaying the same challenge and signature -> 401.
	respReplay := h.doJSON(t, http.MethodPost, "/api/v1/auth/login/eds", "", auth.LoginEDSRequest{
		IIN:          "840315301294",
		Challenge:    challenge,
		CMSSignature: cms,
	})
	respReplay.Body.Close()
	if respReplay.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for replayed EDS challenge, got %d", respReplay.StatusCode)
	}

	// 2a. Challenge not issued by the server -> 401.
	foreign := "erx-login-challenge-" + uuid.NewString()
	foreignCMS, _ := pki.CreateTestEnvelope(testNCASecret, "840315301294", "DOC-CERT-01", []byte(foreign))
	respForeign := h.doJSON(t, http.MethodPost, "/api/v1/auth/login/eds", "", auth.LoginEDSRequest{
		IIN:          "840315301294",
		Challenge:    foreign,
		CMSSignature: foreignCMS,
	})
	respForeign.Body.Close()
	if respForeign.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for client-made EDS challenge, got %d", respForeign.StatusCode)
	}

	// 2b. Signature over a different challenge -> 422.
	respBadCMS := h.doJSON(t, http.MethodPost, "/api/v1/auth/login/eds", "", auth.LoginEDSRequest{
		IIN:          "840315301294",
		Challenge:    h.edsChallenge(t),
		CMSSignature: cms,
	})
	respBadCMS.Body.Close()
	if respBadCMS.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for tampered EDS signature, got %d", respBadCMS.StatusCode)
	}

	// 2c. Expired challenge -> 401.
	stale := h.edsChallenge(t)
	staleCMS, _ := pki.CreateTestEnvelope(testNCASecret, "840315301294", "DOC-CERT-01", []byte(stale))
	h.advanceClock(3 * time.Minute)
	respStale := h.doJSON(t, http.MethodPost, "/api/v1/auth/login/eds", "", auth.LoginEDSRequest{
		IIN:          "840315301294",
		Challenge:    stale,
		CMSSignature: staleCMS,
	})
	respStale.Body.Close()
	if respStale.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for expired EDS challenge, got %d", respStale.StatusCode)
	}

	// 3. Patient IIN trying EDS login -> 403.
	challenge = h.edsChallenge(t)
	patientCMS, err := pki.CreateTestEnvelope(testNCASecret, "981105303419", "PAT-CERT-01", []byte(challenge))
	if err != nil {
		t.Fatalf("CreateTestEnvelope patient: %v", err)
	}
	respPatientEDS := h.doJSON(t, http.MethodPost, "/api/v1/auth/login/eds", "", auth.LoginEDSRequest{
		IIN:          "981105303419",
		Challenge:    challenge,
		CMSSignature: patientCMS,
	})
	respPatientEDS.Body.Close()
	if respPatientEDS.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for patient EDS login, got %d", respPatientEDS.StatusCode)
	}

	// 4. OTP request for patient +77010000004 -> creates SMS row in notifications and returns debug_code.
	respOTPReq := h.doJSON(t, http.MethodPost, "/api/v1/auth/otp/request", "", auth.OTPRequestInput{
		Phone: "+77010000004",
	})
	if respOTPReq.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on OTP request, got %d", respOTPReq.StatusCode)
	}
	otpResp := decodeBody[auth.OTPRequestResponse](t, respOTPReq)
	if len(otpResp.DebugCode) != 6 {
		t.Fatalf("expected 6-digit debug_code, got %q", otpResp.DebugCode)
	}

	var smsCount int
	if err := h.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM notifications
		WHERE user_id = $1 AND type = 'sms' AND status = 'sent'
	`, seed.PatientUserID).Scan(&smsCount); err != nil {
		t.Fatalf("query notifications: %v", err)
	}
	if smsCount != 1 {
		t.Fatalf("expected 1 SMS notification row, got %d", smsCount)
	}

	// 5. Verify 5 wrong OTP attempts trigger 429 lockout on the 5th attempt.
	for attempt := 1; attempt <= 5; attempt++ {
		respWrong := h.doJSON(t, http.MethodPost, "/api/v1/auth/otp/verify", "", auth.OTPVerifyRequest{
			Phone: "+77010000004",
			Code:  "000000",
		})
		if otpResp.DebugCode == "000000" {
			t.Fatal("unexpected collision with debug code")
		}
		respWrong.Body.Close()
		expected := http.StatusUnauthorized
		if attempt == 5 {
			expected = http.StatusTooManyRequests
		}
		if respWrong.StatusCode != expected {
			t.Fatalf("attempt %d: expected %d, got %d", attempt, expected, respWrong.StatusCode)
		}
	}

	// 6. Requesting a new OTP does not reset the lockout while the old code is alive.
	respLocked := h.doJSON(t, http.MethodPost, "/api/v1/auth/otp/request", "", auth.OTPRequestInput{
		Phone: "+77010000004",
	})
	respLocked.Body.Close()
	if respLocked.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on OTP request during lockout, got %d", respLocked.StatusCode)
	}

	// 7. After the locked code expires a fresh OTP can be requested and verified.
	h.advanceClock(6 * time.Minute)
	respOTPReq2 := h.doJSON(t, http.MethodPost, "/api/v1/auth/otp/request", "", auth.OTPRequestInput{
		Phone: "+77010000004",
	})
	if respOTPReq2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on second OTP request, got %d", respOTPReq2.StatusCode)
	}
	otpResp2 := decodeBody[auth.OTPRequestResponse](t, respOTPReq2)

	respTooSoon := h.doJSON(t, http.MethodPost, "/api/v1/auth/otp/request", "", auth.OTPRequestInput{
		Phone: "+77010000004",
	})
	respTooSoon.Body.Close()
	if respTooSoon.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on OTP resend within cooldown, got %d", respTooSoon.StatusCode)
	}

	respVerify := h.doJSON(t, http.MethodPost, "/api/v1/auth/otp/verify", "", auth.OTPVerifyRequest{
		Phone: "+77010000004",
		Code:  otpResp2.DebugCode,
	})
	if respVerify.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on OTP verify, got %d", respVerify.StatusCode)
	}
	otpPair := decodeBody[auth.TokenPairResponse](t, respVerify)
	if otpPair.User.ID != seed.PatientUserID {
		t.Fatalf("expected PatientUserID, got %s", otpPair.User.ID)
	}
}

func TestRBACForbiddenAuditAndCrossPatientQRIsolation(t *testing.T) {
	h := newAuthTestHarness(t)
	ctx := context.Background()

	// Seed an active prescription + item owned by PatientUserID (981105303419).
	var diagID int
	if err := h.pool.QueryRow(ctx, `SELECT id FROM icd10_codes WHERE code = 'J18.9'`).Scan(&diagID); err != nil {
		t.Fatalf("lookup J18.9: %v", err)
	}
	rxID := uuid.New()
	itemID := uuid.New()
	formID := uuid.MustParse("20000000-0000-0000-0000-000000000015")
	if _, err := h.pool.Exec(ctx, `
		INSERT INTO prescriptions (id, prescription_number, doctor_id, clinic_id, patient_id, diagnosis_id, status, valid_until)
		VALUES ($1, $2, $3, $4, $5, $6, 'active', $7)
	`, rxID, "RX-AUTH-"+rxID.String()[:8], seed.DoctorUserID, seed.ClinicOrgID, seed.PatientUserID, diagID, time.Now().UTC().Add(30*24*time.Hour)); err != nil {
		t.Fatalf("insert active prescription: %v", err)
	}
	if _, err := h.pool.Exec(ctx, `
		INSERT INTO prescription_items (id, prescription_id, medicine_form_id, dosage_value, dosage_unit, frequency, duration_days, quantity_prescribed)
		VALUES ($1, $2, $3, 500.00, 'mg', '2x/day', 5, 5)
	`, itemID, rxID, formID); err != nil {
		t.Fatalf("insert prescription item: %v", err)
	}

	// Authenticate adult patient and child patient.
	loginAs := func(iin string) string {
		r := h.doJSON(t, http.MethodPost, "/api/v1/auth/login", "", auth.LoginPasswordRequest{
			IIN:      iin,
			Password: seed.DemoPassword,
		})
		if r.StatusCode != http.StatusOK {
			t.Fatalf("login %s status %d", iin, r.StatusCode)
		}
		return decodeBody[auth.TokenPairResponse](t, r).AccessToken
	}
	adultToken := loginAs("981105303419")
	childToken := loginAs("150510500112")

	// 1. Patient calling doctor-only endpoint -> 403 + auth:forbidden in audit_logs.
	respRBAC := h.doJSON(t, http.MethodGet, "/api/v1/test/doctor-only", adultToken, nil)
	respRBAC.Body.Close()
	if respRBAC.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for patient on doctor-only route, got %d", respRBAC.StatusCode)
	}

	var rbacForbiddenCount int
	if err := h.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM audit_logs
		WHERE actor_id = $1 AND action = 'auth:forbidden' AND entity_type = 'http_route'
	`, seed.PatientUserID).Scan(&rbacForbiddenCount); err != nil {
		t.Fatalf("query rbac audit: %v", err)
	}
	if rbacForbiddenCount != 1 {
		t.Fatalf("expected 1 auth:forbidden http_route audit entry, got %d", rbacForbiddenCount)
	}

	// 2. Cross-patient QR access: child patient tries to issue QR for adult's item -> 403 + audit entry.
	respCrossQR := h.doJSON(t, http.MethodPost, "/api/v1/prescription-items/"+itemID.String()+"/qr", childToken, nil)
	respCrossQR.Body.Close()
	if respCrossQR.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-patient QR request, got %d", respCrossQR.StatusCode)
	}

	var crossForbiddenCount int
	if err := h.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM audit_logs
		WHERE actor_id = $1 AND action = 'auth:forbidden' AND entity_type = 'prescription_item' AND entity_id = $2
	`, seed.ChildUserID, itemID).Scan(&crossForbiddenCount); err != nil {
		t.Fatalf("query cross-patient audit: %v", err)
	}
	if crossForbiddenCount != 1 {
		t.Fatalf("expected 1 cross-patient auth:forbidden audit entry, got %d", crossForbiddenCount)
	}

	// 3. Owning patient can issue QR token -> 200.
	respOwnerQR := h.doJSON(t, http.MethodPost, "/api/v1/prescription-items/"+itemID.String()+"/qr", adultToken, nil)
	respOwnerQR.Body.Close()
	if respOwnerQR.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for owning patient QR issuance, got %d", respOwnerQR.StatusCode)
	}

	// 4. Full hash chain integrity must remain valid across all recorded audit events.
	chainRes, err := h.auditLogger.VerifyChain(ctx, h.pool)
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if !chainRes.Valid {
		t.Fatalf("expected valid audit chain, got %+v", chainRes)
	}
}

func TestAuthValidationEdgeCases(t *testing.T) {
	h := newAuthTestHarness(t)
	ctx := context.Background()

	// Malformed JSON requests return 400 across auth endpoints.
	for _, ep := range []string{"/api/v1/auth/login", "/api/v1/auth/login/eds", "/api/v1/auth/otp/request", "/api/v1/auth/otp/verify", "/api/v1/auth/refresh"} {
		req, _ := http.NewRequest(http.MethodPost, h.server.URL+ep, bytes.NewBufferString("{bad-json"))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s request: %v", ep, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s malformed JSON: expected 400, got %d", ep, resp.StatusCode)
		}
	}

	// Empty password -> 401; unknown IIN -> 401.
	respEmptyPW := h.doJSON(t, http.MethodPost, "/api/v1/auth/login", "", auth.LoginPasswordRequest{IIN: "840315301294"})
	respEmptyPW.Body.Close()
	if respEmptyPW.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for empty password, got %d", respEmptyPW.StatusCode)
	}
	respUnknownIIN := h.doJSON(t, http.MethodPost, "/api/v1/auth/login", "", auth.LoginPasswordRequest{IIN: "999999999999", Password: "x"})
	respUnknownIIN.Body.Close()
	if respUnknownIIN.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unknown IIN, got %d", respUnknownIIN.StatusCode)
	}

	// EDS empty challenge -> 400; valid pharmacist EDS -> 200; unverified doctor EDS -> 403.
	respNoChallenge := h.doJSON(t, http.MethodPost, "/api/v1/auth/login/eds", "", auth.LoginEDSRequest{IIN: "920721402851", CMSSignature: "abc"})
	respNoChallenge.Body.Close()
	if respNoChallenge.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty EDS challenge, got %d", respNoChallenge.StatusCode)
	}

	pharmChallenge := h.edsChallenge(t)
	pharmCMS, err := pki.CreateTestEnvelope(testNCASecret, "920721402851", "PHARM-CERT-01", []byte(pharmChallenge))
	if err != nil {
		t.Fatalf("CreateTestEnvelope pharm: %v", err)
	}
	respPharmEDS := h.doJSON(t, http.MethodPost, "/api/v1/auth/login/eds", "", auth.LoginEDSRequest{
		IIN:          "920721402851",
		Challenge:    pharmChallenge,
		CMSSignature: pharmCMS,
	})
	if respPharmEDS.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on pharmacist EDS login, got %d", respPharmEDS.StatusCode)
	}
	pharmPair := decodeBody[auth.TokenPairResponse](t, respPharmEDS)

	// Logout with empty refresh token -> 401; malformed JSON on logout -> 400.
	respBadLogout := h.doJSON(t, http.MethodPost, "/api/v1/auth/logout", pharmPair.AccessToken, auth.LogoutRequest{})
	respBadLogout.Body.Close()
	if respBadLogout.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on empty logout token, got %d", respBadLogout.StatusCode)
	}

	// Unverified doctor profile -> 403 on EDS login.
	if _, err := h.pool.Exec(ctx, `UPDATE doctor_profiles SET is_verified = false WHERE user_id = $1`, seed.DoctorUserID); err != nil {
		t.Fatalf("unverify doctor: %v", err)
	}
	docChallenge := h.edsChallenge(t)
	docCMS, _ := pki.CreateTestEnvelope(testNCASecret, "840315301294", "DOC-CERT-01", []byte(docChallenge))
	respUnverified := h.doJSON(t, http.MethodPost, "/api/v1/auth/login/eds", "", auth.LoginEDSRequest{
		IIN:          "840315301294",
		Challenge:    docChallenge,
		CMSSignature: docCMS,
	})
	respUnverified.Body.Close()
	if respUnverified.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for unverified doctor EDS, got %d", respUnverified.StatusCode)
	}

	// OTP edge cases: empty phone -> 400; non-patient phone -> 403; verify without request -> 401.
	respOTPBadPhone := h.doJSON(t, http.MethodPost, "/api/v1/auth/otp/request", "", auth.OTPRequestInput{})
	respOTPBadPhone.Body.Close()
	if respOTPBadPhone.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on empty OTP phone, got %d", respOTPBadPhone.StatusCode)
	}
	respOTPDoctor := h.doJSON(t, http.MethodPost, "/api/v1/auth/otp/request", "", auth.OTPRequestInput{Phone: "+77010000002"})
	respOTPDoctor.Body.Close()
	if respOTPDoctor.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on non-patient OTP request, got %d", respOTPDoctor.StatusCode)
	}
	respOTPMissing := h.doJSON(t, http.MethodPost, "/api/v1/auth/otp/verify", "", auth.OTPVerifyRequest{Phone: "+77010000004", Code: "123456"})
	respOTPMissing.Body.Close()
	if respOTPMissing.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on missing OTP challenge, got %d", respOTPMissing.StatusCode)
	}
}

func TestVerifyOTPRejectsAccountWithoutRoles(t *testing.T) {
	h := newAuthTestHarness(t)
	ctx := context.Background()

	respReq := h.doJSON(t, http.MethodPost, "/api/v1/auth/otp/request", "", auth.OTPRequestInput{
		Phone: "+77010000004",
	})
	if respReq.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on OTP request, got %d", respReq.StatusCode)
	}
	otp := decodeBody[auth.OTPRequestResponse](t, respReq)

	if _, err := h.pool.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1`, seed.PatientUserID); err != nil {
		t.Fatalf("delete roles: %v", err)
	}

	respVerify := h.doJSON(t, http.MethodPost, "/api/v1/auth/otp/verify", "", auth.OTPVerifyRequest{
		Phone: "+77010000004",
		Code:  otp.DebugCode,
	})
	respVerify.Body.Close()
	if respVerify.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for account without roles, got %d", respVerify.StatusCode)
	}
}
