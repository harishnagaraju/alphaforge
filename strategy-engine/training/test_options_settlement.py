import unittest
from decimal import Decimal as D
from options_settlement import estimate_option_expiry_settlement,PhysicalSettlementSchedule
class SettlementTests(unittest.TestCase):
 def call(self,**kw):
  base=dict(option_type="CALL",side="BUY",lots=1,lot_size=15,strike=D("22000"),underlying_settlement=D("22100"),settlement_type="CASH");base.update(kw);return estimate_option_expiry_settlement(**base)
 def test_cash_long_exercise_stt(self):
  r=self.call();self.assertEqual(r["incremental_stt"],"2.25");self.assertEqual(r["cash_settlement_pnl_after_charges"],"1497.75")
 def test_cash_short_no_exercise_stt(self):
  r=self.call(side="SELL");self.assertEqual(r["incremental_stt"],"0.00");self.assertEqual(r["cash_settlement_pnl_after_charges"],"-1500.00")
 def test_otm_expires_worthless(self):
  self.assertEqual(self.call(underlying_settlement=D("21900"))["status"],"EXPIRES_WORTHLESS")
 def test_physical_requires_schedule(self):
  with self.assertRaises(ValueError): self.call(settlement_type="PHYSICAL")
 def test_physical_call_buyer_takes_delivery(self):
  r=self.call(settlement_type="PHYSICAL",lot_size=100,strike=D("500"),underlying_settlement=D("520"),physical_schedule=PhysicalSettlementSchedule())
  self.assertEqual(r["physical_share_action"],"BUY_SHARES");self.assertEqual(r["delivery_notional"],"50000.00");self.assertEqual(r["incremental_brokerage"],"75.00")
 def test_physical_put_buyer_delivers(self):
  r=self.call(option_type="PUT",strike=D("500"),underlying_settlement=D("480"),lot_size=100,settlement_type="PHYSICAL",physical_schedule=PhysicalSettlementSchedule())
  self.assertEqual(r["physical_share_action"],"DELIVER_SHARES")
if __name__=="__main__": unittest.main()
