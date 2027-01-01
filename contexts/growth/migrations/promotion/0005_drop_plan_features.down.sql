ALTER TABLE subscription_plans ADD COLUMN features TEXT[] NOT NULL DEFAULT '{}';
