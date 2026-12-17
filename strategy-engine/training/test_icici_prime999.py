import unittest
from decimal import Decimal as D

from icici_prime999 import prime_999_nse_delivery


class Prime999ScheduleTests(unittest.TestCase):
    def test_prime999_nse_delivery_rates(self):
        model = prime_999_nse_delivery(slippage_bps=D("0"))
        buy = model.side_cost("BUY", 100, D("100"))
        sell = model.side_cost("SELL", 100, D("100"))
        self.assertEqual(buy.brokerage, D("22.00"))
        self.assertEqual(buy.exchange, D("0.31"))
        self.assertEqual(buy.stt, D("10.00"))
        self.assertEqual(buy.stamp_duty, D("1.50"))
        self.assertEqual(sell.dp, D("20.00"))
        self.assertEqual(sell.stt, D("10.00"))
        self.assertEqual(model.schedule.brokerage_cap_per_order, None)

    def test_slippage_must_be_explicit(self):
        with self.assertRaises(TypeError):
            prime_999_nse_delivery()


if __name__ == "__main__":
    unittest.main()
