ALTER TABLE referral_rewards ADD CONSTRAINT referral_rewards_reason_check CHECK (reason IN ('invitee_first_order'));
