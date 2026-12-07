-- +goose Up

-- Rounds of the current and earlier deployments. A round's id is also its id
-- on chain.
CREATE TABLE rounds (
    id                 bigserial PRIMARY KEY,
    deployment_id      bigint NOT NULL REFERENCES deployments (id),
    deadline           timestamptz NOT NULL,
    encrypted_solution bytea NOT NULL, -- salt and word, encrypted by the keystore
    status             text NOT NULL CHECK (status IN ('pending', 'started', 'revealed', 'finalized')),
    tx_hash            text,           -- the startRound transaction, once mined
    created_at         timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE rounds;
