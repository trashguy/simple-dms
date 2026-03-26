-- Add optional OU scoping to templates
ALTER TABLE templates ADD COLUMN ou_id UUID REFERENCES ous(id) ON DELETE CASCADE;

CREATE INDEX idx_templates_ou_id ON templates(ou_id);

-- Replace the default-per-type unique index with default-per-type-per-ou
DROP INDEX IF EXISTS idx_templates_default_per_type;
CREATE UNIQUE INDEX idx_templates_default_per_type_ou
    ON templates(document_type, ou_id) WHERE is_default = TRUE;
-- Global defaults (ou_id IS NULL)
CREATE UNIQUE INDEX idx_templates_default_per_type_global
    ON templates(document_type) WHERE is_default = TRUE AND ou_id IS NULL;
