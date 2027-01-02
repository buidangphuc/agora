DROP INDEX idx_reviews_media_urls;
DROP INDEX idx_reviews_pictures_unsettled;
ALTER TABLE reviews DROP COLUMN picture_location;
