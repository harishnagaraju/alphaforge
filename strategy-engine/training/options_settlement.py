"""Expiry settlement estimator. Physical rates beyond ICICI brokerage must be verified/configured."""
from dataclasses import dataclass
from decimal import Decimal,ROUND_HALF_UP
D=Decimal
def money(x): return x.quantize(D("0.01"),rounding=ROUND_HALF_UP)
@dataclass(frozen=True)
class PhysicalSettlementSchedule:
 brokerage_rate:D=D("0.0015")
 stt_buy_rate:D=D("0.001")
 stt_sell_rate:D=D("0.001")
 stamp_buy_rate:D=D("0")
 exchange_rate:D=D("0")
 sebi_rate:D=D("0.000001")
 gst_rate:D=D("0.18")
 def __post_init__(self):
  for n in ("brokerage_rate","stt_buy_rate","stt_sell_rate","stamp_buy_rate","exchange_rate","sebi_rate","gst_rate"):
   v=getattr(self,n)
   if not isinstance(v,D) or not v.is_finite() or v<0 or v>1: raise ValueError(f"{n} must be a Decimal fraction in [0,1]")
def estimate_option_expiry_settlement(*,option_type,side,lots,lot_size,strike,underlying_settlement,settlement_type,physical_schedule=None):
 typ,side,kind=option_type.upper(),side.upper(),settlement_type.upper()
 if typ not in ("CALL","PUT") or side not in ("BUY","SELL"): raise ValueError("option_type CALL/PUT and side BUY/SELL required")
 if kind not in ("CASH","PHYSICAL"): raise ValueError("settlement_type must be CASH or PHYSICAL")
 if isinstance(lots,bool) or not isinstance(lots,int) or lots<=0 or isinstance(lot_size,bool) or not isinstance(lot_size,int) or lot_size<=0: raise ValueError("lots and lot_size must be positive integers")
 for n,v in (("strike",strike),("underlying_settlement",underlying_settlement)):
  if not isinstance(v,D) or not v.is_finite() or v<=0: raise ValueError(f"{n} must be positive Decimal")
 units=lots*lot_size; per=max(underlying_settlement-strike,D("0")) if typ=="CALL" else max(strike-underlying_settlement,D("0"))
 intrinsic=money(per*units)
 if intrinsic==0: return {"status":"EXPIRES_WORTHLESS","settlement_type":kind,"intrinsic_value":"0.00","incremental_total_charges":"0.00","physical_share_action":"NONE"}
 if kind=="CASH":
  stt=money(intrinsic*D("0.0015")) if side=="BUY" else D("0.00")
  cash=intrinsic if side=="BUY" else -intrinsic
  return {"status":"ITM_CASH_SETTLEMENT","settlement_type":kind,"option_type":typ,"side":side,"units":units,
   "intrinsic_value":str(intrinsic),"incremental_stt":str(stt),"incremental_brokerage":"0.00",
   "incremental_total_charges":str(stt),"cash_settlement_pnl_before_charges":str(cash),
   "cash_settlement_pnl_after_charges":str(cash-stt),"physical_share_action":"NONE",
   "note":"Incremental exercise STT only; premium-trade charges are separate."}
 if physical_schedule is None: raise ValueError("physical_schedule is mandatory; configure and verify physical-delivery statutory rates")
 action=("BUY_SHARES" if typ=="CALL" else "DELIVER_SHARES") if side=="BUY" else ("DELIVER_SHARES" if typ=="CALL" else "BUY_SHARES")
 notional=money(strike*units); s=physical_schedule
 brokerage=money(notional*s.brokerage_rate); stt=money(notional*(s.stt_buy_rate if action=="BUY_SHARES" else s.stt_sell_rate))
 stamp=money(notional*s.stamp_buy_rate) if action=="BUY_SHARES" else D("0")
 exchange=money(notional*s.exchange_rate); sebi=money(notional*s.sebi_rate); gst=money((brokerage+exchange+sebi)*s.gst_rate)
 total=sum((brokerage,stt,stamp,exchange,sebi,gst),D("0"))
 return {"status":"ITM_PHYSICAL_DELIVERY","settlement_type":kind,"option_type":typ,"side":side,"units":units,
  "intrinsic_value":str(intrinsic),"delivery_notional":str(notional),"physical_share_action":action,
  "incremental_brokerage":str(brokerage),"incremental_stt":str(stt),"stamp_duty":str(stamp),
  "exchange":str(exchange),"sebi":str(sebi),"gst":str(gst),"incremental_total_charges":str(total),
  "note":"Physical statutory rates are configurable estimates; reconcile each component to current broker contract notes."}
