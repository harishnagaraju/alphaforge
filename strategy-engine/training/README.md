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

Corporate actions must be verified and supplied by the data layer. Dividend tax is excluded. Transaction costs can now be injected as an explicit segment cost model. The ICICI Prime 999 NSE delivery preset charges brokerage, statutory levies, GST, slippage and one CDSL DP debit per symbol/ISIN per sell date. The legacy round-trip-bps estimate remains available only when no cost model is supplied; events label which method was used. This simulator is not yet connected to historical ingestion or a candidate-ranking model.

## Remaining limitations

The equity simulator does not model market impact, order-book fills, partial fills, circuit limits, exchange holidays, delisting, rights issues, mergers, tax-lot accounting or broker-specific settlement. The derivatives component currently calculates expiry payoff/risk for supplied legs; it is not a full historical multi-leg fill/mark-to-market simulator and does not yet model IV/Greeks evolution, early exercise, expiry settlement rules, rollover or margin changes. Historical data must be independently reconciled to source records and evaluated on an untouched holdout before paper trading or performance claims.


## ICICI Direct Prime 999 segment costs

- Cash delivery: `prime_999_nse_delivery(slippage_bps=Decimal(...))`, integrated into the equity simulator through its `cost_model` argument. Buy-side charges are debited on entry; actual sell-side charges are debited on exit; the 6% target price solves for net profit after modeled charges. CDSL DP is aggregated once per symbol/ISIN per sell date.
- Intraday: `prime_999_nse_intraday(slippage_bps=...)` uses the supplied 0.022% brokerage and published statutory rates.
- Futures: `prime_999_nse_futures(slippage_bps=...)` uses the supplied 0.022% brokerage and published statutory rates.
- Options: `Prime999OptionsCostModel` charges ₹49 per lot per executed side/order, plus premium-based statutory charges and explicit slippage. Each leg/fill must be costed separately. Exercise/assignment and physical-delivery charges require a separate settlement workflow.
- Segment schedules are research estimates and must be reconciled against actual contract notes. No contract-note sample has yet been provided; no reconciliation is claimed.


## Contract-note reconciliation

`contract_note_reconciliation.py` compares anonymised actual ICICI contract-note rows with AlphaForge estimate rows using canonical CSV columns: `trade_id,trade_date,segment,symbol,side,brokerage,exchange,sebi,stt,stamp_duty,gst,dp,other_charges`. It reports unmatched trades and component-level variances; duplicate keys and malformed amounts fail closed.

```bash
PYTHONPATH=strategy-engine/training python strategy-engine/training/contract_note_reconciliation.py --actual anonymised_actual.csv --estimates alphaforge_estimates.csv --tolerance 0.01 --output reconciliation.json
```

A green report validates only the supplied rows. It does not establish calibrated rates without actual notes from the active account plan. Exclude account/client/PAN/bank/contact identifiers.

## Options expiry settlement

`options_settlement.py` estimates cash-settled index option intrinsic cashflows and incremental 0.15% exercise STT for long exercised options. For physically settled stock options it identifies share delivery direction and calculates strike-value delivery notional, brokerage, STT, stamp duty, exchange/SEBI charges and GST. Physical settlement fails closed unless a schedule is explicitly supplied. The ICICI 0.15% physical-delivery brokerage is a configurable estimate; all other physical settlement rates must be verified against current broker contract notes and applicable rules. This is not an exercise instruction or a check of available funds/securities.
