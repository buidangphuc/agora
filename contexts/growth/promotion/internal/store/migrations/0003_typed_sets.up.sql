UPDATE vouchers SET code = upper(btrim(code));
ALTER TABLE vouchers ADD CONSTRAINT vouchers_code_upper_check CHECK (code = upper(btrim(code)));

UPDATE subscription_plans SET limits = jsonb_build_object(
    'max_listings', jsonb_build_object('unlimited', limits->>'max_listings' = '-1', 'count', GREATEST((limits->>'max_listings')::bigint, 0)),
    'featured_listings', jsonb_build_object('unlimited', limits->>'featured_listings' = '-1', 'count', GREATEST((limits->>'featured_listings')::bigint, 0)),
    'analytics', limits->>'analytics',
    'priority_support', (limits->>'priority_support')::boolean
);
ALTER TABLE subscription_plans
    ALTER COLUMN limits DROP DEFAULT,
    ADD CONSTRAINT subscription_plans_limits_check CHECK ((
        limits->>'analytics' IN ('basic', 'advanced')
        AND jsonb_typeof(limits->'priority_support') = 'boolean'
        AND jsonb_typeof(limits->'max_listings'->'unlimited') = 'boolean'
        AND jsonb_typeof(limits->'max_listings'->'count') = 'number'
        AND limits->'max_listings'->'count' >= '0'::jsonb
        AND jsonb_typeof(limits->'featured_listings'->'unlimited') = 'boolean'
        AND jsonb_typeof(limits->'featured_listings'->'count') = 'number'
        AND limits->'featured_listings'->'count' >= '0'::jsonb
    ) IS TRUE);
