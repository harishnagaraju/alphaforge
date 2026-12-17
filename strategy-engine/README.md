# AlphaForge Strategy Engine

This directory is the product's strategy-engineering workspace and architecture record. The executable Go strategy package lives at `backend/strategy-engine`; the browser terminal lives at `frontend/src/StrategyTerminal.tsx`.

## Product scope
Only three trading segments are in scope: cash equities, equity futures and equity options. ICICI Direct Breeze is an adapter for market data and eventual order execution, not a competing broker UI.

## Architecture
1. Market-data adapters: Breeze first; preserve timestamps, exchange/segment identifiers, quote quality and source provenance.
2. Feature pipeline: trend, momentum, relative volume, volatility, open interest, futures basis/rollover, option-chain liquidity, IV and Greeks.
3. Strategy engines: separate equity, futures and options models behind a common decision contract.
4. Risk governor: capital budget, per-trade risk, segment exposure, liquidity/spread gates, daily loss/drawdown limits, stale-data rejection and kill switch.
5. Portfolio allocator: resolve conflicts and allocate risk across strategies.
6. Execution adapter: broker-specific order validation, rate limits, order-state reconciliation, partial fills, retries and square-off rules.
7. Research/learning loop: reproducible backtests, walk-forward validation, paper/live shadow comparisons, drift monitoring and versioned model registry.

## Current implementation status
- Initial deterministic scoring contract for Equity/Futures/Options is implemented in `backend/strategy-engine`.
- Authenticated `POST /api/v1/strategy/evaluate` evaluates a caller-supplied, timestamped feature snapshot.
- Output actions are `NO_TRADE`, `WATCH` or `PAPER_CANDIDATE`; execution is hard-disabled.
- The UI is repositioned around the three specialised engines and shared risk governor.
- No live feed ingestion, backtester, trained ML model, autonomous scheduler or live order placement is claimed by this foundation.

## Safety and validation gates
No strategy is promoted based on a single backtest. Require realistic brokerage/taxes/slippage, survivorship-bias controls, out-of-sample and walk-forward tests, regime analysis, paper forward-testing, risk-limit tests and operational kill-switch tests. Live execution remains disabled until broker/API permissions and applicable Indian regulatory/exchange requirements are confirmed.

## Next build sequence
1. Breeze instrument/quote/option-chain adapters with normalized timestamps and data-quality checks.
2. Historical data model and reproducible backtesting engine for all three segments.
3. Independent strategy families and parameter/version registry.
4. Portfolio-level risk governor and event-driven paper execution.
5. Performance analytics and monitored promotion gates.
6. Broker execution only after explicit operational and regulatory readiness.
