package audit_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/database"
	"github.com/xjam-byte/erx-platform/backend/internal/seed"
	"github.com/xjam-byte/erx-platform/backend/internal/testutil"
)

func TestAuditRecordAndVerifyChainPG16(t *testing.T) {
	pool := testutil.SetupSeededDB(t)
	ctx := context.Background()
	logger := audit.NewPGLoggerWithPool(pool)

	actorID := seed.DoctorUserID
	e1 := uuid.New()
	e2 := uuid.New()

	// 1. Record using bound *pgxpool.Pool (db = nil).
	if err := logger.Record(ctx, nil, audit.Entry{
		ActorID:    &actorID,
		Action:     "auth:login",
		EntityType: "user",
		EntityID:   &actorID,
		Payload:    map[string]any{"method": "password"},
		IPAddress:  "127.0.0.1",
		UserAgent:  "go-test",
	}); err != nil {
		t.Fatalf("Record with bound pool: %v", err)
	}

	// 2. Record using explicit pgx.Tx.
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		return logger.Record(ctx, tx, audit.Entry{
			ActorID:    &actorID,
			Action:     "prescription:create",
			EntityType: "prescription",
			EntityID:   &e1,
			Payload:    map[string]any{"number": "RX-2026-0001"},
		})
	}); err != nil {
		t.Fatalf("Record with pgx.Tx: %v", err)
	}

	// 3. Record using explicit *pgxpool.Pool.
	if err := logger.Record(ctx, pool, audit.Entry{
		ActorID:    &actorID,
		Action:     "prescription:sign",
		EntityType: "prescription",
		EntityID:   &e2,
		Payload:    map[string]any{"status": "active"},
	}); err != nil {
		t.Fatalf("Record with explicit pool: %v", err)
	}

	// 4. Verify intact chain.
	res, err := logger.VerifyChain(ctx, pool)
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if !res.Valid || res.CheckedCount != 3 || res.BrokenAtID != nil {
		t.Fatalf("expected valid 3-record chain, got %#v", res)
	}

	// 5. Immutability trigger blocks direct UPDATE and DELETE on audit_logs.
	if _, err := pool.Exec(ctx, `UPDATE audit_logs SET payload = '{"number":"TAMPERED"}'::jsonb WHERE id = 2`); err == nil {
		t.Fatal("expected immutability trigger to reject UPDATE on audit_logs")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM audit_logs WHERE id = 3`); err == nil {
		t.Fatal("expected immutability trigger to reject DELETE on audit_logs")
	}

	// 6. With trigger disabled (simulating superuser DB tampering), VerifyChain detects IP and payload tampering.
	if _, err := pool.Exec(ctx, `ALTER TABLE audit_logs DISABLE TRIGGER trg_audit_logs_immutable`); err != nil {
		t.Fatalf("disable immutability trigger: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, `ALTER TABLE audit_logs ENABLE TRIGGER trg_audit_logs_immutable`)
	}()

	if _, err := pool.Exec(ctx, `UPDATE audit_logs SET ip_address = '10.9.9.9' WHERE id = 1`); err != nil {
		t.Fatalf("tamper audit ip_address: %v", err)
	}
	ipTamperedRes, err := logger.VerifyChain(ctx, pool)
	if err != nil {
		t.Fatalf("VerifyChain after ip tamper: %v", err)
	}
	if ipTamperedRes.Valid || ipTamperedRes.BrokenAtID == nil || *ipTamperedRes.BrokenAtID != 1 {
		t.Fatalf("expected BrokenAtID=1 after ip_address tamper, got %#v", ipTamperedRes)
	}
	if _, err := pool.Exec(ctx, `UPDATE audit_logs SET ip_address = '127.0.0.1' WHERE id = 1`); err != nil {
		t.Fatalf("restore audit ip_address: %v", err)
	}

	if _, err := pool.Exec(ctx, `UPDATE audit_logs SET payload = '{"number":"TAMPERED"}'::jsonb WHERE id = 2`); err != nil {
		t.Fatalf("tamper audit row: %v", err)
	}
	tamperedRes, err := logger.VerifyChain(ctx, pool)
	if err != nil {
		t.Fatalf("VerifyChain after tamper: %v", err)
	}
	if tamperedRes.Valid || tamperedRes.BrokenAtID == nil || *tamperedRes.BrokenAtID != 2 {
		t.Fatalf("expected BrokenAtID=2 after payload tamper, got %#v", tamperedRes)
	}
}
