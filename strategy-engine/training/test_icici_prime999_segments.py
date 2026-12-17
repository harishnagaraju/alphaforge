import unittest
from decimal import Decimal as D
from icici_prime999_segments import prime_999_nse_intraday, prime_999_nse_futures, Prime999OptionsCostModel


class Prime999SegmentTests(unittest.TestCase):
    def test_intraday_and_futures_schedules(self):
        intra = prime_999_nse_intraday(slippage_bps=D("0"))
        fut = prime_999_nse_futures(slippage_bps=D("0"))
        self.assertEqual(intra.schedule.brokerage_rate, D("0.00022"))
        self.assertEqual(intra.schedule.stt_sell_rate, D("0.00025"))
        self.assertEqual(fut.schedule.brokerage_rate, D("0.00022"))
        self.assertEqual(fut.schedule.stt_sell_rate, D("0.0005"))
        self.assertEqual(fut.schedule.exchange_rate, D("0.0000183"))

    def test_options_brokerage_per_lot_each_side(self):
        model = Prime999OptionsCostModel(slippage_bps=D("0"))
        buy = model.side_cost("BUY", 2, 15, D("100"))
        sell = model.side_cost("SELL", 2, 15, D("100"))
        self.assertEqual(buy["brokerage"], "98.00")
        self.assertEqual(sell["brokerage"], "98.00")
        self.assertEqual(buy["stt"], "0")
        self.assertEqual(sell["stt"], "45.00")

    def test_invalid_options_inputs_fail_closed(self):
        model = Prime999OptionsCostModel(slippage_bps=D("0"))
        with self.assertRaises(ValueError):
            model.side_cost("BUY", 0, 15, D("100"))


if __name__ == "__main__":
    unittest.main()
