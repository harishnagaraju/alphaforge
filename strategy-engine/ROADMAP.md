# Strategy Engine Build Roadmap

| Stage | Deliverable | Acceptance criteria |
|---|---|---|
| S1 | Strategy contract and three segment scorers | Unit tests, strict input validation, explainable output, no execution |
| S2 | Breeze market-data adapters | Authenticated, timestamped equity/futures/options data; stale/missing data rejected |
| S3 | Historical store and backtester | Reproducible runs with costs, slippage, corporate actions and expiry handling |
| S4 | Equity/Futures/Options strategy families | Out-of-sample and walk-forward evidence; no look-ahead leakage |
| S5 | Risk governor and portfolio allocator | Hard capital/drawdown/exposure limits and tested kill switch |
| S6 | Paper forward execution | Reconciled order lifecycle, partial fills, realistic costs and performance report |
| S7 | Controlled live execution | Separate approval gate, broker compliance, explicit user enablement and monitoring |

A model score is not a promise of profitability. No stage may silently enable real-money orders.
