ALTER TABLE reviews ADD COLUMN picture_location VARCHAR(8) NOT NULL DEFAULT 'PUBLIC'
    CONSTRAINT reviews_picture_location_check CHECK (picture_location IN ('PUBLIC', 'MOVING', 'PRIVATE', 'CLEARING'));

CREATE INDEX idx_reviews_pictures_unsettled ON reviews (id)
    WHERE cardinality(media_urls) > 0
      AND picture_location <> CASE WHEN hidden_at IS NULL THEN 'PUBLIC' ELSE 'PRIVATE' END;

CREATE INDEX idx_reviews_media_urls ON reviews USING GIN (media_urls);
