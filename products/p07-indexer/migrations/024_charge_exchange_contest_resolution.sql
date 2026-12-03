-- 024_charge_exchange_contest_resolution.sql (Additive constraint-only over 001..023)
-- Permits ChargeDeposit.ContestAnswered and ChargeDeposit.CompletionRejected event kinds
-- in chainview.observed_event and chainview.exchange_event_log without adding table columns.

ALTER TABLE chainview.observed_event
    DROP CONSTRAINT observed_event_kind_check,
    ADD CONSTRAINT observed_event_kind_check CHECK (kind IN (
        'paid', 'refunded', 'invalidated', 'cashout', 'rental',
        'locked', 'delivered', 'disputed', 'released', 'cancelled', 'claim-skipped', 'credited',
        'charge_deposited', 'charge_completed', 'charge_contested',
        'charge_contest_answered', 'charge_completion_rejected',
        'charge_refunded', 'charge_spent',
        'won_paid', 'redeem_initiated', 'redeem_completed', 'redeem_refunded', 'usdc_redeemed'
    ));

ALTER TABLE chainview.exchange_event_log
    DROP CONSTRAINT exchange_event_log_event_kind_check,
    ADD CONSTRAINT exchange_event_log_event_kind_check CHECK (event_kind IN (
        'charge_deposited', 'charge_completed', 'charge_contested',
        'charge_contest_answered', 'charge_completion_rejected',
        'charge_refunded', 'charge_spent',
        'won_paid', 'redeem_initiated', 'redeem_completed', 'redeem_refunded', 'usdc_redeemed'
    ));
