UPDATE referral_codes SET code = upper(btrim(code));
UPDATE referrals SET code = upper(btrim(code));
ALTER TABLE referral_codes ADD CONSTRAINT referral_codes_code_upper_check CHECK (code = upper(btrim(code)));
ALTER TABLE share_links ADD CONSTRAINT share_links_target_type_check
    CHECK (target_type IN ('listing', 'shop', 'seller', 'referral'));
