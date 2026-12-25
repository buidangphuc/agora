ALTER TABLE listing_variants
    ADD COLUMN options JSONB NOT NULL DEFAULT '[]',
    ADD CONSTRAINT listing_variants_options_array CHECK (jsonb_typeof(options) = 'array');
