import unittest
import numpy as np
from train import max_drawdown, profit_factor


class MetricsTests(unittest.TestCase):
    def test_profit_factor(self):
        self.assertAlmostEqual(profit_factor(np.array([0.02, -0.01, 0.03])), 5.0)

    def test_profit_factor_without_losses(self):
        self.assertTrue(np.isinf(profit_factor(np.array([0.01, 0.02]))))

    def test_drawdown(self):
        self.assertAlmostEqual(max_drawdown(np.array([0.10, -0.20])), -0.12, places=8)


if __name__ == "__main__":
    unittest.main()
