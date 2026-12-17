import unittest
from datetime import date

from policy import (
    DerivativesCandidate, DerivativesPolicy, EquityPolicy,
    equity_net_target_price, equity_red_flag_action, equity_time_window_action,
    validate_derivatives_candidate, validate_equity_allocation,
)


class EquityPolicyTests(unittest.TestCase):
    def test_net_target_includes_round_trip_costs(self):
        self.assertAlmostEqual(equity_net_target_price(100, 20), 106.2)

    def test_red_flag_never_auto_sells(self):
        action = equity_red_flag_action("CRITICAL", "governance warning")
        self.assertTrue(action["requires_owner_decision"])
        self.assertFalse(action["auto_sell"])

    def test_five_session_decision_does_not_force_purchase(self):
        action = equity_time_window_action(5)
        self.assertTrue(action["decision_due"])
        self.assertFalse(action["force_purchase"])

    def test_allocation_limits(self):
        ok = validate_equity_allocation(100000, 20000, 30000, 80000)
        self.assertTrue(ok.approved_for_paper)
        rejected = validate_equity_allocation(100000, 25000, 30000, 80000)
        self.assertFalse(rejected.approved_for_paper)

    def test_equity_policy_keeps_hard_target_and_no_auto_stop(self):
        policy = EquityPolicy()
        self.assertEqual(policy.net_target, 0.06)
        self.assertFalse(policy.auto_stop_loss)
        self.assertFalse(policy.red_flag_auto_sell)


class DerivativesPolicyTests(unittest.TestCase):
    def candidate(self, **changes):
        values = dict(
            underlying="BANKNIFTY", entry_date=date(2026, 12, 17),
            allocated_capital=100000, estimated_net_profit=6500,
            max_loss=12000, margin_required=70000, hedge_verified=True,
            payoff_verified=True, legs=(),
        )
        values.update(changes)
        return DerivativesCandidate(**values)

    def test_hedged_candidate_passes(self):
        result = validate_derivatives_candidate(self.candidate(), 0)
        self.assertTrue(result.approved_for_paper)
        self.assertEqual(result.target_net_profit, 6000)

    def test_unhedged_candidate_rejected(self):
        result = validate_derivatives_candidate(self.candidate(hedge_verified=False), 0)
        self.assertFalse(result.approved_for_paper)

    def test_unverified_payoff_rejected(self):
        result = validate_derivatives_candidate(self.candidate(payoff_verified=False), 0)
        self.assertFalse(result.approved_for_paper)

    def test_two_trade_monthly_cap(self):
        result = validate_derivatives_candidate(self.candidate(), 2)
        self.assertFalse(result.approved_for_paper)

    def test_profit_target_is_on_allocated_capital(self):
        result = validate_derivatives_candidate(self.candidate(estimated_net_profit=5999), 0)
        self.assertFalse(result.approved_for_paper)


if __name__ == "__main__":
    unittest.main()
