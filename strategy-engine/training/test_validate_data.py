import tempfile
import unittest
from pathlib import Path

import pandas as pd

from validate_data import FEATURES, validate


class DatasetValidationTests(unittest.TestCase):
    def valid_row(self):
        row = {
            "timestamp": "2026-01-02T10:00:00+05:30",
            "exchange_timestamp": "2026-01-02T10:00:00+05:30",
            "segment": "EQUITY",
            "symbol": "TEST",
            "instrument_id": "NSE:TEST",
            "source": "NSE_BHAVCOPY",
            "source_file_sha256": "a" * 64,
            "forward_return": 0.07,
            "round_trip_cost_bps": 20,
        }
        row.update({name: 0.1 for name in FEATURES})
        return row

    def run_validation(self, rows):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "data.csv"
            pd.DataFrame(rows).to_csv(path, index=False)
            return validate(path)

    def test_valid_equity_dataset(self):
        report = self.run_validation([self.valid_row()])
        self.assertEqual(report["status"], "VALIDATION_PASSED")
        self.assertEqual(report["segments"]["EQUITY"]["rows"], 1)

    def test_missing_provenance_rejected(self):
        row = self.valid_row()
        del row["source_file_sha256"]
        with self.assertRaisesRegex(ValueError, "missing required columns"):
            self.run_validation([row])

    def test_unknown_source_rejected(self):
        row = self.valid_row()
        row["source"] = "SYNTHETIC"
        with self.assertRaisesRegex(ValueError, "source must be"):
            self.run_validation([row])

    def test_duplicate_instrument_timestamp_rejected(self):
        row = self.valid_row()
        with self.assertRaisesRegex(ValueError, "duplicate"):
            self.run_validation([row, row])


if __name__ == "__main__":
    unittest.main()
