-- 000002_search_indexes.up.sql
-- Adds pg_trgm trigram GIN indexes and composite query indexes for <100ms catalog,
-- patient prescription history, and audit-log filtering queries.

CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- ICD-10 autocomplete (code + localized names)
CREATE INDEX IF NOT EXISTS idx_icd10_codes_code_trgm
    ON icd10_codes USING gin (code gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_icd10_codes_name_ru_trgm
    ON icd10_codes USING gin (name_ru gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_icd10_codes_name_kz_trgm
    ON icd10_codes USING gin (name_kz gin_trgm_ops);

-- INN medications and trade brands autocomplete
CREATE INDEX IF NOT EXISTS idx_medicines_inn_ru_trgm
    ON medicines USING gin (inn_name_ru gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_medicines_inn_kz_trgm
    ON medicines USING gin (inn_name_kz gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_medicines_inn_en_trgm
    ON medicines USING gin (inn_name_en gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_medicine_brands_trade_name_trgm
    ON medicine_brands USING gin (trade_name gin_trgm_ops);

-- Patient & doctor history and audit-log queries
CREATE INDEX IF NOT EXISTS idx_prescriptions_patient_status_created_at
    ON prescriptions (patient_id, status, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_audit_logs_action_created_at
    ON audit_logs (action, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_audit_logs_actor_created_at
    ON audit_logs (actor_id, created_at DESC);
