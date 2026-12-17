# AlphaForge strategy-engine research

AlphaForge's strategy scope is cash Equity, Futures and Options. See [AUTONOMOUS_STRATEGY_SPEC.md](AUTONOMOUS_STRATEGY_SPEC.md) for the frozen owner-approved operating rules and [policy.json](policy.json) for machine-readable policy.

## Current implementation

- Three separate ML research models: EQUITY, FUTURES and OPTIONS.
- Deterministic policy checks in `training/policy.py` for the individual equity 6% net target, five-session decision prompt, owner-only red flags, provisional allocation limits, mandatory derivatives hedge/payoff checks and two-entry monthly cap.
- Event-driven equity portfolio simulator in `training/portfolio_backtester.py`: overlapping positions, cash/deployed capital, full-position 6% net exits, portfolio equity curve, actual peak-to-trough portfolio drawdown, stale-mark warnings, split adjustments and dividend accrual/settlement.
- The derivatives target is 6% net on capital allocated to the entire combined trade; all legs close at target.
- Research trainer uses chronological walk-forward folds and stores dataset hashes.
- No live execution, production auto-loading or broker order placement.

## Test

```bash
pip install -r strategy-engine/training/requirements.txt
PYTHONPATH=strategy-engine/training python -m unittest discover -s strategy-engine/training -p "test_*.py"
```

Policy thresholds for portfolio allocation are explicitly provisional pending backtest calibration. Never use this research policy as a live trading authorization.
