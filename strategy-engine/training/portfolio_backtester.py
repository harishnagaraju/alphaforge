"""Event-driven equity portfolio simulator for historical research only.

No broker integration, order routing, synthetic prices, or live execution.
Prices and candidate rankings must be supplied by a separately validated data layer.
"""
from __future__ import annotations

from dataclasses import dataclass, field
from datetime import date
import math
from typing import Iterable

from policy import EquityPolicy, equity_net_target_price, equity_red_flag_action, validate_equity_allocation


@dataclass
class EquityPosition:
    position_id: str
    symbol: str
    sector: str
    quantity: int
    entry_price: float
    entry_date: date
    round_trip_cost_bps: float
    entry_notional: float
    pending_red_flag: dict | None = None
    sessions_held: int = 0
    status: str = "OPEN"

    @property
    def target_price(self) -> float:
        return equity_net_target_price(self.entry_price, self.round_trip_cost_bps,
                                       self._net_target)

    _net_target: float = field(default=0.06, repr=False)

    def net_pnl_at(self, price: float) -> float:
        return self.quantity * (price - self.entry_price) - self.entry_notional * self.round_trip_cost_bps / 10000.0

    def net_return_at(self, price: float) -> float:
        return self.net_pnl_at(price) / self.entry_notional


@dataclass
class EquityPortfolioSimulator:
    initial_capital: float
    policy: EquityPolicy = field(default_factory=EquityPolicy)
    cash: float = field(init=False)
    positions: dict[str, EquityPosition] = field(default_factory=dict)
    closed_positions: list[EquityPosition] = field(default_factory=list)
    events: list[dict] = field(default_factory=list)
    realized_net_pnl: float = 0.0
    cash_idle_sessions: int = 0

    def __post_init__(self):
        if not math.isfinite(self.initial_capital) or self.initial_capital <= 0:
            raise ValueError("initial_capital must be finite and positive")
        self.cash = float(self.initial_capital)

    @property
    def deployed_capital(self) -> float:
        return sum(p.entry_notional for p in self.positions.values() if p.status == "OPEN")

    def _sector_exposure(self, sector: str) -> float:
        return sum(p.entry_notional for p in self.positions.values()
                   if p.status == "OPEN" and p.sector == sector)

    def open_position(self, position_id: str, symbol: str, sector: str,
                      quantity: int, entry_price: float, entry_date: date,
                      round_trip_cost_bps: float) -> EquityPosition:
        if not position_id or position_id in self.positions:
            raise ValueError("position_id must be non-empty and unique")
        if not symbol or not sector:
            raise ValueError("symbol and sector are required")
        if isinstance(quantity, bool) or not isinstance(quantity, int) or quantity <= 0:
            raise ValueError("quantity must be a positive integer")
        if not math.isfinite(entry_price) or entry_price <= 0:
            raise ValueError("entry_price must be finite and positive")
        if not math.isfinite(round_trip_cost_bps) or round_trip_cost_bps < 0:
            raise ValueError("round_trip_cost_bps must be finite and non-negative")
        notional = quantity * entry_price
        estimated_entry_cost = notional * (round_trip_cost_bps / 2.0) / 10000.0
        if notional + estimated_entry_cost > self.cash:
            raise ValueError("insufficient available cash including estimated entry costs")
        decision = validate_equity_allocation(
            self.initial_capital, notional,
            self._sector_exposure(sector) + notional,
            self.deployed_capital + notional, self.policy
        )
        if not decision.approved_for_paper:
            raise ValueError(decision.reason)
        position = EquityPosition(position_id, symbol.upper(), sector, quantity,
                                  float(entry_price), entry_date,
                                  float(round_trip_cost_bps), notional,
                                  _net_target=self.policy.net_target)
        self.cash -= notional + estimated_entry_cost
        self.positions[position_id] = position
        self.cash_idle_sessions = 0
        self.events.append({"type": "POSITION_OPENED", "position_id": position_id,
                            "symbol": position.symbol, "quantity": quantity,
                            "entry_notional": notional,
                            "estimated_entry_cost": estimated_entry_cost})
        return position

    def _close_position(self, position: EquityPosition, price: float,
                        reason: str, owner_approved: bool = False) -> dict:
        if not math.isfinite(price) or price <= 0:
            raise ValueError("exit price must be finite and positive")
        exit_notional = position.quantity * price
        estimated_exit_cost = position.entry_notional * (position.round_trip_cost_bps / 2.0) / 10000.0
        net_pnl = position.net_pnl_at(price)
        self.cash += exit_notional - estimated_exit_cost
        self.realized_net_pnl += net_pnl
        position.status = "CLOSED"
        self.positions.pop(position.position_id, None)
        self.closed_positions.append(position)
        event = {"type": "POSITION_CLOSED", "position_id": position.position_id,
                 "symbol": position.symbol, "quantity_sold": position.quantity,
                 "exit_price": price, "net_pnl": net_pnl,
                 "net_return": net_pnl / position.entry_notional,
                 "reason": reason, "owner_approved": owner_approved}
        self.events.append(event)
        return event

    def resolve_red_flag(self, position_id: str, approve_sell: bool,
                         current_price: float) -> dict:
        position = self.positions.get(position_id)
        if position is None or position.pending_red_flag is None:
            raise ValueError("no pending owner decision for this position")
        if approve_sell:
            return self._close_position(position, current_price,
                                        "OWNER_APPROVED_EXCEPTIONAL_EXIT", True)
        position.pending_red_flag = None
        event = {"type": "RED_FLAG_REJECTED_BY_OWNER",
                 "position_id": position_id, "auto_sell": False,
                 "position_remains_open": True}
        self.events.append(event)
        return event

    def on_trading_session(self, session_date: date, prices: dict[str, float],
                           red_flags: dict[str, dict] | None = None,
                           ranked_qualifying_candidates: Iterable[dict] | None = None) -> list[dict]:
        """Process one completed session; prices must be validated, point-in-time observations."""
        before = len(self.events)
        red_flags = red_flags or {}
        closed_this_session = False
        for position in list(self.positions.values()):
            position.sessions_held += 1
            price = prices.get(position.symbol)
            if price is None:
                continue
            if not math.isfinite(price) or price <= 0:
                raise ValueError(f"invalid price for {position.symbol}")
            if position.net_return_at(price) >= self.policy.net_target:
                self._close_position(position, price, "6_PERCENT_NET_TARGET")
                closed_this_session = True
                continue
            if position.symbol in red_flags and position.pending_red_flag is None:
                flag = red_flags[position.symbol]
                severity = flag.get("severity", "WARNING")
                reason = str(flag.get("reason", "Unspecified red flag"))
                action = equity_red_flag_action(severity, reason)
                position.pending_red_flag = action
                self.events.append({**action, "position_id": position.position_id,
                                    "symbol": position.symbol})
        # Start the five-session cash clock on the next session after a liquidation.
        if not self.positions and self.cash > 0 and not closed_this_session:
            self.cash_idle_sessions += 1
            if self.cash_idle_sessions >= self.policy.decision_window_sessions:
                candidates = list(ranked_qualifying_candidates or [])
                self.events.append({
                    "type": "CASH_DEPLOYMENT_DECISION",
                    "session_date": session_date.isoformat(),
                    "sessions_waited": self.cash_idle_sessions,
                    "top_qualifying_candidate": candidates[0] if candidates else None,
                    "action": "PRESENT_TOP_RANKED_CANDIDATE" if candidates else "REMAIN_IN_CASH",
                    "force_purchase": False,
                })
                self.cash_idle_sessions = 0
        return self.events[before:]
