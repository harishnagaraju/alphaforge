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

## Known limitations

This is a segment-classifier foundation, not yet the portfolio simulator implementing the 6% capital-rotation rules. It does not model overlapping portfolio positions, target-price exits, cash availability, multi-leg option fills/payoffs, expiry/rollover, corporate actions, market impact or full exchange-specific execution. Those are required before meaningful performance claims. Historical data must be independently reconciled to source records and evaluated on an untouched holdout before paper trading.
