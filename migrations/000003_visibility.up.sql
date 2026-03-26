-- Document visibility: private (OU-only), restricted (OU + listed groups), internal (all users)
ALTER TABLE documents ADD COLUMN visibility VARCHAR(20) NOT NULL DEFAULT 'private'
  CHECK (visibility IN ('private', 'restricted', 'internal'));

-- Access groups for restricted documents
CREATE TABLE document_access_groups (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    document_id UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    group_name  VARCHAR(255) NOT NULL,
    CONSTRAINT uq_doc_access_group UNIQUE (document_id, group_name)
);

CREATE INDEX idx_dag_document_id ON document_access_groups(document_id);
CREATE INDEX idx_dag_group ON document_access_groups(group_name);
