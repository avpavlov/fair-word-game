-- +goose Up

-- Medals minted on chain, as read from the contract's MedalAwarded events.
CREATE TABLE medals (
    token_id        bigint PRIMARY KEY,                               -- round id x 10 + rank
    round_id        bigint NOT NULL REFERENCES rounds (id),
    rank            smallint NOT NULL CHECK (rank BETWEEN 1 AND 3),   -- 1 gold, 2 silver, 3 bronze
    winner          text NOT NULL REFERENCES users (username),
    holder          text NOT NULL REFERENCES users (username),        -- who holds it now
    pending_tx_hash text,                                             -- a transfer or burn sent but not settled yet
    tx_sent         timestamptz                                       -- when it was sent
);

-- +goose Down
DROP TABLE medals;
