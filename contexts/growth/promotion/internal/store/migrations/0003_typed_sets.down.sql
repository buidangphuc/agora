ALTER TABLE subscription_plans
    DROP CONSTRAINT subscription_plans_limits_check,
    ALTER COLUMN limits SET DEFAULT '{}';
UPDATE subscription_plans SET limits = jsonb_build_object(
    'max_listings', CASE WHEN (limits->'max_listings'->>'unlimited')::boolean THEN '-1' ELSE limits->'max_listings'->>'count' END,
    'featured_listings', CASE WHEN (limits->'featured_listings'->>'unlimited')::boolean THEN '-1' ELSE limits->'featured_listings'->>'count' END,
    'analytics', limits->>'analytics',
    'priority_support', limits->>'priority_support'
);
ALTER TABLE vouchers DROP CONSTRAINT vouchers_code_upper_check;
