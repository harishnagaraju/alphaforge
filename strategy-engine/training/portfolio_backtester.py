"""Event-driven equity portfolio simulator for historical research only.

No broker integration, order routing, synthetic prices, or live execution.
Prices and candidate rankings must be supplied by a separately validated data layer.
"""
from __future__ import annotations

from dataclasses import dataclass, field
from datetime import date
import math
from typing import Iterable
from decimal import Decimal as D

from transaction_costs import IndianEquityCostModel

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
    dividends_received: float = 0.0
    dividends_paid: float = 0.0
    last_price: float | None = None
    last_mark_date: date | None = None
    entry_cost: float = 0.0
    cost_model: IndianEquityCostModel | None = field(default=None, repr=False)
    dp_costs_paid: float = 0.0

    @property
    def target_price(self) -> float:
        if self.cost_model is not None:
            return float(self.cost_model.target_exit_price(
                self.quantity, D(str(self.entry_price)), D(str(self._net_target))))
        return equity_net_target_price(self.entry_price, self.round_trip_cost_bps,
                                       self._net_target)

    _net_target: float = field(default=0.06, repr=False)

    def net_pnl_at(self, price: float) -> float:
        gross = self.quantity * (price - self.entry_price)
        if self.cost_model is not None:
            exit_cost = float(self.cost_model.side_cost("SELL", self.quantity, D(str(price))).total)
            # DP debit is charged once per symbol/ISIN per sell date by the simulator.
            exit_cost -= float(self.cost_model.schedule.dp_charge_per_sell_order)
            return gross - self.entry_cost - exit_cost + self.dividends_received
        return (gross - self.entry_notional * self.round_trip_cost_bps / 10000.0
                + self.dividends_received)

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
    equity_curve: list[dict] = field(default_factory=list)
    peak_equity: float = field(init=False)
    max_drawdown_fraction: float = 0.0
    session_count: int = 0
    cost_model: IndianEquityCostModel | None = None
    _dp_debits_by_symbol_date: set[tuple[str, date]] = field(default_factory=set, repr=False)

    def __post_init__(self):
        if not math.isfinite(self.initial_capital) or self.initial_capital <= 0:
            raise ValueError("initial_capital must be finite and positive")
        self.cash = float(self.initial_capital)
        self.peak_equity = float(self.initial_capital)

    @property
    def deployed_capital(self) -> float:
        return sum(p.entry_notional for p in self.positions.values() if p.status == "OPEN")

    def _sector_exposure(self, sector: str) -> float:
        return sum(p.entry_notional for p in self.positions.values()
                   if p.status == "OPEN" and p.sector == sector)

    def open_position(self, position_id: str, symbol: str, sector: str,
                      quantity: int, entry_price: float, entry_date: date,
                      round_trip_cost_bps: float = 0.0) -> EquityPosition:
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
        if self.cost_model is not None:
            entry_cost = float(self.cost_model.side_cost("BUY", quantity, D(str(entry_price))).total)
        else:
            entry_cost = notional * (round_trip_cost_bps / 2.0) / 10000.0
        estimated_entry_cost = entry_cost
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
                                  _net_target=self.policy.net_target,
                                  last_price=float(entry_price), last_mark_date=entry_date,
                                  entry_cost=entry_cost, cost_model=self.cost_model)
        self.cash -= notional + estimated_entry_cost
        self.positions[position_id] = position
        self.cash_idle_sessions = 0
        self.events.append({"type": "POSITION_OPENED", "position_id": position_id,
                            "symbol": position.symbol, "quantity": quantity,
                            "entry_notional": notional,
                            "estimated_entry_cost": estimated_entry_cost,
                            "cost_model": "ICICI_PRIME999_NSE_DELIVERY" if self.cost_model else "LEGACY_ROUND_TRIP_BPS",
                            "entry_cost_breakdown": (self.cost_model.side_cost("BUY", quantity, D(str(entry_price))).as_dict()
                                                     if self.cost_model else None)})
        return position

    def _close_position(self, position: EquityPosition, price: float,
                        reason: str, owner_approved: bool = False) -> dict:
        if not math.isfinite(price) or price <= 0:
            raise ValueError("exit price must be finite and positive")
        exit_notional = position.quantity * price
        dp_key = (position.symbol, self._current_exit_date)
        if position.cost_model is not None:
            sell_cost = position.cost_model.side_cost("SELL", position.quantity, D(str(price)))
            dp_due = (position.cost_model.schedule.dp_charge_per_sell_order
                      if dp_key not in self._dp_debits_by_symbol_date else D("0"))
            exit_cost = float(sell_cost.total - sell_cost.dp + dp_due)
            if dp_due:
                self._dp_debits_by_symbol_date.add(dp_key)
            position.dp_costs_paid += float(dp_due)
        else:
            exit_cost = position.entry_notional * (position.round_trip_cost_bps / 2.0) / 10000.0
        net_pnl = position.net_pnl_at(price)
        self.cash += exit_notional - exit_cost
        self.realized_net_pnl += net_pnl
        position.status = "CLOSED"
        self.positions.pop(position.position_id, None)
        self.closed_positions.append(position)
        event = {"type": "POSITION_CLOSED", "position_id": position.position_id,
                 "symbol": position.symbol, "quantity_sold": position.quantity,
                 "exit_price": price, "net_pnl": net_pnl,
                 "entry_cost": position.entry_cost, "exit_cost": exit_cost,
                 "total_transaction_cost": position.entry_cost + exit_cost,
                 "cost_model": "ICICI_PRIME999_NSE_DELIVERY" if position.cost_model else "LEGACY_ROUND_TRIP_BPS",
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
            self._current_exit_date = position.last_mark_date or position.entry_date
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
        self._current_exit_date = session_date
        red_flags = red_flags or {}
        closed_this_session = False
        for position in list(self.positions.values()):
            position.sessions_held += 1
            price = prices.get(position.symbol)
            if price is None:
                continue
            if not math.isfinite(price) or price <= 0:
                raise ValueError(f"invalid price for {position.symbol}")
            position.last_price = float(price)
            position.last_mark_date = session_date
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
        self.session_count += 1
        self._record_portfolio_snapshot(session_date, prices)
        return self.events[before:]


    def _record_portfolio_snapshot(self, session_date: date,
                                   session_prices: dict[str, float]) -> dict:
        """Record marked equity; carried-forward marks are explicitly flagged stale."""
        market_value = 0.0
        unrealized = 0.0
        stale_symbols = set()
        for position in self.positions.values():
            if position.last_price is None:
                stale_symbols.add(position.symbol)
                continue
            market_value += position.quantity * position.last_price
            unrealized += position.net_pnl_at(position.last_price)
            if position.symbol not in session_prices:
                stale_symbols.add(position.symbol)
        dividends_receivable = sum(max(0.0, p.dividends_received - p.dividends_paid)
                                   for p in [*self.positions.values(), *self.closed_positions])
        equity = self.cash + market_value + dividends_receivable
        self.peak_equity = max(self.peak_equity, equity)
        drawdown = (equity / self.peak_equity - 1.0) if self.peak_equity else 0.0
        self.max_drawdown_fraction = min(self.max_drawdown_fraction, drawdown)
        snapshot = {
            "date": session_date.isoformat(), "session": self.session_count,
            "cash": self.cash, "market_value": market_value,
            "dividends_receivable": dividends_receivable,
            "portfolio_equity": equity, "realized_net_pnl": self.realized_net_pnl,
            "unrealized_net_pnl": unrealized, "open_positions": len(self.positions),
            "stale_mark_symbols": sorted(stale_symbols), "peak_equity": self.peak_equity,
            "drawdown_fraction": drawdown,
            "max_drawdown_fraction": self.max_drawdown_fraction,
        }
        self.equity_curve.append(snapshot)
        self.events.append({"type": "PORTFOLIO_SNAPSHOT", **snapshot})
        return snapshot

    def apply_stock_split(self, position_id: str, split_ratio: float,
                          effective_date: date) -> dict:
        """Apply a verified new-shares/old-shares split ratio before the session mark."""
        position = self.positions.get(position_id)
        if position is None:
            raise ValueError("position is not open")
        if not math.isfinite(split_ratio) or split_ratio <= 0:
            raise ValueError("split_ratio must be finite and positive")
        adjusted_quantity = position.quantity * split_ratio
        if not math.isclose(adjusted_quantity, round(adjusted_quantity), abs_tol=1e-9):
            raise ValueError("split creates fractional shares; manual handling required")
        position.quantity = int(round(adjusted_quantity))
        position.entry_price /= split_ratio
        if position.last_price is not None:
            position.last_price /= split_ratio
        event = {"type": "CORPORATE_ACTION_SPLIT", "position_id": position_id,
                 "symbol": position.symbol, "split_ratio": split_ratio,
                 "adjusted_quantity": position.quantity,
                 "adjusted_entry_price": position.entry_price,
                 "effective_date": effective_date.isoformat()}
        self.events.append(event)
        return event

    def apply_cash_dividend(self, position_id: str, gross_per_share: float,
                            ex_date: date) -> dict:
        """Credit declared gross dividend; investor-specific tax is excluded."""
        position = self.positions.get(position_id)
        if position is None:
            raise ValueError("position is not open")
        if not math.isfinite(gross_per_share) or gross_per_share < 0:
            raise ValueError("gross_per_share must be finite and non-negative")
        amount = position.quantity * gross_per_share
        position.dividends_received += amount
        event = {"type": "CORPORATE_ACTION_DIVIDEND_ACCRUED", "position_id": position_id,
                 "symbol": position.symbol, "gross_per_share": gross_per_share,
                 "gross_amount": amount, "ex_date": ex_date.isoformat(),
                 "cash_credited": False, "investor_tax_excluded": True}
        self.events.append(event)
        return event

    def settle_cash_dividend(self, position_id: str, payment_date: date) -> dict:
        """Move an accrued dividend receivable into cash on its verified payment date."""
        position = next((p for p in [*self.positions.values(), *self.closed_positions]
                         if p.position_id == position_id), None)
        if position is None:
            raise ValueError("position history not found")
        amount = position.dividends_received - position.dividends_paid
        if amount <= 0:
            raise ValueError("no unsettled dividend receivable for this position")
        position.dividends_paid += amount
        self.cash += amount
        event = {"type": "CORPORATE_ACTION_DIVIDEND_PAID", "position_id": position_id,
                 "symbol": position.symbol, "amount": amount,
                 "payment_date": payment_date.isoformat()}
        self.events.append(event)
        return event

    def portfolio_summary(self) -> dict:
        latest = self.equity_curve[-1] if self.equity_curve else {
            "market_value": 0.0, "unrealized_net_pnl": 0.0
        }
        dividends_receivable = sum(max(0.0, p.dividends_received - p.dividends_paid)
                                   for p in [*self.positions.values(), *self.closed_positions])
        market_value = latest["market_value"]
        return {
            "initial_capital": self.initial_capital, "cash": self.cash,
            "open_positions": len(self.positions), "closed_positions": len(self.closed_positions),
            "realized_net_pnl": self.realized_net_pnl,
            "portfolio_equity": self.cash + market_value + dividends_receivable,
            "market_value": market_value,
            "dividends_receivable": dividends_receivable,
            "unrealized_net_pnl": latest["unrealized_net_pnl"],
            "max_portfolio_drawdown_fraction": self.max_drawdown_fraction,
            "sessions_processed": self.session_count, "research_only": True,
        }
