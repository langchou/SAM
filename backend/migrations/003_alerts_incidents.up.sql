-- 003_alerts_incidents.up.sql
-- Create alert_rules and incidents tables

CREATE TABLE alert_rules (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id      UUID NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    name            VARCHAR(255) NOT NULL,

    -- Rule type and configuration
    rule_type       VARCHAR(50) NOT NULL,
    config          JSONB NOT NULL,

    -- Notification configuration
    notify_channels JSONB NOT NULL DEFAULT '[]',

    -- Cooldown period to prevent alert storms
    cooldown        INTERVAL NOT NULL DEFAULT '5 minutes',

    is_enabled      BOOLEAN NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_alert_rules_service ON alert_rules(service_id);
CREATE INDEX idx_alert_rules_enabled ON alert_rules(is_enabled) WHERE is_enabled = true;

CREATE TABLE incidents (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id      UUID NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    alert_rule_id   UUID REFERENCES alert_rules(id) ON DELETE SET NULL,

    title           VARCHAR(500) NOT NULL,
    status          VARCHAR(20) NOT NULL DEFAULT 'open',
    severity        VARCHAR(20) NOT NULL DEFAULT 'warning',

    started_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    acknowledged_at TIMESTAMPTZ,
    resolved_at     TIMESTAMPTZ,

    -- Timeline notes
    notes           JSONB DEFAULT '[]',

    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_incidents_service ON incidents(service_id);
CREATE INDEX idx_incidents_status ON incidents(status) WHERE status != 'resolved';
CREATE INDEX idx_incidents_alert_rule ON incidents(alert_rule_id);
