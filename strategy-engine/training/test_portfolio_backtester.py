import unittest
from datetime import date, timedelta

from portfolio_backtester import EquityPortfolioSimulator
from policy import EquityPolicy


class EquityPortfolioSimulatorTests(unittest.TestCase):
    def setUp(self):
        self.sim = EquityPortfolioSimulator(100_000, EquityPolicy())

    def open_one(self, cost_bps=20):
        return self.sim.open_position("p1", "ABC", "BANKING", 100, 100,
                                      date(2025, 1, 1), cost_bps)

    def test_target_is_net_of_round_trip_cost_and_sells_full_quantity(self):
        p = self.open_one(20)
        target = p.target_price
        events = self.sim.on_trading_session(date(2025, 1, 2), {"ABC": target})
        close = next(e for e in events if e["type"] == "POSITION_CLOSED")
        self.assertEqual(close["quantity_sold"], 100)
        self.assertEqual(close["reason"], "6_PERCENT_NET_TARGET")
        self.assertAlmostEqual(close["net_return"], 0.06, places=8)
        self.assertEqual(len(self.sim.positions), 0)

    def test_red_flag_requests_owner_and_never_auto_sells(self):
        self.open_one()
        events = self.sim.on_trading_session(
            date(2025, 1, 2), {"ABC": 95},
            {"ABC": {"severity": "CRITICAL", "reason": "material adverse event"}}
        )
        alert = next(e for e in events if e["type"] == "EQUITY_RED_FLAG")
        self.assertTrue(alert["requires_owner_decision"])
        self.assertFalse(alert["auto_sell"])
        self.assertIn("p1", self.sim.positions)

    def test_owner_can_reject_red_flag_and_position_stays_open(self):
        self.open_one()
        self.sim.on_trading_session(date(2025, 1, 2), {"ABC": 95},
                                    {"ABC": {"severity": "WARNING", "reason": "test"}})
        event = self.sim.resolve_red_flag("p1", False, 95)
        self.assertEqual(event["type"], "RED_FLAG_REJECTED_BY_OWNER")
        self.assertIn("p1", self.sim.positions)

    def test_owner_approved_exit_is_explicit(self):
        self.open_one()
        self.sim.on_trading_session(date(2025, 1, 2), {"ABC": 95},
                                    {"ABC": {"severity": "CRITICAL", "reason": "test"}})
        event = self.sim.resolve_red_flag("p1", True, 95)
        self.assertEqual(event["reason"], "OWNER_APPROVED_EXCEPTIONAL_EXIT")
        self.assertTrue(event["owner_approved"])
        self.assertEqual(event["quantity_sold"], 100)

    def test_five_session_cash_decision_never_forces_purchase(self):
        events = []
        for i in range(5):
            events += self.sim.on_trading_session(date(2025, 1, 1) + timedelta(days=i), {})
        decision = next(e for e in events if e["type"] == "CASH_DEPLOYMENT_DECISION")
        self.assertEqual(decision["action"], "REMAIN_IN_CASH")
        self.assertFalse(decision["force_purchase"])

    def test_five_session_review_presents_best_ranked_candidate(self):
        events = []
        for i in range(5):
            events += self.sim.on_trading_session(
                date(2025, 1, 1) + timedelta(days=i), {},
                ranked_qualifying_candidates=[{"symbol": "XYZ", "rank": 1}]
            )
        decision = next(e for e in events if e["type"] == "CASH_DEPLOYMENT_DECISION")
        self.assertEqual(decision["top_qualifying_candidate"]["symbol"], "XYZ")
        self.assertEqual(decision["action"], "PRESENT_TOP_RANKED_CANDIDATE")

    def test_allocation_limits_are_enforced(self):
        with self.assertRaises(ValueError):
            self.sim.open_position("too-large", "BIG", "BANKING", 250, 100,
                                   date(2025, 1, 1), 20)

    def test_no_routine_stop_loss(self):
        self.open_one()
        events = self.sim.on_trading_session(date(2025, 1, 2), {"ABC": 1})
        self.assertFalse(any(e["type"] == "POSITION_CLOSED" for e in events))
        self.assertIn("p1", self.sim.positions)


if __name__ == "__main__":
    unittest.main()
