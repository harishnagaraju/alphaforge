"""Executable AlphaForge policy checks. Research/paper only; never sends broker orders."""
from __future__ import annotations

from dataclasses import dataclass
from datetime import date
import math
from typing import Literal


@dataclass(frozen=True)
class EquityPolicy:
    net_target: float = 0.06
    decision_window_sessions: int = 5
    max_position_fraction: float = 0.20  # provisional; calibrate with portfolio evidence
    max_sector_fraction: float = 0.30    # provisional; calibrate with portfolio evidence
    max_deployed_fraction: float = 0.80  # provisional; preserves 20% cash reserve
    auto_stop_loss: bool = False
    red_flag_auto_sell: bool = False


@dataclass(frozen=True)
class DerivativesPolicy:
    net_target: float = 0.06
    max_new_trades_per_calendar_month: int = 2
    allowed_underlyings: tuple[str, ...] = ("BANKNIFTY", "SENSEX")
    preferred_expiry_days: tuple[int, int] = (20, 40)
    require_defined_risk_hedge: bool = True
    execution_enabled: bool = False


@dataclass(frozen=True)
class DerivativesCandidate:
    underlying: str
    entry_date: date
    allocated_capital: float
    estimated_net_profit: float
    max_loss: float
    margin_required: float
    hedge_verified: bool
    payoff_verified: bool
    legs: tuple[dict, ...] = ()


@dataclass(frozen=True)
class Decision:
    approved_for_paper: bool
    reason: str
    target_net_profit: float = 0.0


def equity_net_target_price(entry_price: float, round_trip_cost_bps: float,
                            net_target: float = 0.06) -> float:
    """Long cash-equity target; costs are estimated as bps of entry notional."""
    if not math.isfinite(entry_price) or entry_price <= 0:
        raise ValueError("entry_price must be finite and positive")
    if not math.isfinite(round_trip_cost_bps) or round_trip_cost_bps < 0:
        raise ValueError("round_trip_cost_bps must be finite and non-negative")
    if not 0 < net_target < 1:
        raise ValueError("net_target must be between 0 and 1")
    return entry_price * (1.0 + net_target + round_trip_cost_bps / 10000.0)


def equity_red_flag_action(severity: Literal["INFO", "WARNING", "CRITICAL"],
                           reason: str) -> dict:
    """A red flag creates an owner decision request; it never liquidates a position."""
    if severity not in ("INFO", "WARNING", "CRITICAL"):
        raise ValueError("invalid severity")
    return {
        "type": "EQUITY_RED_FLAG",
        "severity": severity,
        "reason": reason,
        "recommended_action": "REVIEW_HOLD_OR_SELL",
        "requires_owner_decision": True,
        "auto_sell": False,
    }


def equity_time_window_action(sessions_waited: int) -> dict:
    if sessions_waited < 0:
        raise ValueError("sessions_waited cannot be negative")
    return {
        "decision_due": sessions_waited >= 5,
        "sessions_waited": sessions_waited,
        "action": "RANK_AND_PRESENT_BEST_QUALIFYING_CANDIDATE_OR_REMAIN_CASH",
        "force_purchase": False,
    }


def validate_equity_allocation(total_capital: float, position_capital: float,
                               sector_exposure: float, deployed_capital: float,
                               policy: EquityPolicy = EquityPolicy()) -> Decision:
    values = (total_capital, position_capital, sector_exposure, deployed_capital)
    if any(not math.isfinite(v) or v < 0 for v in values) or total_capital <= 0:
        return Decision(False, "invalid or non-positive capital inputs")
    if position_capital / total_capital > policy.max_position_fraction:
        return Decision(False, "per-stock allocation limit exceeded")
    if sector_exposure / total_capital > policy.max_sector_fraction:
        return Decision(False, "sector concentration limit exceeded")
    if deployed_capital / total_capital > policy.max_deployed_fraction:
        return Decision(False, "maximum deployed capital limit exceeded")
    return Decision(True, "allocation passes provisional portfolio limits")


def validate_derivatives_candidate(candidate: DerivativesCandidate,
                                   trades_already_this_month: int,
                                   policy: DerivativesPolicy = DerivativesPolicy()) -> Decision:
    if candidate.underlying.upper() not in policy.allowed_underlyings:
        return Decision(False, "underlying is not enabled")
    if trades_already_this_month < 0 or trades_already_this_month >= policy.max_new_trades_per_calendar_month:
        return Decision(False, "monthly new-trade limit reached")
    numbers = (candidate.allocated_capital, candidate.estimated_net_profit,
               candidate.max_loss, candidate.margin_required)
    if any(not math.isfinite(v) for v in numbers):
        return Decision(False, "non-finite risk or payoff input")
    if candidate.allocated_capital <= 0 or candidate.max_loss <= 0 or candidate.margin_required < 0:
        return Decision(False, "capital, maximum loss or margin input is invalid")
    if candidate.margin_required > candidate.allocated_capital:
        return Decision(False, "margin exceeds allocated derivatives capital")
    if policy.require_defined_risk_hedge and not candidate.hedge_verified:
        return Decision(False, "protective hedge is not verified")
    if not candidate.payoff_verified:
        return Decision(False, "combined payoff and maximum loss are not verified")
    if candidate.max_loss > candidate.allocated_capital:
        return Decision(False, "maximum loss exceeds allocated derivatives capital")
    target = candidate.allocated_capital * policy.net_target
    if candidate.estimated_net_profit < target:
        return Decision(False, "estimated net profit does not meet 6% allocated-capital target")
    return Decision(True, "defined-risk candidate passes pre-trade paper checks", target)
