DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_enum
        WHERE enumlabel = 'sberbank_ast'
          AND enumtypid = 'source_name'::regtype
    ) THEN
        ALTER TYPE source_name ADD VALUE 'sberbank_ast';
    END IF;
END $$;

ALTER TABLE valuation_results
    ADD COLUMN IF NOT EXISTS model_id TEXT NOT NULL DEFAULT 'comparables_v1';

ALTER TABLE jobs
    ADD COLUMN IF NOT EXISTS model_id TEXT NOT NULL DEFAULT 'comparables_v1';
