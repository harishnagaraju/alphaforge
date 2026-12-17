# Historical dataset contract

Training inputs must be reproducible and traceable to source files. Do not generate synthetic rows or fabricated market prices to satisfy the trainer.

## Common CSV columns

- `timestamp`: feature observation timestamp (ISO-8601 with timezone).
- `exchange_timestamp`: timestamp supplied by the exchange/broker source.
- `segment`: EQUITY, FUTURES or OPTIONS.
- `symbol`, `instrument_id`: stable symbol and exchange/broker instrument identifier.
- `source`: ICICI_BREEZE, NSE_BHAVCOPY or VERIFIED_VENDOR.
- `source_file_sha256`: SHA-256 digest of the immutable source file.
- `forward_return`: realised forward return for the explicitly documented prediction horizon.
- `round_trip_cost_bps`: estimated round-trip charges and conservative execution costs in basis points.
- All columns listed in `training/train.py` FEATURES: point-in-time feature values known at `timestamp`.

## Segment-specific additions

- FUTURES: `expiry_date` is required. Contract identifier, lot size and rollover mapping must be maintained in the source instrument master.
- OPTIONS: `expiry_date`, `option_type` (CE/PE or CALL/PUT), `strike`, `iv_percentile`, `delta` are required. Preserve the full historical option chain and bid/ask/volume/open-interest data in the source store; do not infer historical option premiums from underlying prices.

## Validation

Run:

```bash
PYTHONPATH=strategy-engine/training python strategy-engine/training/validate_data.py --csv /path/to/verified-history.csv --output /path/to/validation.json
```

The validator checks schema, source labels, source-file hashes, timestamps, duplicates and segment-specific contract fields. A passed schema check does not establish that the data is accurate, point-in-time, survivorship-free or suitable for a profitable backtest. Those require separate source reconciliation and research controls.
