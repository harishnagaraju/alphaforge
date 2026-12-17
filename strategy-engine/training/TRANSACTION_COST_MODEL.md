# Indian cash-equity transaction cost model

`transaction_costs.py` is a research-only, Decimal-based estimator. It calculates buy and sell order charges separately and reports brokerage, brokerage cap/minimum, exchange transaction charges, SEBI turnover fees, buy/sell STT, buy-side stamp duty, configurable GST components, sell-side DP charge and slippage.

## Configuration is mandatory

Construct `EquityCostSchedule` with explicit Decimal values sourced from the applicable ICICI Direct plan, exchange schedule and current statutory notifications. Rates are fractions of turnover (for example, `Decimal("0.0003")` means 3 basis points). Amounts are rupees. The model deliberately ships with no assumed broker rates and fails closed for missing, invalid, non-Decimal or unsupported configuration. GST applicability flags allow the configured schedule to specify which components form the GST base.

DP is modeled as a configurable fixed amount per sell order. If the broker applies it per ISIN/day or has other conditional rules, the calling order aggregator must implement those rules before using the model. Brokerage minimum and cap apply per order. Slippage is modeled as a cost on each side's turnover.

## Calculation and rounding

For each side: calculate gross turnover; calculate percentage brokerage then apply configured minimum/cap; calculate exchange, SEBI, applicable STT, buy stamp duty, GST on enabled charge components, sell DP charge and slippage. Each component is rounded independently to paise using ROUND_HALF_UP. The round-trip is the sum of separately rounded buy and sell components.

Net P&L = quantity × (exit price − entry price) − buy costs − sell costs. The 6% net target is measured against entry notional. `target_exit_price` uses bisection and paise-level verification because sell-side charges depend on exit turnover.

## Accuracy boundary

This model is only as accurate as the configured broker/exchange/statutory schedule and the assumptions above. It is not a substitute for ICICI Direct contract notes. Reconcile every component against actual contract notes and update the schedule when plans, exchange rates or regulations change. It currently does not model order splitting, intraday-vs-delivery product classification, exemptions, taxes outside the listed components, conditional DP aggregation, auction/physical settlement, market impact or partial fills.

The legacy portfolio backtester still uses an explicitly estimated round-trip bps proxy until this standalone engine is integrated and separately validated. Do not interpret proxy backtests as statutory-cost-accurate performance.
