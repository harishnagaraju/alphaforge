"""Verified-fill multi-leg derivatives payoff and risk calculator.

Uses supplied actual contract fills; it does not infer option premiums, IV, Greeks,
or fills from index prices and never routes orders.
"""
from __future__ import annotations
from dataclasses import dataclass
import math
from typing import Literal


@dataclass(frozen=True)
class DerivativeLeg:
    instrument_type: Literal["CALL", "PUT", "FUTURE"]
    side: Literal["BUY", "SELL"]
    expiry: str
    lots: int
    lot_size: int
    entry_price: float
    strike: float | None = None

    @property
    def units(self) -> int:
        return self.lots * self.lot_size

    @property
    def sign(self) -> int:
        return 1 if self.side == "BUY" else -1

    def validate(self) -> None:
        if self.instrument_type not in ("CALL", "PUT", "FUTURE"):
            raise ValueError("unsupported instrument_type")
        if self.side not in ("BUY", "SELL"):
            raise ValueError("side must be BUY or SELL")
        if not self.expiry:
            raise ValueError("expiry is required")
        if isinstance(self.lots, bool) or not isinstance(self.lots, int) or self.lots <= 0:
            raise ValueError("lots must be a positive integer")
        if isinstance(self.lot_size, bool) or not isinstance(self.lot_size, int) or self.lot_size <= 0:
            raise ValueError("lot_size must be a positive integer")
        if not math.isfinite(self.entry_price) or self.entry_price < 0:
            raise ValueError("entry_price must be finite and non-negative")
        if self.instrument_type == "FUTURE":
            if self.strike is not None:
                raise ValueError("future leg must not have a strike")
        elif self.strike is None or not math.isfinite(self.strike) or self.strike <= 0:
            raise ValueError("option strike must be finite and positive")


@dataclass(frozen=True)
class StructureRisk:
    approved: bool
    reason: str
    max_loss: float = math.inf
    max_profit: float = math.inf
    net_target_currency: float = 0.0


def leg_expiry_pnl(leg: DerivativeLeg, underlying_at_expiry: float) -> float:
    leg.validate()
    if not math.isfinite(underlying_at_expiry) or underlying_at_expiry < 0:
        raise ValueError("underlying_at_expiry must be finite and non-negative")
    if leg.instrument_type == "CALL":
        intrinsic = max(underlying_at_expiry - float(leg.strike), 0.0)
        return leg.sign * leg.units * (intrinsic - leg.entry_price)
    if leg.instrument_type == "PUT":
        intrinsic = max(float(leg.strike) - underlying_at_expiry, 0.0)
        return leg.sign * leg.units * (intrinsic - leg.entry_price)
    return leg.sign * leg.units * (underlying_at_expiry - leg.entry_price)


def combined_expiry_pnl(legs: tuple[DerivativeLeg, ...] | list[DerivativeLeg],
                        underlying_at_expiry: float,
                        round_trip_costs: float = 0.0) -> float:
    if not legs:
        raise ValueError("at least one leg is required")
    if not math.isfinite(round_trip_costs) or round_trip_costs < 0:
        raise ValueError("round_trip_costs must be finite and non-negative")
    return sum(leg_expiry_pnl(leg, underlying_at_expiry) for leg in legs) - round_trip_costs


def protective_hedge_verified(legs: tuple[DerivativeLeg, ...] | list[DerivativeLeg]) -> bool:
    """Allocate long-option hedge units once; never reuse one hedge for multiple shorts."""
    if len(legs) < 2 or not any(x.side == "BUY" and x.instrument_type in ("CALL", "PUT") for x in legs):
        return False
    try:
        for leg in legs:
            leg.validate()
    except (TypeError, ValueError):
        return False

    pools = [{"leg": x, "remaining": x.units} for x in legs
             if x.side == "BUY" and x.instrument_type in ("CALL", "PUT")]
    demands = []
    for leg in legs:
        if leg.instrument_type == "CALL" and leg.side == "SELL":
            required_type, predicate = "CALL", lambda h, x=leg: float(h.strike) > float(x.strike)
        elif leg.instrument_type == "PUT" and leg.side == "SELL":
            required_type, predicate = "PUT", lambda h, x=leg: float(h.strike) < float(x.strike)
        elif leg.instrument_type == "FUTURE" and leg.side == "BUY":
            required_type, predicate = "PUT", lambda h: True
        elif leg.instrument_type == "FUTURE" and leg.side == "SELL":
            required_type, predicate = "CALL", lambda h: True
        else:
            continue
        eligible = [p for p in pools if p["leg"].instrument_type == required_type
                    and p["leg"].expiry == leg.expiry and predicate(p["leg"])]
        if not eligible:
            return False
        demands.append((len(eligible), leg, required_type, predicate))

    # Satisfy the most constrained exposures first, with shared hedge units consumed.
    demands.sort(key=lambda item: item[0])
    for _, exposure, required_type, predicate in demands:
        candidates = [p for p in pools if p["remaining"] > 0
                      and p["leg"].instrument_type == required_type
                      and p["leg"].expiry == exposure.expiry
                      and predicate(p["leg"])]
        candidates.sort(key=lambda p: abs(
            float(p["leg"].strike or 0) - float(exposure.strike or exposure.entry_price)
        ))
        uncovered = exposure.units
        for pool in candidates:
            used = min(uncovered, pool["remaining"])
            pool["remaining"] -= used
            uncovered -= used
            if uncovered == 0:
                break
        if uncovered:
            return False
    return True

def calculate_structure_risk(legs: tuple[DerivativeLeg, ...] | list[DerivativeLeg],
                             allocated_capital: float, margin_required: float,
                             round_trip_costs: float,
                             expected_net_profit: float,
                             net_target_fraction: float = 0.06) -> StructureRisk:
    if not legs:
        return StructureRisk(False, "no derivative legs supplied")
    try:
        for leg in legs:
            leg.validate()
    except (TypeError, ValueError) as exc:
        return StructureRisk(False, str(exc))
    if len({leg.expiry for leg in legs}) != 1:
        return StructureRisk(False, "all legs must share one verified expiry")
    if len({leg.lot_size for leg in legs}) != 1:
        return StructureRisk(False, "all legs must use the same verified contract lot size")
    values = (allocated_capital, margin_required, round_trip_costs,
              expected_net_profit, net_target_fraction)
    if any(not math.isfinite(x) for x in values):
        return StructureRisk(False, "non-finite capital, cost or payoff input")
    if allocated_capital <= 0 or margin_required < 0 or round_trip_costs < 0:
        return StructureRisk(False, "invalid capital, margin or cost input")
    if not 0 < net_target_fraction < 1:
        return StructureRisk(False, "net target fraction must be between zero and one")
    if margin_required > allocated_capital:
        return StructureRisk(False, "margin exceeds allocated derivatives capital")
    if not protective_hedge_verified(legs):
        return StructureRisk(False, "protective hedge is missing or insufficient")

    # Expiry payoff is piecewise linear; extrema occur at zero or an option strike.
    knots = sorted({0.0} | {float(x.strike) for x in legs if x.strike is not None})
    values_at_knots = [combined_expiry_pnl(legs, x, round_trip_costs) for x in knots]
    upper_tail_slope = sum(
        x.sign * x.units for x in legs
        if x.instrument_type == "FUTURE" or x.instrument_type == "CALL"
    )
    if upper_tail_slope < 0:
        max_loss = math.inf
    else:
        max_loss = max(0.0, -min(values_at_knots))
    if upper_tail_slope > 0:
        max_profit = math.inf
    else:
        max_profit = max(0.0, max(values_at_knots))
    if not math.isfinite(max_loss):
        return StructureRisk(False, "combined structure has unbounded downside")
    if max_loss > allocated_capital:
        return StructureRisk(False, "maximum loss exceeds allocated derivatives capital",
                             max_loss, max_profit)
    target = allocated_capital * net_target_fraction
    if expected_net_profit < target:
        return StructureRisk(False, "expected net profit is below 6% allocated-capital target",
                             max_loss, max_profit, target)
    return StructureRisk(True, "defined-risk hedged structure passes paper pre-trade checks",
                         max_loss, max_profit, target)


def target_exit_decision(mark_to_market_net_pnl: float,
                         allocated_capital: float,
                         net_target_fraction: float = 0.06) -> dict:
    if not math.isfinite(mark_to_market_net_pnl):
        raise ValueError("mark_to_market_net_pnl must be finite")
    if not math.isfinite(allocated_capital) or allocated_capital <= 0:
        raise ValueError("allocated_capital must be finite and positive")
    if not 0 < net_target_fraction < 1:
        raise ValueError("net_target_fraction must be between zero and one")
    target = allocated_capital * net_target_fraction
    hit = mark_to_market_net_pnl >= target
    return {"action": "CLOSE_ALL_LEGS" if hit else "HOLD",
            "close_all_legs": hit, "net_profit_target": target,
            "mark_to_market_net_pnl": mark_to_market_net_pnl}
