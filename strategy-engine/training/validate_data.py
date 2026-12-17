#!/usr/bin/env python3
"""Validate historical AlphaForge training data provenance and segment schema."""
from __future__ import annotations
import argparse, hashlib, json
from pathlib import Path
import numpy as np
import pandas as pd

SEGMENTS = ("EQUITY", "FUTURES", "OPTIONS")
FEATURES = ("return_1","return_5","range_pct","volume_zscore","atr_pct","rsi_14","trend_strength","oi_change_pct","basis_pct","iv_percentile","delta","bid_ask_spread_pct","days_to_expiry")
COMMON = FEATURES[:7]
SEGMENT_FEATURES = {"EQUITY": COMMON, "FUTURES": COMMON + ("oi_change_pct","basis_pct"), "OPTIONS": FEATURES}
BASE = ("timestamp","exchange_timestamp","segment","symbol","instrument_id","source","source_file_sha256","forward_return","round_trip_cost_bps")
SOURCES = {"ICICI_BREEZE","NSE_BHAVCOPY","VERIFIED_VENDOR"}

def validate(path: Path) -> dict:
    df = pd.read_csv(path)
    missing = sorted(set(BASE + FEATURES) - set(df.columns))
    if missing: raise ValueError("missing required columns: " + ", ".join(missing))
    df["segment"] = df.segment.astype(str).str.upper()
    unknown = sorted(set(df.segment.dropna()) - set(SEGMENTS))
    if unknown: raise ValueError("unknown segments: " + ", ".join(unknown))
    if df[list(BASE)].isna().any().any(): raise ValueError("required provenance/label columns contain null values")
    if not df.source.astype(str).str.upper().isin(SOURCES).all(): raise ValueError("source must be ICICI_BREEZE, NSE_BHAVCOPY or VERIFIED_VENDOR")
    if not df.source_file_sha256.astype(str).str.fullmatch(r"[0-9a-fA-F]{64}").all(): raise ValueError("source_file_sha256 must contain a SHA-256 hex digest")
    df["timestamp"] = pd.to_datetime(df.timestamp, utc=True, errors="coerce")
    df["exchange_timestamp"] = pd.to_datetime(df.exchange_timestamp, utc=True, errors="coerce")
    if df[["timestamp","exchange_timestamp"]].isna().any().any(): raise ValueError("invalid timestamp or exchange_timestamp")
    if (df.timestamp < df.exchange_timestamp).any(): raise ValueError("feature timestamp cannot precede exchange timestamp")
    if df.duplicated(["segment","instrument_id","timestamp"]).any(): raise ValueError("duplicate segment/instrument_id/timestamp rows")
    numeric = list(FEATURES) + ["forward_return","round_trip_cost_bps"]
    for col in numeric: df[col] = pd.to_numeric(df[col], errors="coerce")
    if not np.isfinite(df[["forward_return","round_trip_cost_bps"]].to_numpy(dtype=float)).all(): raise ValueError("forward_return and round_trip_cost_bps must be finite")
    if (df.round_trip_cost_bps < 0).any(): raise ValueError("round_trip_cost_bps cannot be negative")
    for segment, rows in df.groupby("segment"):
        relevant = list(SEGMENT_FEATURES[segment])
        if rows[relevant].isna().any().any(): raise ValueError(f"{segment} has missing required point-in-time features")
        if not np.isfinite(rows[relevant].to_numpy(dtype=float)).all(): raise ValueError(f"{segment} features must be finite")
        if segment in ("FUTURES","OPTIONS"):
            if "expiry_date" not in df or pd.to_datetime(rows.expiry_date, errors="coerce").isna().any(): raise ValueError(f"{segment} requires valid expiry_date")
        if segment == "OPTIONS":
            if any(c not in df for c in ("option_type","strike")): raise ValueError("OPTIONS requires option_type and strike")
            if rows[["option_type","strike"]].isna().any().any(): raise ValueError("OPTIONS contract fields contain null values")
            if not rows.option_type.astype(str).str.upper().isin({"CE","PE","CALL","PUT"}).all(): raise ValueError("OPTIONS option_type must be CE/PE or CALL/PUT")
            if (pd.to_numeric(rows.strike, errors="coerce") <= 0).any(): raise ValueError("OPTIONS strike must be positive")
    segments = {s: {"rows":int(len(g)),"symbols":int(g.symbol.nunique()),"start":g.timestamp.min().isoformat(),"end":g.timestamp.max().isoformat(),"sources":sorted(g.source.astype(str).str.upper().unique().tolist())} for s,g in df.groupby("segment")}
    return {"status":"VALIDATION_PASSED","file":path.name,"file_sha256":hashlib.sha256(path.read_bytes()).hexdigest(),"rows":int(len(df)),"segments":segments,"warning":"Schema/provenance validation does not prove economic correctness or point-in-time feature integrity."}

def main():
    p=argparse.ArgumentParser(description=__doc__); p.add_argument("--csv",type=Path,required=True); p.add_argument("--output",type=Path); a=p.parse_args()
    report=validate(a.csv); rendered=json.dumps(report,indent=2,allow_nan=False)
    if a.output: a.output.parent.mkdir(parents=True,exist_ok=True); a.output.write_text(rendered+"\n")
    print(rendered)
if __name__=="__main__": main()
