ALTER TABLE ad_campaigns ADD COLUMN unbilled_clicks BIGINT NOT NULL DEFAULT 0;

CREATE TABLE ad_click_days (
    campaign_id VARCHAR(64) NOT NULL,
    day         DATE NOT NULL,
    clicker_key TEXT NOT NULL,
    PRIMARY KEY (campaign_id, day, clicker_key)
);
CREATE INDEX ad_click_days_day_idx ON ad_click_days (day);
