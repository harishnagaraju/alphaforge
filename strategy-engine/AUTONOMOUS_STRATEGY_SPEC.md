# AlphaForge autonomous strategy specification — v1

## Frozen product rules

This specification records the owner's final strategy decisions. It is the source of truth for the first implementation; thresholds explicitly marked provisional are engineering defaults, not user-approved risk appetite.

### A. Equity: individual-position capital rotation

- Equity model selects eligible NSE cash shares using point-in-time historical features and current ICICI Direct Breeze market data.
- Each holding has its own allocated capital and its own target.
- Exit 100% of that individual holding when its realised net return reaches **+6% after estimated round-trip trading charges**. The 6% is not measured against the whole portfolio.
- There is no routine automatic stop-loss and no time-based automatic liquidation.
- A red flag (fundamental, governance, exchange/regulatory, liquidity, abnormal price/volume or material adverse news) creates an alert with evidence, severity and HOLD / CONSIDER SELL recommendation. It requires the owner's decision; it never automatically sells.
- If no candidate qualifies, remain in cash. At five trading sessions without an allocation decision, surface the highest-ranked qualifying candidate and an explicit cash/no-trade recommendation. The fifth session does not force a purchase.
- Capital is rotated after a target exit, subject to the same entry and portfolio checks.
- Initial allocation caps (20% per stock, 30% per sector, 80% deployed / 20% cash) are provisional research defaults. They must be configurable and calibrated against realistic data before paper approval.
- Position sizing must account for minimum brokerage, taxes, statutory levies, spread and slippage. Do not create uneconomic tiny orders.

### B. Derivatives: one hedged strategy using Futures ML + Options ML

- Futures and options are not independent trade books. The Futures model estimates direction/regime; Options model evaluates calls/puts, premiums, liquidity, IV and Greeks; a combined controller chooses and validates the complete structure.
- Instruments: Bank Nifty or Sensex index derivatives, using the then-current exchange contract master and approximately one-month expiry (research window 20–40 calendar days, subject to actual listed expiries).
- AI may select call-side or put-side structures based on market regime.
- Protective hedge is mandatory. Reject naked short options and unhedged futures exposure.
- Before entry, calculate and verify complete multi-leg payoff, breakevens, maximum profit, maximum loss, margin, charges and slippage. A candidate without a verified payoff is rejected.
- 6% net target is measured against capital allocated to the entire combined trade, not index notional or option premium. At target, close 100% of all legs.
- Maximum two new trade entries per calendar month. This is a ceiling, not a quota.
- Maximum loss and margin must fit within allocated derivatives capital. Separate emergency risk controls and kill switch remain active even though the system does not use arbitrary routine stop-losses.
- Never assume a hedge makes a position risk-free. Gap risk, liquidity, execution mismatch, margin changes and slippage must be modelled.

### C. Three trained models, one controller

1. EQUITY model: cash-stock selection, return probability and opportunity ranking.
2. FUTURES model: index/futures direction, movement, basis, rollover and regime.
3. OPTIONS model: option contract evaluation, premium behaviour, IV/Greeks and hedge-leg selection.
4. Strategy controller: combines Futures + Options outputs into a single defined-risk derivatives proposal.
5. Deterministic risk governor: can reject any proposal; ML cannot override it.
6. Human red-flag workflow: equity red flags request owner input; they do not liquidate.

### D. Mandatory data and validation

- Offline training uses verified historical data, no synthetic prices or fabricated signals.
- Live market data source is ICICI Direct Breeze; preserve source, exchange timestamp, receipt timestamp and instrument identifiers.
- Equity backtests must account for corporate actions, survivorship and point-in-time universe membership.
- Futures backtests must account for contract master, lot-size changes, expiry, basis, rollover and realistic fills.
- Options backtests must use historical option-chain/contract data, bid/ask spreads, IV/Greeks, expiry payoff and leg-wise fills; underlying OHLC alone is insufficient.
- All segments require brokerage, taxes, exchange/statutory charges, slippage and market-impact assumptions.
- Use chronological purged walk-forward evaluation, an untouched final holdout, market-regime breakdowns and forward paper trading.
- Report net return, profit factor, drawdown, worst trade, consecutive losses, capital utilisation, turnover and trade count. A backtest is not a guarantee of future results.

### E. Release gates

- Current state: research/paper only; live execution disabled.
- No model artifact is production-loaded automatically.
- No broker order is sent by this implementation.
- Promotion requires verified datasets, complete backtester, test evidence, paper forward validation, broker/API permission and applicable SEBI/exchange compliance review.
- Any live execution requires a separate explicit owner approval.
