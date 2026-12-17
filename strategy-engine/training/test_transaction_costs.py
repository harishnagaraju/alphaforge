import unittest
from decimal import Decimal as D

from transaction_costs import EquityCostSchedule, IndianEquityCostModel


def schedule(**overrides):
    values = dict(
        brokerage_rate=D("0.0003"), brokerage_cap_per_order=D("20"),
        brokerage_min_per_order=D("0"), exchange_rate=D("0.0000345"),
        sebi_rate=D("0.000001"), stt_buy_rate=D("0.001"),
        stt_sell_rate=D("0.001"), stamp_buy_rate=D("0.00015"),
        gst_rate=D("0.18"), dp_charge_per_sell_order=D("15"),
        slippage_bps=D("2"),
    )
    values.update(overrides)
    return EquityCostSchedule(**values)


class IndianEquityCostTests(unittest.TestCase):
    def setUp(self):
        self.model = IndianEquityCostModel(schedule())

    def test_each_component_and_buy_sell_differences(self):
        buy = self.model.side_cost("BUY", 100, D("100"))
        sell = self.model.side_cost("SELL", 100, D("100"))
        self.assertEqual(buy.brokerage, D("3.00"))
        self.assertEqual(buy.exchange, D("0.35"))
        self.assertEqual(buy.sebi, D("0.01"))
        self.assertEqual(buy.stt, D("10.00"))
        self.assertEqual(buy.stamp_duty, D("1.50"))
        self.assertEqual(buy.dp, D("0.00"))
        self.assertEqual(buy.slippage, D("2.00"))
        self.assertEqual(sell.stamp_duty, D("0.00"))
        self.assertEqual(sell.dp, D("15.00"))
        self.assertEqual(sell.stt, D("10.00"))
        self.assertGreater(sell.total, buy.total)

    def test_brokerage_cap_and_minimum(self):
        capped = IndianEquityCostModel(schedule(brokerage_rate=D("0.01")))
        self.assertEqual(capped.side_cost("BUY", 100, D("100")).brokerage, D("20.00"))
        minimum = IndianEquityCostModel(schedule(
            brokerage_rate=D("0.000001"), brokerage_min_per_order=D("5")))
        self.assertEqual(minimum.side_cost("BUY", 1, D("100")).brokerage, D("5.00"))

    def test_gst_components_are_configurable(self):
        no_gst = IndianEquityCostModel(schedule(
            gst_on_brokerage=False, gst_on_exchange=False, gst_on_sebi=False))
        self.assertEqual(no_gst.side_cost("BUY", 100, D("100")).gst, D("0.00"))

    def test_rounding_is_component_level_paise_half_up(self):
        tiny = IndianEquityCostModel(schedule(
            brokerage_rate=D("0"), brokerage_cap_per_order=D("1"),
            exchange_rate=D("0.00005"), sebi_rate=D("0"),
            stt_buy_rate=D("0"), stt_sell_rate=D("0"),
            stamp_buy_rate=D("0"), gst_rate=D("0"),
            dp_charge_per_sell_order=D("0"), slippage_bps=D("0")))
        self.assertEqual(tiny.side_cost("BUY", 1, D("100")).exchange, D("0.01"))

    def test_invalid_or_missing_configuration_fails_closed(self):
        with self.assertRaises(TypeError):
            EquityCostSchedule(brokerage_rate=D("0.001"))
        with self.assertRaises(ValueError):
            schedule(exchange_rate=D("-0.1"))
        with self.assertRaises(ValueError):
            schedule(stt_buy_rate=D("1.1"))
        with self.assertRaises(ValueError):
            schedule(brokerage_cap_per_order=D("0"))
        with self.assertRaises(ValueError):
            schedule(rounding="BANKERS")

    def test_invalid_order_and_zero_quantity(self):
        with self.assertRaises(ValueError):
            self.model.side_cost("BUY", 0, D("100"))
        with self.assertRaises(ValueError):
            self.model.side_cost("BUY", 1, D("0"))
        with self.assertRaises(ValueError):
            self.model.side_cost("HOLD", 1, D("100"))

    def test_round_trip_and_target_price_net_profit_invariant(self):
        quantity, entry = 100, D("100")
        target = self.model.target_exit_price(quantity, entry, D("0.06"))
        net = self.model.net_pnl(quantity, entry, target)
        required = (D(quantity) * entry * D("0.06")).quantize(D("0.01"))
        self.assertGreaterEqual(net, required)
        self.assertLess(self.model.net_pnl(quantity, entry, target - D("0.01")), required)
        breakdown = self.model.report(quantity, entry, target)
        self.assertEqual(D(breakdown["net_pnl"]), net)
        self.assertEqual(D(breakdown["costs"]["round_trip_total"]),
                         self.model.round_trip(quantity, entry, target).total)

    def test_exit_costs_are_price_dependent(self):
        low = self.model.round_trip(100, D("100"), D("105")).total
        high = self.model.round_trip(100, D("100"), D("120")).total
        self.assertGreater(high, low)


if __name__ == "__main__":
    unittest.main()
