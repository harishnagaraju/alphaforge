# AlphaForge Strategy Engine

This directory is the product's strategy-engineering workspace. The executable Go decision contract lives at `backend/strategy-engine`; predictive model research lives at `strategy-engine/training`; the browser terminal lives at `frontend/src/StrategyTerminal.tsx`.

## Product scope
Only three trading segments are in scope: cash equities, equity futures and equity options. ICICI Direct Breeze is a market-data and eventual execution adapter, not a competing broker UI.

## Intelligence architecture
1. Market-data adapters: Breeze first; preserve timestamps, exchange/segment identifiers, quote quality and source provenance.
2. Point-in-time feature pipeline: price/returns, trend, momentum, relative volume, volatility, OI, futures basis/rollover, option-chain liquidity, IV and Greeks.
3. Separate predictive models for EQUITY, FUTURES and OPTIONS, with explicit feature and label definitions.
4. Chronological research: purged walk-forward training, untouched final holdout, net-of-cost evaluation, regime analysis and reproducible dataset/model versions.
5. Risk governor: capital budget, per-trade risk, segment exposure, liquidity/spread gates, daily loss/drawdown limits, stale-data rejection and kill switch.
6. Portfolio allocator and paper execution: overlap-aware capital allocation, order-state reconciliation, partial fills and realistic costs.
7. Monitored model registry: versioning, drift monitoring, challenger/shadow testing and explicit promotion approvals.

## Implemented foundation
- Existing deterministic Go scoring contract is retained as a non-production research baseline only; it is not a trained predictive model.
- New Python trainer creates separate gradient-boosted classification models for Equity, Futures and Options.
- Training labels compare instrument forward returns with supplied round-trip costs; forward returns are never model features.
- Expanding chronological walk-forward folds, purge gap, fold metrics, dataset SHA-256 and conservative paper-review gates are implemented.
- Model artifacts are explicitly marked research-only; no live execution or production auto-loading is enabled.

## Evidence required before claiming predictive value
Use verified historical and Breeze data with point-in-time instrument metadata. Validate fills, brokerage, taxes, exchange charges, spread, slippage, market impact, corporate actions, futures rollover and option expiry. Require a final untouched holdout, multiple market regimes, robust parameter sensitivity, sufficient trade count, drawdown controls and forward paper testing. Avoid look-ahead, survivorship, selection and overlapping-label leakage.

No strategy is promoted based on a single backtest. A paper-review gate is not proof of profitability. Live execution remains disabled until model evidence, operational controls, broker/API permissions and applicable Indian regulatory/exchange requirements are independently confirmed.
