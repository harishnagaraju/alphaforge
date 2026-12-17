"""ICICI Direct Prime 999 segment cost schedules (research estimates).

Brokerage rates follow the user's supplied Prime 999 schedule; statutory
rates follow the published ICICI Direct schedule checked 2026-12-17.
Slippage is mandatory and separately supplied. Options brokerage is modeled
per lot per executed side/order. Verify against contract notes.
"""
from decimal import Decimal as D
from transaction_costs import EquityCostSchedule, IndianEquityCostModel


def prime_999_nse_intraday(*, slippage_bps: D) -> IndianEquityCostModel:
    return IndianEquityCostModel(EquityCostSchedule(
        brokerage_rate=D("0.00022"), brokerage_cap_per_order=None,
        exchange_rate=D("0.0000307"), sebi_rate=D("0.000001"),
        stt_buy_rate=D("0"), stt_sell_rate=D("0.00025"),
        stamp_buy_rate=D("0.00003"), gst_rate=D("0.18"),
        dp_charge_per_sell_order=D("0"), slippage_bps=slippage_bps))


def prime_999_nse_futures(*, slippage_bps: D) -> IndianEquityCostModel:
    return IndianEquityCostModel(EquityCostSchedule(
        brokerage_rate=D("0.00022"), brokerage_cap_per_order=None,
        exchange_rate=D("0.0000183"), sebi_rate=D("0.000001"),
        stt_buy_rate=D("0"), stt_sell_rate=D("0.0005"),
        stamp_buy_rate=D("0.00002"), gst_rate=D("0.18"),
        dp_charge_per_sell_order=D("0"), slippage_bps=slippage_bps))


class Prime999OptionsCostModel:
    """Options premium turnover charges plus ₹49 per lot per executed side."""
    def __init__(self, *, slippage_bps: D, brokerage_per_lot: D = D("49")):
        for name, value in (("slippage_bps", slippage_bps),
                            ("brokerage_per_lot", brokerage_per_lot)):
            if not isinstance(value, D) or not value.is_finite() or value < 0:
                raise ValueError(f"{name} must be a finite non-negative Decimal")
        self.slippage_bps = slippage_bps
        self.brokerage_per_lot = brokerage_per_lot

    def side_cost(self, side: str, lots: int, lot_size: int, premium: D) -> dict:
        from decimal import ROUND_HALF_UP
        if side not in ("BUY", "SELL") or isinstance(lots, bool) or not isinstance(lots, int) or lots <= 0:
            raise ValueError("side must be BUY/SELL and lots must be positive")
        if isinstance(lot_size, bool) or not isinstance(lot_size, int) or lot_size <= 0 or not isinstance(premium, D) or not premium.is_finite() or premium <= 0:
            raise ValueError("lot_size and premium must be positive")
        paise = D("0.01")
        money = lambda x: x.quantize(paise, rounding=ROUND_HALF_UP)
        turnover = money(D(lots * lot_size) * premium)
        brokerage = money(self.brokerage_per_lot * lots)
        exchange = money(turnover * D("0.0003553"))
        sebi = money(turnover * D("0.000001"))
        stt = money(turnover * D("0.0015")) if side == "SELL" else D("0")
        stamp = money(turnover * D("0.00003")) if side == "BUY" else D("0")
        gst = money((brokerage + exchange + sebi) * D("0.18"))
        slippage = money(turnover * self.slippage_bps / D("10000"))
        return {"side": side, "lots": lots, "lot_size": lot_size,
                "premium": str(premium), "turnover": str(turnover),
                "brokerage": str(brokerage), "exchange": str(exchange),
                "sebi": str(sebi), "stt": str(stt), "stamp_duty": str(stamp),
                "gst": str(gst), "slippage": str(slippage),
                "total": str(sum((brokerage, exchange, sebi, stt, stamp, gst, slippage), D("0"))),
                "brokerage_basis": "PER_LOT_PER_EXECUTED_SIDE"}
