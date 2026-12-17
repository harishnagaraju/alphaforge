"""Canonical anonymised ICICI contract-note reconciliation utility."""
import argparse, csv, json
from decimal import Decimal, InvalidOperation
from pathlib import Path

KEYS=("trade_id","trade_date","segment","symbol","side")
COMPONENTS=("brokerage","exchange","sebi","stt","stamp_duty","gst","dp","other_charges")

def _dec(v, field, rowno):
    try: x=Decimal((v or "0").strip())
    except (InvalidOperation, AttributeError): raise ValueError(f"row {rowno}: invalid {field}") from None
    if not x.is_finite(): raise ValueError(f"row {rowno}: non-finite {field}")
    return x

def load_rows(path):
    with open(path,newline="",encoding="utf-8-sig") as f:
        r=csv.DictReader(f); missing=(set(KEYS)|set(COMPONENTS))-set(r.fieldnames or [])
        if missing: raise ValueError(f"{path}: missing columns {sorted(missing)}")
        out={}
        for n,row in enumerate(r,2):
            key=tuple((row.get(k) or "").strip() for k in KEYS)
            if not all(key): raise ValueError(f"{path}: row {n}: blank key")
            if key in out: raise ValueError(f"{path}: row {n}: duplicate trade key")
            out[key]={c:_dec(row.get(c,"0"),c,n) for c in COMPONENTS}
    return out

def reconcile(actual_csv, estimate_csv, tolerance=Decimal("0.01")):
    if not isinstance(tolerance,Decimal) or not tolerance.is_finite() or tolerance<0:
        raise ValueError("tolerance must be finite and non-negative")
    actual,estimate=load_rows(actual_csv),load_rows(estimate_csv)
    matched=sorted(set(actual)&set(estimate)); only_a=sorted(set(actual)-set(estimate)); only_e=sorted(set(estimate)-set(actual))
    totals={c:Decimal("0.00") for c in COMPONENTS}; rows=[]
    for key in matched:
        variances={c:actual[key][c]-estimate[key][c] for c in COMPONENTS}
        for c,v in variances.items(): totals[c]+=v
        at=sum(actual[key].values(),Decimal("0")); et=sum(estimate[key].values(),Decimal("0")); delta=at-et
        rows.append({"key":dict(zip(KEYS,key)),"actual_total":str(at),"estimated_total":str(et),
                     "total_variance":str(delta),"within_tolerance":abs(delta)<=tolerance,
                     "component_variances":{c:str(v.quantize(Decimal("0.01"))) for c,v in variances.items()}})
    passed=not only_a and not only_e and all(r["within_tolerance"] for r in rows)
    return {"status":"RECONCILED_WITHIN_TOLERANCE" if passed else "VARIANCE_REVIEW_REQUIRED",
            "tolerance":str(tolerance),"matched_count":len(matched),
            "unmatched_actual_count":len(only_a),"unmatched_estimate_count":len(only_e),
            "unmatched_actual_keys":[dict(zip(KEYS,k)) for k in only_a],
            "unmatched_estimate_keys":[dict(zip(KEYS,k)) for k in only_e],
            "component_variance_totals":{c:str(v.quantize(Decimal("0.01"))) for c,v in totals.items()},"rows":rows,
            "calibration_note":"Agreement only validates the supplied rows; rates require actual contract notes from the active account plan."}

def main():
    p=argparse.ArgumentParser(description=__doc__); p.add_argument("--actual",required=True); p.add_argument("--estimates",required=True)
    p.add_argument("--tolerance",default="0.01"); p.add_argument("--output",default="-"); a=p.parse_args()
    report=reconcile(a.actual,a.estimates,Decimal(a.tolerance)); rendered=json.dumps(report,indent=2)
    if a.output=="-": print(rendered)
    else: Path(a.output).write_text(rendered+"\n",encoding="utf-8")
    return 0 if report["status"]=="RECONCILED_WITHIN_TOLERANCE" else 2
if __name__=="__main__": raise SystemExit(main())
