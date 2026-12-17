# Strategy Engine Build Roadmap

| Stage | Deliverable | Acceptance criteria |
|---|---|---|
| S1 | Frozen strategy specification and deterministic policy checks | Tests enforce individual equity 6% net target, no automatic equity stop/red-flag sale, five-session decision prompt without forced buying, derivatives hedging/payoff checks and monthly trade cap |
| S2 | Breeze market-data normalization | Authenticated, timestamped equity/futures/options data; stale/missing data rejected; contract master versioned |
| S3 | Three segment-specific ML models | Equity, Futures and Options trained separately on verified historical data; point-in-time features; purged walk-forward evaluation |
| S4 | Historical store and realistic backtester | Equity corporate actions/survivorship; futures expiry/rollover; option-chain/leg fills/expiry; costs, slippage and market impact |
| S5 | Strategy research and portfolio simulation | Equity capital rotation and combined hedged derivatives strategy; untouched holdout; regime and sensitivity reports |
| S6 | Risk governor and alert workflow | Capital/margin/exposure limits, max-loss verification, owner decision for equity red flags, kill switch |
| S7 | Paper forward execution | Reconciled lifecycle, partial fills, realistic costs and performance report |
| S8 | Controlled live execution | Separate explicit approval, broker/API compliance, customer authorisation and monitoring |

No stage may silently enable real-money orders. Models fail closed when data quality, payoff verification or evidence is insufficient. A backtest or paper result is not a guarantee of future profitability.
