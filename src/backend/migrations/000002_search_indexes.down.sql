-- 000002_search_indexes.down.sql
-- Reverts trigram and composite query indexes added in 000002.

DROP INDEX IF EXISTS idx_audit_logs_actor_created_at;
DROP INDEX IF EXISTS idx_audit_logs_action_created_at;
DROP INDEX IF EXISTS idx_prescriptions_patient_status_created_at;
DROP INDEX IF EXISTS idx_medicine_brands_trade_name_trgm;
DROP INDEX IF EXISTS idx_medicines_inn_en_trgm;
DROP INDEX IF EXISTS idx_medicines_inn_kz_trgm;
DROP INDEX IF EXISTS idx_medicines_inn_ru_trgm;
DROP INDEX IF EXISTS idx_icd10_codes_name_kz_trgm;
DROP INDEX IF EXISTS idx_icd10_codes_name_ru_trgm;
DROP INDEX IF EXISTS idx_icd10_codes_code_trgm;
