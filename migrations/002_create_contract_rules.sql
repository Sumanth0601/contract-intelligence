CREATE TABLE IF NOT EXISTS contract_rules (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    contract_id    UUID NOT NULL REFERENCES contracts(id) ON DELETE CASCADE,
    procedure_code TEXT NOT NULL,
    network_type   TEXT NOT NULL DEFAULT 'in_network',
    rate           NUMERIC(10, 2) NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (contract_id, procedure_code, network_type)
);
