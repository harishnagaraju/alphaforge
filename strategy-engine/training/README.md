# AlphaForge predictive research trainer

This is the first real model-training component, not a claim of profitable AI. It trains a separate gradient-boosted classifier for each of EQUITY, FUTURES and OPTIONS and evaluates it using expanding chronological walk-forward folds.

## Data contract

Provide one CSV per training run with these columns:

- Metadata: `timestamp` (UTC or timezone-aware), `segment`, `symbol`.
- Label inputs: `forward_return` (decimal return of the traded instrument over the chosen future horizon) and `round_trip_cost_bps` (brokerage, taxes, exchange charges and estimated slippage for that round trip).
- Features: `return_1, return_5, range_pct, volume_zscore, atr_pct, rsi_14, trend_strength, oi_change_pct, basis_pct, iv_percentile, delta, bid_ask_spread_pct, days_to_expiry`.

Features must be calculated using information available at the decision timestamp only. The forward return is used solely to create the training label and is explicitly excluded from model inputs. For each segment, populate only valid segment features; unavailable values may be blank and are median-imputed within each training fold. Options rows must represent the actual option contract being evaluated, with its own forward return and realistic spread/cost assumptions.

## Run

```bash
python -m venv .venv
. .venv/bin/activate
pip install -r strategy-engine/training/requirements.txt
python strategy-engine/training/train.py --csv data/equity_training.csv --segment EQUITY
python strategy-engine/training/train.py --csv data/futures_training.csv --segment FUTURES
python strategy-engine/training/train.py --csv data/options_training.csv --segment OPTIONS
```

Outputs are written to `artifacts/research`: fold metrics and a versioned research-only model artifact. A model can reach `PAPER_REVIEW_REQUIRED` only when minimum trade count, positive aggregate net returns, profit factor, positive fold count and drawdown gates all pass. This is a review gate, not proof of future profitability or permission to trade live.

## Validation rules

- Rows are sorted chronologically; each test fold is strictly later than its training window.
- A configurable purge gap separates training and test windows.
- All reported trade returns are net of the supplied round-trip costs.
- No random train/test split, synthetic data, fabricated labels or future-return feature leakage.
- Dataset SHA-256 is recorded for reproducibility.
- The last fold model is saved only as a research artifact. No production model loading, scheduling or order execution is implemented.
- This initial trainer does not yet model portfolio-level capital constraints, overlapping positions, expiry/rollover mechanics, corporate actions, borrow costs, market impact or exchange-specific fill simulation. Those are mandatory additions before any performance claim.

A credible validation requires verified Breeze/historical source data, correct point-in-time instrument metadata, corporate-action and contract-roll handling, realistic fills and charges, multiple market regimes, a final untouched holdout, and paper forward testing. Never describe a backtest result as a proven profitable algorithm.
