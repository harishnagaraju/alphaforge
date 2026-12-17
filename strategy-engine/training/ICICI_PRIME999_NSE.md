# ICICI Direct Prime 999 — NSE equity delivery preset

The `icici_prime999.py` preset configures the cash-delivery cost model using the rates visible on ICICI Direct's official brokerage page as checked 2026-12-17:

- Brokerage: 0.22% for Prime 999 delivery.
- GST: 18% on brokerage, exchange transaction charges and SEBI turnover charges.
- Delivery STT: 0.1% on buy and sell.
- NSE exchange transaction charges including IPFT: 0.00307% on buy and sell.
- SEBI turnover charges: 0.0001% on buy and sell.
- Delivery stamp duty: 0.015% on buy.
- CDSL demat debit: ₹20 + GST per scrip sold per day (ICICI Direct's page). The generic model currently represents this as a fixed sell-side charge per sell order. The portfolio integration MUST aggregate by scrip/day before charging to avoid duplicate DP charges where multiple sell orders hit the same ISIN on one day.
- Slippage is a required caller input; it is not guessed.
- Brokerage cap is unset because no Prime 999 delivery cap is stated in the published schedule.

Official source: https://www.icicidirect.com/brokerage (Statutory Charges and Other Charges sections). The published page's plan selector also describes Prime 999 + iVALUE as ₹20/order for intraday/F&O; this is a different bundle. The user-provided Prime 999 table states 0.022% intraday/futures and ₹49/lot options. Do not apply delivery brokerage to derivatives.

This preset covers NSE cash delivery only. BSE rates, intraday, futures and options require separate segment-specific brokerage schedules. Options brokerage is per lot and must be modeled from actual executed lots; do not translate it into a turnover percentage.

Rates may change and customer-specific plans can differ. Confirm the active plan in the ICICI Direct account and reconcile each charge with actual contract notes. This preset is research configuration, not an execution authorization or guarantee of exact contract-note charges.
