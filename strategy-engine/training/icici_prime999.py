"""ICICI Direct Prime 999 NSE cash-delivery schedule.

Rates are transcribed from ICICI Direct's published brokerage/statutory page
as checked 2026-12-17. Verify against the customer's active plan and contract
notes before any financial use. Slippage is deliberately supplied by caller.
"""
from decimal import Decimal as D

from transaction_costs import EquityCostSchedule, IndianEquityCostModel


def prime_999_nse_delivery(*, slippage_bps: D) -> IndianEquityCostModel:
    return IndianEquityCostModel(EquityCostSchedule(
        brokerage_rate=D("0.0022"),       # 0.22% Prime 999 delivery
        brokerage_cap_per_order=None,     # no cap stated for this plan
        brokerage_min_per_order=D("0"),
        exchange_rate=D("0.0000307"),     # NSE cash incl. IPFT, 0.00307%
        sebi_rate=D("0.000001"),          # 0.0001%
        stt_buy_rate=D("0.001"),          # delivery STT 0.1%
        stt_sell_rate=D("0.001"),
        stamp_buy_rate=D("0.00015"),      # delivery stamp duty 0.015%
        gst_rate=D("0.18"),
        dp_charge_per_sell_order=D("20"), # CDSL per scrip sold/day; see aggregation caveat
        slippage_bps=slippage_bps,
    ))
