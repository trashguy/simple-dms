CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pg_trgm";

-- Organizational Units
CREATE TABLE ous (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name       VARCHAR(255) NOT NULL,
    slug       VARCHAR(255) NOT NULL,
    parent_id  UUID REFERENCES ous(id) ON DELETE RESTRICT,
    path       TEXT NOT NULL,
    depth      INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_ous_slug_parent UNIQUE (parent_id, slug)
);

CREATE INDEX idx_ous_parent_id ON ous(parent_id);
CREATE INDEX idx_ous_path ON ous USING gist (path gist_trgm_ops);

-- Users
CREATE TABLE users (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    external_id  VARCHAR(255) NOT NULL UNIQUE,
    email        VARCHAR(255) NOT NULL UNIQUE,
    display_name VARCHAR(255) NOT NULL,
    groups       TEXT[] NOT NULL DEFAULT '{}',
    is_service   BOOLEAN NOT NULL DEFAULT FALSE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_users_external_id ON users(external_id);

-- API Keys
CREATE TABLE api_keys (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name         VARCHAR(255) NOT NULL,
    key_hash     VARCHAR(255) NOT NULL,
    key_prefix   VARCHAR(12) NOT NULL UNIQUE,
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    scopes       TEXT[] NOT NULL DEFAULT '{}',
    expires_at   TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at   TIMESTAMPTZ
);

CREATE INDEX idx_api_keys_user_id ON api_keys(user_id);
CREATE INDEX idx_api_keys_prefix ON api_keys(key_prefix);

-- Group-to-Role Mappings
CREATE TABLE group_role_mappings (
    id      UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    "group" VARCHAR(255) NOT NULL,
    role    VARCHAR(50) NOT NULL CHECK (role IN ('viewer', 'editor', 'approver', 'admin')),
    ou_id   UUID REFERENCES ous(id) ON DELETE CASCADE,

    CONSTRAINT uq_group_role_ou UNIQUE ("group", role, ou_id)
);

CREATE INDEX idx_grm_group ON group_role_mappings("group");
CREATE INDEX idx_grm_ou_id ON group_role_mappings(ou_id);

-- Templates
CREATE TABLE templates (
    id            UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name          VARCHAR(255) NOT NULL UNIQUE,
    document_type VARCHAR(50) NOT NULL CHECK (document_type IN ('sop', 'runbook', 'dr', 'policy')),
    s3_key        TEXT NOT NULL,
    content_hash  VARCHAR(64) NOT NULL,
    version       INT NOT NULL DEFAULT 1,
    is_default    BOOLEAN NOT NULL DEFAULT FALSE,
    created_by    UUID NOT NULL REFERENCES users(id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_templates_type ON templates(document_type);
CREATE UNIQUE INDEX idx_templates_default_per_type
    ON templates(document_type) WHERE is_default = TRUE;

-- Documents
CREATE TABLE documents (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    document_number VARCHAR(50) NOT NULL UNIQUE,
    title           VARCHAR(500) NOT NULL,
    document_type   VARCHAR(50) NOT NULL CHECK (document_type IN ('sop', 'runbook', 'dr', 'policy')),
    status          VARCHAR(50) NOT NULL DEFAULT 'draft'
                    CHECK (status IN ('draft', 'in_review', 'approved', 'superseded', 'archived')),
    ou_id           UUID NOT NULL REFERENCES ous(id),
    current_version INT NOT NULL DEFAULT 0,
    created_by      UUID NOT NULL REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE INDEX idx_documents_ou_id ON documents(ou_id);
CREATE INDEX idx_documents_status ON documents(status);
CREATE INDEX idx_documents_type ON documents(document_type);
CREATE INDEX idx_documents_created_by ON documents(created_by);
CREATE INDEX idx_documents_title_trgm ON documents USING gin (title gin_trgm_ops);

-- Document Versions
CREATE TABLE document_versions (
    id             UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    document_id    UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    version_number INT NOT NULL,
    s3_key         TEXT NOT NULL,
    content_hash   VARCHAR(64) NOT NULL,
    change_note    TEXT NOT NULL DEFAULT '',
    created_by     UUID NOT NULL REFERENCES users(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    size_bytes     BIGINT NOT NULL DEFAULT 0,

    CONSTRAINT uq_doc_version UNIQUE (document_id, version_number)
);

CREATE INDEX idx_versions_document_id ON document_versions(document_id);

-- Document Number Sequences
CREATE TABLE document_number_sequences (
    ou_id         UUID NOT NULL REFERENCES ous(id),
    document_type VARCHAR(50) NOT NULL,
    last_number   INT NOT NULL DEFAULT 0,

    PRIMARY KEY (ou_id, document_type)
);

-- Approval Rules
CREATE TABLE approval_rules (
    id             UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    ou_id          UUID NOT NULL REFERENCES ous(id) ON DELETE CASCADE,
    document_type  VARCHAR(50) NOT NULL CHECK (document_type IN ('sop', 'runbook', 'dr', 'policy')),
    min_approvals  INT NOT NULL DEFAULT 1 CHECK (min_approvals > 0),
    approver_group VARCHAR(255) NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_approval_rule UNIQUE (ou_id, document_type, approver_group)
);

-- Approval Requests
CREATE TABLE approval_requests (
    id             UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    document_id    UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    version_number INT NOT NULL,
    status         VARCHAR(50) NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'approved', 'rejected', 'canceled')),
    requested_by   UUID NOT NULL REFERENCES users(id),
    comment        TEXT NOT NULL DEFAULT '',
    diff_from_ver  INT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_approval_version FOREIGN KEY (document_id, version_number)
        REFERENCES document_versions(document_id, version_number)
);

CREATE INDEX idx_approvals_document_id ON approval_requests(document_id);
CREATE INDEX idx_approvals_status ON approval_requests(status);
CREATE INDEX idx_approvals_requested_by ON approval_requests(requested_by);

-- Approval Votes
CREATE TABLE approval_votes (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    approval_request_id UUID NOT NULL REFERENCES approval_requests(id) ON DELETE CASCADE,
    reviewer_id         UUID NOT NULL REFERENCES users(id),
    decision            VARCHAR(50) NOT NULL CHECK (decision IN ('approved', 'rejected')),
    comment             TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_vote_per_reviewer UNIQUE (approval_request_id, reviewer_id)
);

CREATE INDEX idx_votes_request_id ON approval_votes(approval_request_id);
