"""Configurable Indian cash-equity transaction cost model (research only).

All rates are Decimal fractions of turnover (e.g. Decimal("0.0003") = 3 bps).
No broker or statutory rate is assumed. Populate from the applicable broker schedule.
"""
from __future__ import annotations

from dataclasses import dataclass
from decimal import Decimal, ROUND_HALF_UP, InvalidOperation
from typing import Mapping

D = Decimal
PAISE = D("0.01")


def _money(value: Decimal) -> Decimal:
    return value.quantize(PAISE, rounding=ROUND_HALF_UP)


@dataclass(frozen=True)
class EquityCostSchedule:
    brokerage_rate: Decimal
    brokerage_cap_per_order: Decimal | None
    exchange_rate: Decimal
    sebi_rate: Decimal
    stt_buy_rate: Decimal
    stt_sell_rate: Decimal
    stamp_buy_rate: Decimal
    gst_rate: Decimal
    dp_charge_per_sell_order: Decimal
    slippage_bps: Decimal
    brokerage_min_per_order: Decimal = D("0")
    gst_on_brokerage: bool = True
    gst_on_exchange: bool = True
    gst_on_sebi: bool = True
    rounding: str = "COMPONENT_HALF_UP"

    def __post_init__(self):
        rate_fields = ("brokerage_rate", "exchange_rate", "sebi_rate",
                       "stt_buy_rate", "stt_sell_rate", "stamp_buy_rate",
                       "gst_rate")
        amount_fields = ("dp_charge_per_sell_order", "brokerage_min_per_order")
        for name in rate_fields + amount_fields + ("slippage_bps",):
            value = getattr(self, name)
            if not isinstance(value, Decimal) or not value.is_finite() or value < 0:
                raise ValueError(f"{name} must be a finite non-negative Decimal")
        if any(getattr(self, name) > 1 for name in rate_fields):
            raise ValueError("percentage rates must be fractions between 0 and 1")
        if self.slippage_bps > 10000:
            raise ValueError("slippage_bps cannot exceed 10000")
        if self.brokerage_cap_per_order is not None:
            if not isinstance(self.brokerage_cap_per_order, Decimal) or not self.brokerage_cap_per_order.is_finite() or self.brokerage_cap_per_order <= 0:
                raise ValueError("brokerage_cap_per_order must be None or a positive Decimal")
            if self.brokerage_min_per_order > self.brokerage_cap_per_order:
                raise ValueError("brokerage minimum cannot exceed cap")
        if self.rounding != "COMPONENT_HALF_UP":
            raise ValueError("unsupported rounding policy")


@dataclass(frozen=True)
class SideCost:
    side: str
    turnover: Decimal
    brokerage: Decimal
    exchange: Decimal
    sebi: Decimal
    stt: Decimal
    stamp_duty: Decimal
    gst: Decimal
    dp: Decimal
    slippage: Decimal

    @property
    def total(self) -> Decimal:
        return sum((self.brokerage, self.exchange, self.sebi, self.stt,
                    self.stamp_duty, self.gst, self.dp, self.slippage), D("0"))

    def as_dict(self) -> dict:
        return {name: str(getattr(self, name)) for name in
                ("side", "turnover", "brokerage", "exchange", "sebi", "stt",
                 "stamp_duty", "gst", "dp", "slippage")} | {"total": str(self.total)}


@dataclass(frozen=True)
class RoundTripCost:
    buy: SideCost
    sell: SideCost

    @property
    def total(self) -> Decimal:
        return self.buy.total + self.sell.total

    def as_dict(self) -> dict:
        return {"buy": self.buy.as_dict(), "sell": self.sell.as_dict(),
                "round_trip_total": str(self.total)}


class IndianEquityCostModel:
    """Per-order cash-equity cost estimator; not a broker contract-note substitute."""

    def __init__(self, schedule: EquityCostSchedule):
        self.schedule = schedule

    @staticmethod
    def _validate_order(quantity: int, price: Decimal):
        if isinstance(quantity, bool) or not isinstance(quantity, int) or quantity <= 0:
            raise ValueError("quantity must be a positive integer")
        if not isinstance(price, Decimal) or not price.is_finite() or price <= 0:
            raise ValueError("price must be a finite positive Decimal")

    def side_cost(self, side: str, quantity: int, price: Decimal) -> SideCost:
        side = side.upper()
        if side not in ("BUY", "SELL"):
            raise ValueError("side must be BUY or SELL")
        self._validate_order(quantity, price)
        s = self.schedule
        turnover = _money(D(quantity) * price)
        brokerage_raw = turnover * s.brokerage_rate
        brokerage = max(brokerage_raw, s.brokerage_min_per_order)
        if s.brokerage_cap_per_order is not None:
            brokerage = min(brokerage, s.brokerage_cap_per_order)
        brokerage = _money(brokerage)
        exchange = _money(turnover * s.exchange_rate)
        sebi = _money(turnover * s.sebi_rate)
        stt_rate = s.stt_buy_rate if side == "BUY" else s.stt_sell_rate
        stt = _money(turnover * stt_rate)
        stamp = _money(turnover * s.stamp_buy_rate) if side == "BUY" else D("0.00")
        gst_base = D("0")
        if s.gst_on_brokerage:
            gst_base += brokerage
        if s.gst_on_exchange:
            gst_base += exchange
        if s.gst_on_sebi:
            gst_base += sebi
        gst = _money(gst_base * s.gst_rate)
        dp = _money(s.dp_charge_per_sell_order) if side == "SELL" else D("0.00")
        slippage = _money(turnover * s.slippage_bps / D("10000"))
        return SideCost(side, turnover, brokerage, exchange, sebi, stt,
                        stamp, gst, dp, slippage)

    def round_trip(self, quantity: int, entry_price: Decimal,
                   exit_price: Decimal) -> RoundTripCost:
        return RoundTripCost(self.side_cost("BUY", quantity, entry_price),
                             self.side_cost("SELL", quantity, exit_price))

    def net_pnl(self, quantity: int, entry_price: Decimal,
                exit_price: Decimal) -> Decimal:
        self._validate_order(quantity, entry_price)
        self._validate_order(quantity, exit_price)
        gross = D(quantity) * (exit_price - entry_price)
        return _money(gross - self.round_trip(quantity, entry_price, exit_price).total)

    def target_exit_price(self, quantity: int, entry_price: Decimal,
                          net_target: Decimal = D("0.06")) -> Decimal:
        """Solve exit price for net P&L == target * entry notional.

        Bisection handles exit-turnover-dependent sell charges and rounding.
        Returned price is paise precision; the next paise is checked to ensure
        the target is actually met despite component rounding.
        """
        self._validate_order(quantity, entry_price)
        if not isinstance(net_target, Decimal) or not net_target.is_finite() or net_target < 0:
            raise ValueError("net_target must be a finite non-negative Decimal")
        target = _money(D(quantity) * entry_price * net_target)

        def gap(price: Decimal) -> Decimal:
            return self.net_pnl(quantity, entry_price, price) - target

        lo = entry_price
        hi = max(entry_price * D("1.25"), entry_price + D("1"))
        for _ in range(100):
            if gap(hi) >= 0:
                break
            hi *= 2
        else:
            raise ArithmeticError("could not bracket target exit price")
        for _ in range(100):
            mid = ((lo + hi) / 2).quantize(PAISE, rounding=ROUND_HALF_UP)
            if mid <= lo:
                mid = lo + PAISE
            if mid >= hi:
                break
            if gap(mid) >= 0:
                hi = mid
            else:
                lo = mid
        candidate = hi.quantize(PAISE, rounding=ROUND_HALF_UP)
        while gap(candidate) < 0:
            candidate += PAISE
        while candidate > entry_price and gap(candidate - PAISE) >= 0:
            candidate -= PAISE
        return candidate

    def report(self, quantity: int, entry_price: Decimal,
               exit_price: Decimal) -> dict:
        costs = self.round_trip(quantity, entry_price, exit_price)
        gross = D(quantity) * (exit_price - entry_price)
        net = self.net_pnl(quantity, entry_price, exit_price)
        return {"quantity": quantity, "entry_price": str(entry_price),
                "exit_price": str(exit_price), "gross_pnl": str(_money(gross)),
                "costs": costs.as_dict(), "net_pnl": str(net),
                "net_return_on_entry_notional": str(net / (D(quantity) * entry_price))}
