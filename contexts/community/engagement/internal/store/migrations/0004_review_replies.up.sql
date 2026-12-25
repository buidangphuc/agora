CREATE TABLE review_replies (
    review_id  VARCHAR(64) PRIMARY KEY REFERENCES reviews (id) ON DELETE CASCADE,
    seller_id  VARCHAR(64) NOT NULL,
    body       TEXT        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 500),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_review_replies_seller_id ON review_replies (seller_id);
