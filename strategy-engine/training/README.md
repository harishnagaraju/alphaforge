# AlphaForge predictive research trainer

This component trains three separate research classifiers: EQUITY, FUTURES and OPTIONS. It never sends broker orders or enables live execution.

## Mandatory historical data provenance

See DATASET_CONTRACT.md. Training runs the provenance/schema validator before fitting. Every row must identify source, immutable source-file SHA-256, exchange timestamp, instrument ID, segment and round-trip costs. Options rows must represent actual option contracts, not synthetic premiums inferred from index prices.

Populate segment-relevant features; features irrelevant to a segment may be blank and are median-imputed within each training fold. Forward return is used only to create the label and is never a model input.

## Run

```bash
pip install -r strategy-engine/training/requirements.txt
PYTHONPATH=strategy-engine/training python strategy-engine/training/validate_data.py --csv data/equity_training.csv
PYTHONPATH=strategy-engine/training python strategy-engine/training/train.py --csv data/equity_training.csv --segment EQUITY
PYTHONPATH=strategy-engine/training python strategy-engine/training/train.py --csv data/futures_training.csv --segment FUTURES
PYTHONPATH=strategy-engine/training python strategy-engine/training/train.py --csv data/options_training.csv --segment OPTIONS
```

Artifacts are research-only. PAPER_REVIEW_REQUIRED is a human review gate, not proof of profitability or permission to trade live.

## Event-driven equity portfolio simulator

`portfolio_backtester.py` now provides a research-only event-driven cash-equity simulator with:
- Multiple overlapping stock positions and cash / deployed-capital constraints.
- Independent 6% net target checks and full-quantity exits per position.
- Owner-decision red flags; no automatic emergency liquidation or routine stop-loss.
- Five-session cash review without forced deployment.
- Daily portfolio equity snapshots, mark-to-market P&L and peak-to-trough portfolio drawdown.
- Explicit stale-price flags when a held symbol has no fresh mark for a session.
- Manually supplied stock-split adjustments and dividend accrual / payment-date settlement.

Corporate actions must be verified and supplied by the data layer. Dividend tax is excluded. Transaction costs are still a configurable round-trip basis-point estimate on entry notional, not an exchange-grade statutory fee calculator. This simulator is not yet connected to historical ingestion or a candidate-ranking model.

## Remaining limitations

The equity simulator does not model market impact, order-book fills, partial fills, circuit limits, exchange holidays, delisting, rights issues, mergers, tax-lot accounting or broker-specific settlement. The derivatives component currently calculates expiry payoff/risk for supplied legs; it is not a full historical multi-leg fill/mark-to-market simulator and does not yet model IV/Greeks evolution, early exercise, expiry settlement rules, rollover or margin changes. Historical data must be independently reconciled to source records and evaluated on an untouched holdout before paper trading or performance claims.
