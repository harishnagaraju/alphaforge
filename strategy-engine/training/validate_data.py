#!/usr/bin/env python3
"""Validate historical AlphaForge training data provenance and segment schema."""
from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path

import numpy as np
import pandas as pd

SEGMENTS = ("EQUITY", "FUTURES", "OPTIONS")
FEATURES = (
    "return_1", "return_5", "range_pct", "volume_zscore", "atr_pct",
    "rsi_14", "trend_strength", "oi_change_pct", "basis_pct",
    "iv_percentile", "delta", "bid_ask_spread_pct", "days_to_expiry",
)
BASE_REQUIRED = (
    "timestamp", "exchange_timestamp", "segment", "symbol", "instrument_id",
    "source", "source_file_sha256", "forward_return", "round_trip_cost_bps",
)
DERIVATIVE_REQUIRED = ("expiry_date",)
OPTION_REQUIRED = ("option_type", "strike", "iv_percentile", "delta")
ALLOWED_SOURCES = {"ICICI_BREEZE", "NSE_BHAVCOPY", "VERIFIED_VENDOR"}


def validate(path: Path) -> dict:
    frame = pd.read_csv(path)
    missing = sorted(set(BASE_REQUIRED + FEATURES) - set(frame.columns))
    if missing:
        raise ValueError("missing required columns: " + ", ".join(missing))

    frame["segment"] = frame["segment"].astype(str).str.upper()
    unknown = sorted(set(frame.segment.dropna()) - set(SEGMENTS))
    if unknown:
        raise ValueError("unknown segments: " + ", ".join(unknown))
    if frame[list(BASE_REQUIRED)].isna().any().any():
        raise ValueError("required provenance/label columns contain null values")
    if not frame.source.astype(str).str.upper().isin(ALLOWED_SOURCES).all():
        raise ValueError("source must be ICICI_BREEZE, NSE_BHAVCOPY or VERIFIED_VENDOR")
    if not frame.source_file_sha256.astype(str).str.fullmatch(r"[0-9a-fA-F]{64}").all():
        raise ValueError("source_file_sha256 must contain a SHA-256 hex digest")

    frame["timestamp"] = pd.to_datetime(frame.timestamp, utc=True, errors="coerce")
    frame["exchange_timestamp"] = pd.to_datetime(
        frame.exchange_timestamp, utc=True, errors="coerce"
    )
    if frame[["timestamp", "exchange_timestamp"]].isna().any().any():
        raise ValueError("invalid timestamp or exchange_timestamp")
    if (frame.timestamp < frame.exchange_timestamp).any():
        raise ValueError("feature timestamp cannot precede exchange timestamp")
    if frame.duplicated(["segment", "instrument_id", "timestamp"]).any():
        raise ValueError("duplicate segment/instrument_id/timestamp rows")

    numeric = list(FEATURES) + ["forward_return", "round_trip_cost_bps"]
    for column in numeric:
        frame[column] = pd.to_numeric(frame[column], errors="coerce")
    if frame[numeric].isna().any().any():
        raise ValueError("feature and label columns must be numeric and non-null")
    if not np.isfinite(frame[numeric].to_numpy(dtype=float)).all():
        raise ValueError("feature and label columns must be finite")
    if (frame.round_trip_cost_bps < 0).any():
        raise ValueError("round_trip_cost_bps cannot be negative")

    by_segment = {}
    for segment, rows in frame.groupby("segment"):
        if segment in ("FUTURES", "OPTIONS"):
            absent = sorted(set(DERIVATIVE_REQUIRED) - set(frame.columns))
            if absent:
                raise ValueError(f"{segment} missing contract columns: " + ", ".join(absent))
            expiry = pd.to_datetime(rows.expiry_date, errors="coerce")
            if expiry.isna().any():
                raise ValueError(f"{segment} expiry_date contains invalid values")
        if segment == "OPTIONS":
            absent = sorted(set(OPTION_REQUIRED) - set(frame.columns))
            if absent:
                raise ValueError("OPTIONS missing columns: " + ", ".join(absent))
            if rows[list(OPTION_REQUIRED)].isna().any().any():
                raise ValueError("OPTIONS contract fields contain null values")
            if not rows.option_type.astype(str).str.upper().isin({"CE", "PE", "CALL", "PUT"}).all():
                raise ValueError("OPTIONS option_type must be CE/PE or CALL/PUT")
            if (pd.to_numeric(rows.strike, errors="coerce") <= 0).any():
                raise ValueError("OPTIONS strike must be positive")
        by_segment[segment] = {
            "rows": int(len(rows)),
            "symbols": int(rows.symbol.nunique()),
            "start": rows.timestamp.min().isoformat(),
            "end": rows.timestamp.max().isoformat(),
            "sources": sorted(rows.source.astype(str).str.upper().unique().tolist()),
        }

    return {
        "status": "VALIDATION_PASSED",
        "file": path.name,
        "file_sha256": hashlib.sha256(path.read_bytes()).hexdigest(),
        "rows": int(len(frame)),
        "segments": by_segment,
        "warning": "Schema/provenance validation is not proof of economic correctness or point-in-time feature integrity.",
    }


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--csv", type=Path, required=True)
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    report = validate(args.csv)
    rendered = json.dumps(report, indent=2, allow_nan=False)
    if args.output:
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(rendered + "\n")
    print(rendered)


if __name__ == "__main__":
    main()
