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


    def test_prime999_cost_model_integrates_and_hits_six_percent_net(self):
        from decimal import Decimal as D
        from icici_prime999 import prime_999_nse_delivery
        sim = EquityPortfolioSimulator(100_000, EquityPolicy(),
                                       cost_model=prime_999_nse_delivery(slippage_bps=D("0")))
        p = sim.open_position("fee1", "ABC", "BANKING", 100, 100, date(2025, 1, 1))
        self.assertGreater(p.entry_cost, 30)
        self.assertAlmostEqual(sim.cash, 100_000 - 10_000 - p.entry_cost, places=2)
        target = p.target_price
        events = sim.on_trading_session(date(2025, 1, 2), {"ABC": target})
        close = next(e for e in events if e["type"] == "POSITION_CLOSED")
        self.assertGreaterEqual(close["net_return"], 0.06)
        self.assertEqual(close["cost_model"], "ICICI_PRIME999_NSE_DELIVERY")
        self.assertAlmostEqual(close["total_transaction_cost"],
                               close["entry_cost"] + close["exit_cost"], places=2)

    def test_prime999_dp_charge_only_once_per_symbol_per_sell_date(self):
        from decimal import Decimal as D
        from icici_prime999 import prime_999_nse_delivery
        sim = EquityPortfolioSimulator(100_000, EquityPolicy(),
                                       cost_model=prime_999_nse_delivery(slippage_bps=D("0")))
        sim.open_position("fee1", "ABC", "BANKING", 50, 100, date(2025, 1, 1))
        sim.open_position("fee2", "ABC", "BANKING", 50, 100, date(2025, 1, 1))
        sim.on_trading_session(date(2025, 1, 2), {"ABC": 110})
        closes = [e for e in sim.events if e["type"] == "POSITION_CLOSED"]
        self.assertEqual(len(closes), 2)
        self.assertEqual(sum(e["exit_cost"] for e in closes),
                         sum(e["exit_cost"] - 20 for e in closes) + 20)

    def test_legacy_basis_point_fallback_remains_explicit(self):
        p = self.open_one(20)
        self.assertIsNone(p.cost_model)
        self.assertEqual(self.sim.events[-1]["cost_model"], "LEGACY_ROUND_TRIP_BPS")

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

    def test_overlapping_positions_produce_portfolio_level_curve(self):
        self.sim.open_position("p1", "ABC", "BANKING", 100, 100,
                               date(2025, 1, 1), 20)
        self.sim.open_position("p2", "XYZ", "IT", 100, 100,
                               date(2025, 1, 1), 20)
        self.sim.on_trading_session(date(2025, 1, 2), {"ABC": 105, "XYZ": 90})
        snap = self.sim.equity_curve[-1]
        self.assertEqual(snap["open_positions"], 2)
        self.assertAlmostEqual(snap["market_value"], 19500)
        self.assertAlmostEqual(snap["portfolio_equity"], self.sim.cash + 19500)
        self.assertLess(snap["drawdown_fraction"], 0)

    def test_portfolio_drawdown_uses_peak_to_trough_equity(self):
        self.sim.open_position("p1", "ABC", "BANKING", 100, 100,
                               date(2025, 1, 1), 0)
        self.sim.on_trading_session(date(2025, 1, 2), {"ABC": 105})
        self.sim.on_trading_session(date(2025, 1, 3), {"ABC": 90})
        self.assertAlmostEqual(self.sim.max_drawdown_fraction, (99000 / 100500) - 1, places=6)

    def test_split_preserves_position_cost_basis_and_value(self):
        p = self.open_one(0)
        self.sim.apply_stock_split("p1", 2.0, date(2025, 1, 2))
        self.assertEqual(p.quantity, 200)
        self.assertAlmostEqual(p.entry_price, 50)
        self.sim.on_trading_session(date(2025, 1, 2), {"ABC": 50})
        self.assertAlmostEqual(self.sim.equity_curve[-1]["market_value"], 10000)
        self.assertAlmostEqual(p.net_return_at(50), 0.0)

    def test_dividend_accrues_on_ex_date_and_settles_on_payment_date(self):
        p = self.open_one(0)
        cash_before = self.sim.cash
        self.sim.apply_cash_dividend("p1", 2.0, date(2025, 1, 2))
        self.assertAlmostEqual(self.sim.cash, cash_before)
        self.assertAlmostEqual(p.net_return_at(100), 0.02)
        self.sim.on_trading_session(date(2025, 1, 2), {"ABC": 104})
        self.assertNotIn("p1", self.sim.positions)
        snap = self.sim.equity_curve[-1]
        self.assertAlmostEqual(snap["dividends_receivable"], 200)
        equity_before_payment = snap["portfolio_equity"]
        self.sim.settle_cash_dividend("p1", date(2025, 2, 1))
        self.assertAlmostEqual(self.sim.cash, equity_before_payment)
        summary = self.sim.portfolio_summary()
        self.assertAlmostEqual(summary["cash"], equity_before_payment)
        self.assertAlmostEqual(summary["dividends_receivable"], 0)
        self.assertAlmostEqual(summary["portfolio_equity"], equity_before_payment)

    def test_missing_price_uses_last_mark_but_flags_it_stale(self):
        self.open_one(0)
        self.sim.on_trading_session(date(2025, 1, 2), {"ABC": 101})
        self.sim.on_trading_session(date(2025, 1, 3), {})
        snap = self.sim.equity_curve[-1]
        self.assertEqual(snap["stale_mark_symbols"], ["ABC"])
        self.assertAlmostEqual(snap["market_value"], 10100)

    def test_summary_reports_portfolio_metrics(self):
        self.open_one(0)
        self.sim.on_trading_session(date(2025, 1, 2), {"ABC": 101})
        summary = self.sim.portfolio_summary()
        self.assertTrue(summary["research_only"])
        self.assertEqual(summary["open_positions"], 1)
        self.assertEqual(summary["sessions_processed"], 1)

    def test_no_routine_stop_loss(self):
        self.open_one()
        events = self.sim.on_trading_session(date(2025, 1, 2), {"ABC": 1})
        self.assertFalse(any(e["type"] == "POSITION_CLOSED" for e in events))
        self.assertIn("p1", self.sim.positions)


if __name__ == "__main__":
    unittest.main()
