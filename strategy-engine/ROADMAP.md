# Strategy Engine Build Roadmap

| Stage | Deliverable | Acceptance criteria |
|---|---|---|
| S1 | Strategy contract and segment baselines | Unit tests, strict input validation, explainable output, no execution |
| S2 | Breeze data adapters | Authenticated, timestamped equity/futures/options data; stale/missing data rejected |
| S3 | Predictive training foundation | Separate segment models, point-in-time features, leakage-safe labels, purged walk-forward evaluation |
| S4 | Historical store and realistic backtester | Costs, slippage, corporate actions, futures expiry/rollover, option expiry and fill simulation |
| S5 | Segment strategy research | Out-of-sample and untouched holdout evidence across market regimes |
| S6 | Risk governor and portfolio allocator | Hard capital/drawdown/exposure limits and tested kill switch |
| S7 | Paper forward execution | Reconciled lifecycle, partial fills, realistic costs and performance report |
| S8 | Controlled live execution | Separate explicit approval, broker compliance, customer authorisation and monitoring |

The predictive trainer is a research foundation, not a proven profitable algorithm. No stage may silently enable real-money orders. Models must fail closed when data quality or evidence is insufficient.
