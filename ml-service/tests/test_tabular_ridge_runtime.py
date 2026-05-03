from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from app.model_registry.registry import ModelMetadata
from app.services.model_runtime import build_runtime


class TabularRidgeRuntimeTests(unittest.TestCase):
    def test_runtime_loads_tabular_artifact_and_predicts_interval(self) -> None:
        artifact = Path(__file__).resolve().parents[1] / "artifacts" / "tabular_ridge_residential_v1.json"
        if not artifact.exists():
            self.skipTest("tabular ridge artifact is not generated")
        metadata = ModelMetadata(
            model_name="tabular_ridge_residential_v1",
            model_version="test",
            feature_schema_version="v2",
            artifact_path=str(artifact),
        )
        runtime = build_runtime(metadata)
        result = runtime.predict(
            "residential",
            {
                "property_type": "apartment",
                "area_total": 42.5,
                "rooms": 2,
                "floor": 7,
                "floors_total": 16,
                "latitude": 59.98,
                "longitude": 30.25,
                "condition": "good",
            },
            metadata,
        )
        self.assertEqual(result.loaded_backend, "tabular_ridge")
        self.assertLessEqual(result.prediction["p10"], result.prediction["p50"])
        self.assertLessEqual(result.prediction["p50"], result.prediction["p90"])
        self.assertGreater(result.prediction["p50"], 1_000_000)


if __name__ == "__main__":
    unittest.main()
