package audit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Entry describes an append-only audit log event.
type Entry struct {
	ActorID    *uuid.UUID
	Action     string
	EntityType string
	EntityID   *uuid.UUID
	Payload    any
	IPAddress  string
	UserAgent  string
}

// ChainVerificationResult reports the integrity of the audit_logs hash chain.
type ChainVerificationResult struct {
	Valid        bool   `json:"valid"`
	CheckedCount int    `json:"checked_count"`
	BrokenAtID   *int64 `json:"broken_at_id,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

// Logger writes hash-chained audit records inside an active database transaction.
type Logger interface {
	AppendTx(ctx context.Context, tx pgx.Tx, entry Entry) error
}

// PGLogger stores tamper-evident hash-chained records in audit_logs and verifies chain integrity.
type PGLogger struct {
	pool *pgxpool.Pool
}

// NewPGLogger creates a new PostgreSQL audit logger.
func NewPGLogger() *PGLogger {
	return &PGLogger{}
}

// NewPGLoggerWithPool creates a PostgreSQL audit logger bound to pool for standalone Record calls.
func NewPGLoggerWithPool(pool *pgxpool.Pool) *PGLogger {
	return &PGLogger{pool: pool}
}

// Record appends an audit entry using an existing pgx.Tx, a *pgxpool.Pool, or the logger's bound pool when db is nil.
func (l *PGLogger) Record(ctx context.Context, db any, entry Entry) error {
	switch target := db.(type) {
	case pgx.Tx:
		if target == nil {
			return l.recordWithPool(ctx, l.pool, entry)
		}
		return l.AppendTx(ctx, target, entry)
	case *pgxpool.Pool:
		return l.recordWithPool(ctx, target, entry)
	case nil:
		return l.recordWithPool(ctx, l.pool, entry)
	default:
		return fmt.Errorf("unsupported audit db target %T", db)
	}
}

func (l *PGLogger) recordWithPool(ctx context.Context, pool *pgxpool.Pool, entry Entry) error {
	if pool == nil {
		return errors.New("audit database pool is nil")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin audit tx: %w", err)
	}
	defer func() {
		if rec := recover(); rec != nil {
			_ = tx.Rollback(context.Background())
			panic(rec)
		}
	}()
	if err := l.AppendTx(ctx, tx, entry); err != nil {
		_ = tx.Rollback(context.Background())
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit audit tx: %w", err)
	}
	return nil
}

// AppendTx appends an entry to audit_logs chained to the previous record's SHA-256 hash.
func (l *PGLogger) AppendTx(ctx context.Context, tx pgx.Tx, entry Entry) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('audit_logs_chain'))`); err != nil {
		return fmt.Errorf("acquire audit chain lock: %w", err)
	}

	var prevHash string
	err := tx.QueryRow(ctx, `SELECT COALESCE((SELECT record_hash FROM audit_logs ORDER BY id DESC LIMIT 1), '')`).Scan(&prevHash)
	if err != nil {
		return fmt.Errorf("query previous audit hash: %w", err)
	}

	var payloadBytes []byte
	if entry.Payload != nil {
		payloadBytes, err = json.Marshal(entry.Payload)
		if err != nil {
			return fmt.Errorf("marshal audit payload: %w", err)
		}
	}

	createdAt := time.Now().UTC().Truncate(time.Microsecond)
	recordHash := ComputeRecordHash(prevHash, entry, payloadBytes, createdAt)

	var prevPtr *string
	if prevHash != "" {
		prevPtr = &prevHash
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO audit_logs (
			prev_record_hash, record_hash, actor_id, action, entity_type, entity_id,
			payload, ip_address, user_agent, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`,
		prevPtr,
		recordHash,
		entry.ActorID,
		entry.Action,
		entry.EntityType,
		entry.EntityID,
		payloadBytes,
		nullIfEmpty(entry.IPAddress),
		nullIfEmpty(entry.UserAgent),
		createdAt,
	)
	if err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	return nil
}

// VerifyChain validates the entire audit_logs hash chain from row 1 to the latest row.
func (l *PGLogger) VerifyChain(ctx context.Context, pool *pgxpool.Pool) (*ChainVerificationResult, error) {
	if pool == nil {
		pool = l.pool
	}
	if pool == nil {
		return nil, errors.New("audit database pool is nil")
	}

	rows, err := pool.Query(ctx, `
		SELECT id, COALESCE(prev_record_hash, ''), record_hash, actor_id, action, entity_type, entity_id, payload,
		       COALESCE(ip_address, ''), COALESCE(user_agent, ''), created_at
		FROM audit_logs
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("query audit chain: %w", err)
	}
	defer rows.Close()

	res := &ChainVerificationResult{Valid: true}
	expectedPrev := ""

	for rows.Next() {
		var (
			id                      int64
			prevHash, recordHash    string
			action, entityType      string
			ipAddress, userAgent    string
			rowActorID, rowEntityID *uuid.UUID
			payload                 []byte
			createdAt               time.Time
		)
		if err := rows.Scan(&id, &prevHash, &recordHash, &rowActorID, &action, &entityType, &rowEntityID, &payload, &ipAddress, &userAgent, &createdAt); err != nil {
			return nil, fmt.Errorf("scan audit chain row: %w", err)
		}

		res.CheckedCount++
		if prevHash != expectedPrev {
			brokenID := id
			res.Valid = false
			res.BrokenAtID = &brokenID
			res.Reason = fmt.Sprintf("prev_record_hash mismatch at id=%d", id)
			return res, nil
		}

		recomputed := ComputeRecordHash(prevHash, Entry{
			ActorID:    rowActorID,
			Action:     action,
			EntityType: entityType,
			EntityID:   rowEntityID,
			IPAddress:  ipAddress,
			UserAgent:  userAgent,
		}, payload, createdAt)
		if recomputed != recordHash {
			brokenID := id
			res.Valid = false
			res.BrokenAtID = &brokenID
			res.Reason = fmt.Sprintf("record_hash mismatch at id=%d", id)
			return res, nil
		}

		expectedPrev = recordHash
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate audit chain: %w", err)
	}

	return res, nil
}

// ComputeRecordHash deterministically hashes an audit entry chained to prevHash.
// Timestamps are normalized to UTC microsecond precision to match PostgreSQL TIMESTAMPTZ storage.
func ComputeRecordHash(prevHash string, entry Entry, payload []byte, createdAt time.Time) string {
	h := sha256.New()
	h.Write([]byte(prevHash))
	h.Write([]byte("|"))
	if entry.ActorID != nil {
		h.Write([]byte(entry.ActorID.String()))
	}
	h.Write([]byte("|"))
	h.Write([]byte(entry.Action))
	h.Write([]byte("|"))
	h.Write([]byte(entry.EntityType))
	h.Write([]byte("|"))
	if entry.EntityID != nil {
		h.Write([]byte(entry.EntityID.String()))
	}
	h.Write([]byte("|"))
	h.Write(canonicalizePayload(payload))
	h.Write([]byte("|"))
	h.Write([]byte(createdAt.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)))
	h.Write([]byte("|"))
	h.Write([]byte(entry.IPAddress))
	h.Write([]byte("|"))
	h.Write([]byte(entry.UserAgent))
	return hex.EncodeToString(h.Sum(nil))
}

// canonicalizePayload normalizes JSON bytes (e.g., PostgreSQL JSONB pretty-spacing) into compact
// deterministic JSON so hashes match across Go marshaling and PostgreSQL round-trips.
func canonicalizePayload(payload []byte) []byte {
	trimmed := bytes.TrimSpace(payload)
	if len(trimmed) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return trimmed
	}
	compact, err := json.Marshal(parsed)
	if err != nil {
		return trimmed
	}
	return compact
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
