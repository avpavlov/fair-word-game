-- +goose Up

-- The service's own account: deploys the contracts and finalizes rounds.
CREATE TABLE service_account (
    id            boolean PRIMARY KEY DEFAULT true CHECK (id), -- allows a single row
    address       text NOT NULL,
    encrypted_key bytea NOT NULL
);

-- Next transaction nonce of each account that sends transactions.
CREATE TABLE nonces (
    address    text PRIMARY KEY,
    next_nonce bigint NOT NULL
);

-- Each deployment of the contracts; the latest is the current one. A new one is
-- made when the chain is wiped.
CREATE TABLE deployments (
    id          bigserial PRIMARY KEY,
    address     text NOT NULL, -- the WordGame contract
    deployed_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE deployments;
DROP TABLE nonces;
DROP TABLE service_account;
