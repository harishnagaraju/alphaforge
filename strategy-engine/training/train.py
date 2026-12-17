#!/usr/bin/env python3
"""Timestamp-bucketed walk-forward research trainer. Never places or enables orders."""
from __future__ import annotations
import argparse, hashlib, json
from pathlib import Path
import joblib
import numpy as np
import pandas as pd
from sklearn.ensemble import HistGradientBoostingClassifier
from sklearn.impute import SimpleImputer
from sklearn.pipeline import Pipeline
from validate_data import validate

SEGMENTS=("EQUITY","FUTURES","OPTIONS")
FEATURES=("return_1","return_5","range_pct","volume_zscore","atr_pct","rsi_14","trend_strength","oi_change_pct","basis_pct","iv_percentile","delta","bid_ask_spread_pct","days_to_expiry")
REQUIRED=("timestamp","segment","symbol","forward_return","round_trip_cost_bps")

def profit_factor(v):
    gains=float(v[v>0].sum()); losses=float(-v[v<0].sum())
    return gains/losses if losses>0 else (999.0 if gains>0 else 0.0)

def max_drawdown(v):
    """Trade-sequence proxy only; not a portfolio equity-curve drawdown."""
    curve=np.cumprod(1.0+v); peaks=np.maximum.accumulate(np.r_[1.0,curve])[1:]
    return float(np.min(curve/peaks-1.0)) if len(curve) else 0.0

def make_model(seed):
    return Pipeline([("imputer",SimpleImputer(strategy="median",add_indicator=True)),("classifier",HistGradientBoostingClassifier(max_iter=160,learning_rate=0.06,max_leaf_nodes=15,l2_regularization=2.0,random_state=seed))])

def make_walk_forward_splits(data, folds, initial_train_fraction, purge_bars):
    """Return row-index arrays while keeping every timestamp bucket intact."""
    if folds < 2: raise ValueError("folds must be >= 2")
    if not 0.4 <= initial_train_fraction <= 0.8: raise ValueError("initial_train_fraction must be between 0.4 and 0.8")
    if purge_bars < 0: raise ValueError("purge_bars must be >= 0")
    timestamps=pd.to_datetime(data["timestamp"],utc=True,errors="coerce")
    if timestamps.isna().any(): raise ValueError("timestamp contains invalid values")
    unique=np.array(sorted(timestamps.unique()))
    first=int(len(unique)*initial_train_fraction)
    if first < 2: raise ValueError("initial training window must contain at least two unique timestamps")
    bounds=np.linspace(first,len(unique),folds+1,dtype=int)
    splits=[]
    for fold in range(folds):
        start,end=int(bounds[fold]),int(bounds[fold+1])
        train_end=start-purge_bars
        if train_end < 2 or end <= start:
            raise ValueError("insufficient unique timestamps for requested folds/purge")
        train_idx=np.flatnonzero(timestamps.isin(unique[:train_end]).to_numpy())
        test_idx=np.flatnonzero(timestamps.isin(unique[start:end]).to_numpy())
        if len(train_idx)==0 or len(test_idx)==0:
            raise ValueError("walk-forward fold has an empty train or test set")
        train_times=set(timestamps.iloc[train_idx]); test_times=set(timestamps.iloc[test_idx])
        if train_times & test_times: raise AssertionError("timestamp leakage across train/test boundary")
        splits.append((train_idx,test_idx))
    return splits

def load_data(path,segment):
    if segment not in SEGMENTS: raise ValueError("segment must be EQUITY, FUTURES or OPTIONS")
    validate(path)
    raw=pd.read_csv(path); missing=sorted(set(REQUIRED+FEATURES)-set(raw.columns))
    if missing: raise ValueError("CSV missing columns: "+", ".join(missing))
    raw["segment"]=raw.segment.astype(str).str.upper(); data=raw.loc[raw.segment==segment].copy()
    data["timestamp"]=pd.to_datetime(data.timestamp,utc=True,errors="coerce")
    data=data.dropna(subset=["timestamp","forward_return","round_trip_cost_bps"]).sort_values(["timestamp","symbol"],kind="stable").reset_index(drop=True)
    if len(data)<800: raise ValueError(f"{segment} needs at least 800 valid chronological rows; got {len(data)}")
    digest=hashlib.sha256(path.read_bytes()).hexdigest()
    return data,digest

def evaluate(args):
    data,digest=load_data(args.csv,args.segment)
    splits=make_walk_forward_splits(data,args.folds,args.initial_train_fraction,args.purge_bars)
    reports=[]; oos=[]; final_model=None
    for fold,(train_idx,test_idx) in enumerate(splits):
        train=data.iloc[train_idx]; test=data.iloc[test_idx]
        y=(train.forward_return.to_numpy()*10000.0>train.round_trip_cost_bps.to_numpy()).astype(int)
        if len(np.unique(y))<2: raise ValueError(f"fold {fold+1} training labels contain only one class")
        model=make_model(args.seed+fold); model.fit(train.loc[:,FEATURES],y)
        probs=model.predict_proba(test.loc[:,FEATURES])[:,1]; take=probs>=args.probability_threshold
        net=(test.forward_return.to_numpy()-test.round_trip_cost_bps.to_numpy()/10000.0)[take]
        labels=(test.forward_return.to_numpy()*10000.0>test.round_trip_cost_bps.to_numpy()).astype(int)
        trade_proxy=max_drawdown(net)
        reports.append({"fold":fold+1,"train_rows":len(train),"test_rows":len(test),"train_unique_timestamps":int(train.timestamp.nunique()),"test_unique_timestamps":int(test.timestamp.nunique()),"trades":int(take.sum()),"precision":float(np.mean(labels[take])) if take.any() else 0.0,"net_return_sum":float(net.sum()),"mean_net_return":float(net.mean()) if len(net) else 0.0,"profit_factor":profit_factor(net),"trade_sequence_drawdown_proxy":trade_proxy})
        oos.extend(net.tolist()); final_model=model
    trades=np.asarray(oos,dtype=float)
    overall_proxy=max_drawdown(trades)
    report={"segment":args.segment,"dataset_sha256":digest,"rows":len(data),"unique_timestamps":int(data.timestamp.nunique()),"walk_forward_split_unit":"unique_timestamp_buckets","purge_bars_unit":"unique_timestamp_buckets","feature_columns":list(FEATURES),"target_definition":"forward_return > round_trip_cost_bps / 10000","probability_threshold":args.probability_threshold,"folds":reports,"out_of_sample_trades":len(trades),"out_of_sample_net_return_sum":float(trades.sum()),"out_of_sample_mean_net_return":float(trades.mean()) if len(trades) else 0.0,"out_of_sample_profit_factor":profit_factor(trades),"trade_sequence_drawdown_proxy":overall_proxy,"drawdown_warning":"This is a sequential trade-return proxy, not a portfolio equity-curve drawdown. It ignores overlapping positions, capital constraints and portfolio cash flows.","positive_folds":sum(f["net_return_sum"]>0 for f in reports),"promotion_status":"RESEARCH_ONLY","promotion_reasons":[],"execution_enabled":False}
    if len(trades)<args.minimum_trades: report["promotion_reasons"].append("insufficient out-of-sample trades")
    if report["out_of_sample_net_return_sum"]<=0: report["promotion_reasons"].append("non-positive aggregate out-of-sample net return")
    if report["out_of_sample_profit_factor"]<args.minimum_profit_factor: report["promotion_reasons"].append("profit factor below research threshold")
    if report["positive_folds"]<args.minimum_positive_folds: report["promotion_reasons"].append("too few profitable walk-forward folds")
    if overall_proxy < -args.max_drawdown: report["promotion_reasons"].append("trade-sequence drawdown proxy exceeds limit")
    if not report["promotion_reasons"]: report["promotion_status"]="PAPER_REVIEW_REQUIRED"
    args.output.mkdir(parents=True,exist_ok=True); (args.output/"metrics.json").write_text(json.dumps(report,indent=2,allow_nan=False))
    joblib.dump({"model":final_model,"features":list(FEATURES),"segment":args.segment,"dataset_sha256":digest,"status":report["promotion_status"],"execution_enabled":False},args.output/f"{args.segment.lower()}-research.joblib")
    return report

def parser():
    p=argparse.ArgumentParser(description=__doc__); p.add_argument("--csv",type=Path,required=True); p.add_argument("--segment",required=True,choices=SEGMENTS); p.add_argument("--output",type=Path,default=Path("artifacts/research")); p.add_argument("--folds",type=int,default=4); p.add_argument("--initial-train-fraction",type=float,default=0.60); p.add_argument("--purge-bars",type=int,default=1); p.add_argument("--probability-threshold",type=float,default=0.60); p.add_argument("--minimum-trades",type=int,default=100); p.add_argument("--minimum-profit-factor",type=float,default=1.20); p.add_argument("--minimum-positive-folds",type=int,default=3); p.add_argument("--max-drawdown",type=float,default=0.15); p.add_argument("--seed",type=int,default=42); return p
if __name__=="__main__":
    args=parser().parse_args()
    if args.folds<2 or not 0.4<=args.initial_train_fraction<=0.8: raise SystemExit("folds must be >=2 and initial-train-fraction between 0.4 and 0.8")
    if not 0.5<args.probability_threshold<1: raise SystemExit("probability-threshold must be between 0.5 and 1")
    print(json.dumps(evaluate(args),indent=2,allow_nan=False))
