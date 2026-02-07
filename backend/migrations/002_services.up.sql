-- 002_services.up.sql
-- Create services table

CREATE TABLE services (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            VARCHAR(255) NOT NULL,
    description     TEXT,

    -- Probe configuration
    probe_type      VARCHAR(20) NOT NULL,
    target_url      VARCHAR(2048) NOT NULL,
    probe_interval  INTERVAL NOT NULL DEFAULT '30 seconds',
    timeout         INTERVAL NOT NULL DEFAULT '10 seconds',

    -- HTTP-specific configuration (JSONB for flexibility)
    http_config     JSONB DEFAULT '{}',

    -- Status
    is_active       BOOLEAN NOT NULL DEFAULT true,
    current_status  VARCHAR(20) DEFAULT 'unknown',

    -- Grouping and tags
    group_name      VARCHAR(100),
    tags            JSONB DEFAULT '[]',

    -- Ownership
    owner_id        UUID REFERENCES users(id) ON DELETE SET NULL,
    team_id         UUID REFERENCES teams(id) ON DELETE SET NULL,

    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_services_active ON services(is_active) WHERE is_active = true;
CREATE INDEX idx_services_status ON services(current_status);
CREATE INDEX idx_services_group ON services(group_name);
CREATE INDEX idx_services_tags ON services USING GIN(tags);
CREATE INDEX idx_services_owner ON services(owner_id);
CREATE INDEX idx_services_team ON services(team_id);
