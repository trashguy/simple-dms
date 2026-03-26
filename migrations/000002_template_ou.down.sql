DROP INDEX IF EXISTS idx_templates_default_per_type_global;
DROP INDEX IF EXISTS idx_templates_default_per_type_ou;
CREATE UNIQUE INDEX idx_templates_default_per_type
    ON templates(document_type) WHERE is_default = TRUE;
DROP INDEX IF EXISTS idx_templates_ou_id;
ALTER TABLE templates DROP COLUMN IF EXISTS ou_id;
