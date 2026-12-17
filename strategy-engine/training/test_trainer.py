import unittest
import numpy as np
from train import max_drawdown, profit_factor


class MetricsTests(unittest.TestCase):
    def test_profit_factor(self):
        self.assertAlmostEqual(profit_factor(np.array([0.02, -0.01, 0.03])), 5.0)

    def test_profit_factor_without_losses(self):
        self.assertEqual(profit_factor(np.array([0.01, 0.02])), 999.0)

    def test_drawdown_is_measured_from_prior_peak(self):
        # A 10% gain followed by a 20% loss creates a 20% peak-to-trough drawdown.
        self.assertAlmostEqual(max_drawdown(np.array([0.10, -0.20])), -0.20, places=8)

    def test_drawdown_empty_series(self):
        self.assertEqual(max_drawdown(np.array([])), 0.0)


if __name__ == "__main__":
    unittest.main()
