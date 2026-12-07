-- +goose Up

-- Medals minted on chain, as read from the contract's MedalAwarded events.
CREATE TABLE medals (
    token_id bigint PRIMARY KEY,                      -- round id x 10 + rank
    round_id bigint NOT NULL REFERENCES rounds (id),
    rank     smallint NOT NULL CHECK (rank BETWEEN 1 AND 3), -- 1 gold, 2 silver, 3 bronze
    winner   text NOT NULL REFERENCES users (username),
    holder   text NOT NULL REFERENCES users (username) -- who holds it now
);

-- +goose Down
DROP TABLE medals;
