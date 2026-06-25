CREATE TABLE IF NOT EXISTS claims (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    external_id     TEXT NOT NULL UNIQUE,
    contract_id     UUID NOT NULL REFERENCES contracts(id),
    procedure_code  TEXT NOT NULL,
    network_type    TEXT NOT NULL DEFAULT 'in_network',
    paid_amount     NUMERIC(10, 2) NOT NULL,
    expected_amount NUMERIC(10, 2),
    variance        NUMERIC(10, 2),
    status          TEXT NOT NULL DEFAULT 'pending',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
