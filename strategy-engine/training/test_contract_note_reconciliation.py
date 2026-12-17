import csv,tempfile,unittest
from decimal import Decimal as D
from pathlib import Path
from contract_note_reconciliation import reconcile,KEYS,COMPONENTS

def row(brokerage="49.00",trade_id="T1"):
 d=dict(trade_id=trade_id,trade_date="2026-12-17",segment="OPTIONS",symbol="NIFTY",side="BUY")
 d.update({c:"0.00" for c in COMPONENTS}); d["brokerage"]=brokerage; return d
def write(p,rows):
 with open(p,"w",newline="") as f:
  w=csv.DictWriter(f,fieldnames=list(KEYS)+list(COMPONENTS)); w.writeheader(); w.writerows(rows)
class ReconciliationTests(unittest.TestCase):
 def test_match(self):
  with tempfile.TemporaryDirectory() as d:
   a,e=Path(d)/"a.csv",Path(d)/"e.csv"; write(a,[row()]);write(e,[row()])
   self.assertEqual(reconcile(a,e)["status"],"RECONCILED_WITHIN_TOLERANCE")
 def test_component_delta(self):
  with tempfile.TemporaryDirectory() as d:
   a,e=Path(d)/"a.csv",Path(d)/"e.csv";write(a,[row("50")]);write(e,[row("49")])
   self.assertEqual(reconcile(a,e)["component_variance_totals"]["brokerage"],"1.00")
 def test_unmatched_reported(self):
  with tempfile.TemporaryDirectory() as d:
   a,e=Path(d)/"a.csv",Path(d)/"e.csv";write(a,[row()]);write(e,[])
   self.assertEqual(reconcile(a,e)["unmatched_actual_count"],1)
 def test_duplicate_rejected(self):
  with tempfile.TemporaryDirectory() as d:
   a,e=Path(d)/"a.csv",Path(d)/"e.csv";write(a,[row(),row()]);write(e,[row()])
   with self.assertRaises(ValueError): reconcile(a,e)
if __name__=="__main__": unittest.main()
