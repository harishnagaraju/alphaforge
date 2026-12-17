import unittest
from derivatives_payoff import (
    DerivativeLeg, calculate_structure_risk, combined_expiry_pnl,
    protective_hedge_verified, target_exit_decision,
)


class DerivativesPayoffTests(unittest.TestCase):
    def test_bull_call_debit_spread_has_bounded_max_loss(self):
        legs = [
            DerivativeLeg("CALL", "BUY", "2027-01-28", 1, 15, 100, 22000),
            DerivativeLeg("CALL", "SELL", "2027-01-28", 1, 15, 40, 22500),
        ]
        self.assertTrue(protective_hedge_verified(legs))
        risk = calculate_structure_risk(legs, 10000, 5000, 100, 1000)
        self.assertTrue(risk.approved, risk.reason)
        self.assertAlmostEqual(risk.max_loss, 1000.0)
        self.assertEqual(risk.net_target_currency, 600.0)

    def test_naked_short_call_rejected(self):
        legs = [DerivativeLeg("CALL", "SELL", "2027-01-28", 1, 15, 100, 22000)]
        self.assertFalse(protective_hedge_verified(legs))
        risk = calculate_structure_risk(legs, 10000, 1000, 100, 1000)
        self.assertFalse(risk.approved)

    def test_long_future_requires_protective_long_put(self):
        legs = [
            DerivativeLeg("FUTURE", "BUY", "2027-01-28", 1, 15, 22000),
            DerivativeLeg("PUT", "BUY", "2027-01-28", 1, 15, 80, 21800),
        ]
        self.assertTrue(protective_hedge_verified(legs))
        risk = calculate_structure_risk(legs, 100000, 50000, 200, 7000)
        self.assertTrue(risk.approved, risk.reason)

    def test_hedge_must_cover_short_units(self):
        legs = [
            DerivativeLeg("CALL", "SELL", "2027-01-28", 2, 15, 100, 22000),
            DerivativeLeg("CALL", "BUY", "2027-01-28", 1, 15, 50, 22500),
        ]
        self.assertFalse(protective_hedge_verified(legs))

    def test_hedge_units_cannot_be_reused_across_multiple_shorts(self):
        legs = [
            DerivativeLeg("CALL", "SELL", "2027-01-28", 1, 15, 100, 22000),
            DerivativeLeg("CALL", "SELL", "2027-01-28", 1, 15, 80, 22100),
            DerivativeLeg("CALL", "BUY", "2027-01-28", 1, 15, 50, 22500),
        ]
        self.assertFalse(protective_hedge_verified(legs))

    def test_max_loss_must_fit_allocated_capital(self):
        legs = [
            DerivativeLeg("CALL", "BUY", "2027-01-28", 1, 15, 100, 22000),
            DerivativeLeg("CALL", "SELL", "2027-01-28", 1, 15, 40, 22500),
        ]
        risk = calculate_structure_risk(legs, 500, 100, 100, 1000)
        self.assertFalse(risk.approved)
        self.assertIn("maximum loss", risk.reason)

    def test_margin_must_fit_allocated_capital(self):
        legs = [
            DerivativeLeg("CALL", "BUY", "2027-01-28", 1, 15, 100, 22000),
            DerivativeLeg("CALL", "SELL", "2027-01-28", 1, 15, 40, 22500),
        ]
        risk = calculate_structure_risk(legs, 10000, 10001, 100, 1000)
        self.assertFalse(risk.approved)
        self.assertIn("margin", risk.reason)

    def test_combined_payoff_subtracts_costs(self):
        legs = [
            DerivativeLeg("CALL", "BUY", "2027-01-28", 1, 15, 100, 22000),
            DerivativeLeg("CALL", "SELL", "2027-01-28", 1, 15, 40, 22500),
        ]
        self.assertAlmostEqual(combined_expiry_pnl(legs, 22300, 100), 3500.0)

    def test_all_legs_must_share_expiry(self):
        legs = [
            DerivativeLeg("CALL", "BUY", "2027-01-28", 1, 15, 100, 22000),
            DerivativeLeg("CALL", "SELL", "2027-02-25", 1, 15, 40, 22500),
        ]
        risk = calculate_structure_risk(legs, 10000, 5000, 100, 1000)
        self.assertFalse(risk.approved)
        self.assertIn("expiry", risk.reason)

    def test_target_closes_every_leg_at_six_percent_net(self):
        decision = target_exit_decision(600, 10000)
        self.assertEqual(decision["action"], "CLOSE_ALL_LEGS")
        self.assertTrue(decision["close_all_legs"])
        self.assertFalse(target_exit_decision(599.99, 10000)["close_all_legs"])


if __name__ == "__main__":
    unittest.main()
