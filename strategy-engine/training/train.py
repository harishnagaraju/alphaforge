#!/usr/bin/env python3
"""Leakage-aware walk-forward research trainer. Never places or enables orders."""
from __future__ import annotations

import argparse
import hashlib
import json
import math
from pathlib import Path

import joblib
import numpy as np
import pandas as pd
from sklearn.ensemble import HistGradientBoostingClassifier
from sklearn.impute import SimpleImputer
from sklearn.pipeline import Pipeline

SEGMENTS = ("EQUITY", "FUTURES", "OPTIONS")
FEATURES = (
    "return_1", "return_5", "range_pct", "volume_zscore", "atr_pct",
    "rsi_14", "trend_strength", "oi_change_pct", "basis_pct",
    "iv_percentile", "delta", "bid_ask_spread_pct", "days_to_expiry",
)
REQUIRED = ("timestamp", "segment", "symbol", "forward_return", "round_trip_cost_bps")


def profit_factor(values: np.ndarray) -> float:
    gains = float(values[values > 0].sum())
    losses = float(-values[values < 0].sum())
    return gains / losses if losses > 0 else (math.inf if gains > 0 else 0.0)


def max_drawdown(values: np.ndarray) -> float:
    curve = np.cumprod(1.0 + values)
    peaks = np.maximum.accumulate(np.r_[1.0, curve])[1:]
    return float(np.min(curve / peaks - 1.0)) if len(curve) else 0.0


def make_model(seed: int) -> Pipeline:
    return Pipeline([
        ("imputer", SimpleImputer(strategy="median", add_indicator=True)),
        ("classifier", HistGradientBoostingClassifier(
            max_iter=160, learning_rate=0.06, max_leaf_nodes=15,
            l2_regularization=2.0, random_state=seed,
        )),
    ])


def load_data(path: Path, segment: str) -> tuple[pd.DataFrame, str]:
    raw = pd.read_csv(path)
    missing = sorted(set(REQUIRED + FEATURES) - set(raw.columns))
    if missing:
        raise ValueError("CSV missing columns: " + ", ".join(missing))
    raw["segment"] = raw["segment"].astype(str).str.upper()
    if segment not in SEGMENTS:
        raise ValueError("segment must be EQUITY, FUTURES or OPTIONS")
    data = raw.loc[raw.segment == segment].copy()
    data["timestamp"] = pd.to_datetime(data.timestamp, utc=True, errors="coerce")
    data = data.dropna(subset=["timestamp", "forward_return", "round_trip_cost_bps"])
    data = data.sort_values(["timestamp", "symbol"], kind="stable").reset_index(drop=True)
    if len(data) < 800:
        raise ValueError(f"{segment} needs at least 800 valid chronological rows; got {len(data)}")
    if (data.round_trip_cost_bps < 0).any():
        raise ValueError("round_trip_cost_bps cannot be negative")
    digest = hashlib.sha256(path.read_bytes()).hexdigest()
    return data, digest


def evaluate(args: argparse.Namespace) -> dict:
    data, digest = load_data(args.csv, args.segment)
    n = len(data)
    first_train = int(n * args.initial_train_fraction)
    if first_train < 500:
        raise ValueError("initial training window must contain at least 500 rows")
    boundaries = np.linspace(first_train, n, args.folds + 1, dtype=int)
    fold_reports, oos_returns, oos_labels, oos_probs = [], [], [], []
    final_model = None
    for fold in range(args.folds):
        test_start, test_end = int(boundaries[fold]), int(boundaries[fold + 1])
        train_end = test_start - args.purge_bars
        if train_end < 500 or test_end <= test_start:
            raise ValueError("insufficient rows for requested walk-forward folds/purge")
        train = data.iloc[:train_end]
        test = data.iloc[test_start:test_end]
        # Target uses forward return less round-trip cost. It is never included as a feature.
        y_train = (train.forward_return.to_numpy() * 10000.0 >
                   train.round_trip_cost_bps.to_numpy()).astype(int)
        if len(np.unique(y_train)) < 2:
            raise ValueError(f"fold {fold + 1} training labels contain only one class")
        model = make_model(args.seed + fold)
        model.fit(train.loc[:, FEATURES], y_train)
        probs = model.predict_proba(test.loc[:, FEATURES])[:, 1]
        take = probs >= args.probability_threshold
        net = (test.forward_return.to_numpy() -
               test.round_trip_cost_bps.to_numpy() / 10000.0)[take]
        labels = (test.forward_return.to_numpy() * 10000.0 >
                  test.round_trip_cost_bps.to_numpy()).astype(int)
        fold_reports.append({
            "fold": fold + 1, "train_rows": len(train), "test_rows": len(test),
            "trades": int(take.sum()),
            "precision": float(np.mean(labels[take])) if take.any() else 0.0,
            "net_return_sum": float(net.sum()),
            "mean_net_return": float(net.mean()) if len(net) else 0.0,
            "profit_factor": profit_factor(net),
            "max_drawdown": max_drawdown(net),
        })
        oos_returns.extend(net.tolist())
        oos_labels.extend(labels.tolist())
        oos_probs.extend(probs.tolist())
        final_model = model

    trades = np.asarray(oos_returns, dtype=float)
    report = {
        "segment": args.segment, "dataset_sha256": digest, "rows": n,
        "feature_columns": list(FEATURES), "target_definition":
        "forward_return > round_trip_cost_bps / 10000",
        "probability_threshold": args.probability_threshold,
        "folds": fold_reports, "out_of_sample_trades": len(trades),
        "out_of_sample_net_return_sum": float(trades.sum()),
        "out_of_sample_mean_net_return": float(trades.mean()) if len(trades) else 0.0,
        "out_of_sample_profit_factor": profit_factor(trades),
        "out_of_sample_max_drawdown": max_drawdown(trades),
        "positive_folds": sum(f["net_return_sum"] > 0 for f in fold_reports),
        "promotion_status": "RESEARCH_ONLY",
        "promotion_reasons": [],
        "execution_enabled": False,
    }
    # Conservative research gate; intentionally does not equate a pass with profitability.
    if len(trades) < args.minimum_trades:
        report["promotion_reasons"].append("insufficient out-of-sample trades")
    if report["out_of_sample_net_return_sum"] <= 0:
        report["promotion_reasons"].append("non-positive aggregate out-of-sample net return")
    if report["out_of_sample_profit_factor"] < args.minimum_profit_factor:
        report["promotion_reasons"].append("profit factor below research threshold")
    if report["positive_folds"] < args.minimum_positive_folds:
        report["promotion_reasons"].append("too few profitable walk-forward folds")
    if report["out_of_sample_max_drawdown"] < -args.max_drawdown:
        report["promotion_reasons"].append("out-of-sample drawdown exceeds limit")
    if not report["promotion_reasons"]:
        report["promotion_status"] = "PAPER_REVIEW_REQUIRED"

    args.output.mkdir(parents=True, exist_ok=True)
    (args.output / "metrics.json").write_text(json.dumps(report, indent=2, allow_nan=False))
    # Keep the last chronological model as a research artifact only; never auto-load in production.
    joblib.dump({"model": final_model, "features": list(FEATURES),
                 "segment": args.segment, "dataset_sha256": digest,
                 "status": report["promotion_status"], "execution_enabled": False},
                args.output / f"{args.segment.lower()}-research.joblib")
    return report


def parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--csv", type=Path, required=True)
    p.add_argument("--segment", required=True, choices=SEGMENTS)
    p.add_argument("--output", type=Path, default=Path("artifacts/research"))
    p.add_argument("--folds", type=int, default=4)
    p.add_argument("--initial-train-fraction", type=float, default=0.60)
    p.add_argument("--purge-bars", type=int, default=1)
    p.add_argument("--probability-threshold", type=float, default=0.60)
    p.add_argument("--minimum-trades", type=int, default=100)
    p.add_argument("--minimum-profit-factor", type=float, default=1.20)
    p.add_argument("--minimum-positive-folds", type=int, default=3)
    p.add_argument("--max-drawdown", type=float, default=0.15)
    p.add_argument("--seed", type=int, default=42)
    return p


if __name__ == "__main__":
    args = parser().parse_args()
    if args.folds < 2 or not 0.4 <= args.initial_train_fraction <= 0.8:
        raise SystemExit("folds must be >=2 and initial-train-fraction between 0.4 and 0.8")
    if not 0.5 < args.probability_threshold < 1:
        raise SystemExit("probability-threshold must be between 0.5 and 1")
    print(json.dumps(evaluate(args), indent=2, allow_nan=False))
