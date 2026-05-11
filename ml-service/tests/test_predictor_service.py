from __future__ import annotations

import unittest

from app.schemas.predict import PredictRequest
from app.services.predictor import PredictorService


class PredictorServiceTests(unittest.TestCase):
    def test_predict_uses_comparables_engine(self) -> None:
        service = PredictorService()
        payload = PredictRequest.parse_obj(
            {
                "contract_version": "1.0",
                "valuation_type": "residential",
                "property": {
                    "property_type": "apartment",
                    "district": "Primorsky",
                    "area_total": 42.5,
                    "rooms": 2,
                    "floor": 7,
                    "floors_total": 16,
                    "condition": "renovated",
                    "listing_price": 8450000,
                },
                "context": {"source": "manual"},
                "candidate_pool": [
                    {
                        "listing_id": "res_1",
                        "valuation_type": "residential",
                        "source_name": "avito",
                        "property_type": "apartment",
                        "district": "Primorsky",
                        "area_total": 41.0,
                        "rooms": 2,
                        "floor": 6,
                        "floors_total": 16,
                        "condition": "renovated",
                        "listing_price": 8300000,
                        "observed_at": "2026-03-01T12:00:00Z",
                    },
                    {
                        "listing_id": "res_2",
                        "valuation_type": "residential",
                        "source_name": "cian",
                        "property_type": "apartment",
                        "district": "Primorsky",
                        "area_total": 43.0,
                        "rooms": 2,
                        "floor": 8,
                        "floors_total": 16,
                        "condition": "good",
                        "listing_price": 8500000,
                        "observed_at": "2026-03-02T12:00:00Z",
                    },
                    {
                        "listing_id": "res_3",
                        "valuation_type": "residential",
                        "source_name": "avito",
                        "property_type": "apartment",
                        "district": "Primorsky",
                        "area_total": 40.0,
                        "rooms": 2,
                        "floor": 5,
                        "floors_total": 14,
                        "condition": "good",
                        "listing_price": 8100000,
                        "observed_at": "2026-03-03T12:00:00Z",
                    },
                ],
            }
        )

        response = service.predict(payload)
        self.assertEqual(response.valuation_method, "comparables_engine_v1")
        self.assertEqual(response.model_id, "comparables_v1")
        self.assertGreater(response.p50, 0)
        self.assertGreaterEqual(len(response.comparables), 3)
        self.assertEqual(response.model_name, "comparables_engine_v1")

    def test_lists_default_model(self) -> None:
        service = PredictorService()
        models = service.list_models()
        self.assertTrue(any(model.model_id == "comparables_v1" for model in models))


if __name__ == "__main__":
    unittest.main()
