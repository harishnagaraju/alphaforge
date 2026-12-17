import unittest
import numpy as np
import pandas as pd
from train import max_drawdown, profit_factor, make_walk_forward_splits


class MetricsTests(unittest.TestCase):
    def test_profit_factor(self):
        self.assertAlmostEqual(profit_factor(np.array([0.02, -0.01, 0.03])), 5.0)

    def test_profit_factor_without_losses(self):
        self.assertEqual(profit_factor(np.array([0.01, 0.02])), 999.0)

    def test_drawdown_is_measured_from_prior_peak(self):
        self.assertAlmostEqual(max_drawdown(np.array([0.10, -0.20])), -0.20, places=8)

    def test_drawdown_empty_series(self):
        self.assertEqual(max_drawdown(np.array([])), 0.0)

    def test_split_keeps_same_timestamp_symbols_together(self):
        times=pd.date_range("2025-01-01",periods=30,freq="D",tz="UTC")
        rows=[{"timestamp":t,"symbol":s} for t in times for s in ("AAA","BBB","CCC")]
        data=pd.DataFrame(rows)
        splits=make_walk_forward_splits(data,folds=3,initial_train_fraction=0.5,purge_bars=1)
        for train_idx,test_idx in splits:
            train_times=set(data.iloc[train_idx].timestamp)
            test_times=set(data.iloc[test_idx].timestamp)
            self.assertFalse(train_times & test_times)
            self.assertEqual(len(train_idx)%3,0)
            self.assertEqual(len(test_idx)%3,0)

    def test_purge_removes_complete_timestamp_bucket(self):
        times=pd.date_range("2025-01-01",periods=20,freq="D",tz="UTC")
        data=pd.DataFrame([{"timestamp":t,"symbol":s} for t in times for s in ("AAA","BBB")])
        (train_idx,test_idx)=make_walk_forward_splits(data,folds=2,initial_train_fraction=0.5,purge_bars=1)[0]
        last_train=data.iloc[train_idx].timestamp.max()
        first_test=data.iloc[test_idx].timestamp.min()
        self.assertEqual((first_test-last_train).days,2)

    def test_negative_purge_rejected(self):
        data=pd.DataFrame({"timestamp":pd.date_range("2025-01-01",periods=10,tz="UTC")})
        with self.assertRaises(ValueError):
            make_walk_forward_splits(data,2,0.5,-1)


if __name__ == "__main__":
    unittest.main()
