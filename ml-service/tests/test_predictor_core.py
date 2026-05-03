import unittest

from app.services.comparables_engine import predict_from_candidates


class ComparablesEngineTests(unittest.TestCase):
    def test_residential_prediction_has_ordered_interval(self) -> None:
        response = predict_from_candidates(
            valuation_type="residential",
            property_data={
                "area_total": 42.5,
                "district": "Primorsky",
                "condition": "renovated",
                "rooms": 2,
                "property_type": "apartment",
            },
            candidate_pool=[
                {
                    "listing_id": "a",
                    "valuation_type": "residential",
                    "source_name": "avito",
                    "property_type": "apartment",
                    "district": "Primorsky",
                    "area_total": 41.5,
                    "rooms": 2,
                    "floor": 6,
                    "condition": "renovated",
                    "listing_price": 8300000,
                },
                {
                    "listing_id": "b",
                    "valuation_type": "residential",
                    "source_name": "cian",
                    "property_type": "apartment",
                    "district": "Primorsky",
                    "area_total": 42.0,
                    "rooms": 2,
                    "floor": 7,
                    "condition": "good",
                    "listing_price": 8450000,
                },
                {
                    "listing_id": "c",
                    "valuation_type": "residential",
                    "source_name": "avito",
                    "property_type": "apartment",
                    "district": "Primorsky",
                    "area_total": 43.5,
                    "rooms": 2,
                    "floor": 8,
                    "condition": "renovated",
                    "listing_price": 8650000,
                },
            ],
            model_name="comparables_residential_v1",
            model_version="2026-03-27",
            feature_schema_version="v1",
        )

        self.assertLess(response["p10"], response["p50"])
        self.assertLess(response["p50"], response["p90"])
        self.assertEqual(response["valuation_method"], "comparables_engine_v1")

    def test_commercial_prediction_contains_comparables(self) -> None:
        response = predict_from_candidates(
            valuation_type="commercial",
            property_data={
                "area_total": 65,
                "district": "Central",
                "commercial_subtype": "retail",
                "floor": 1,
            },
            candidate_pool=[
                {
                    "listing_id": "a",
                    "valuation_type": "commercial",
                    "source_name": "avito",
                    "commercial_subtype": "retail",
                    "district": "Central",
                    "area_total": 63.0,
                    "floor": 1,
                    "condition": "shell_and_core",
                    "listing_price": 12800000,
                },
                {
                    "listing_id": "b",
                    "valuation_type": "commercial",
                    "source_name": "cian",
                    "commercial_subtype": "retail",
                    "district": "Central",
                    "area_total": 67.0,
                    "floor": 1,
                    "condition": "fitted_out",
                    "listing_price": 13400000,
                },
                {
                    "listing_id": "c",
                    "valuation_type": "commercial",
                    "source_name": "avito",
                    "commercial_subtype": "retail",
                    "district": "Central",
                    "area_total": 70.0,
                    "floor": 2,
                    "condition": "fitted_out",
                    "listing_price": 13900000,
                },
            ],
            model_name="comparables_commercial_v1",
            model_version="2026-03-27",
            feature_schema_version="v1",
        )

        self.assertGreaterEqual(len(response["comparables"]), 3)
        factor_names = {factor["name"] for factor in response["factors"]}
        self.assertIn("commercial_subtype", factor_names)

    def test_too_small_candidate_pool_raises_explicit_error(self) -> None:
        with self.assertRaisesRegex(ValueError, "too small"):
            predict_from_candidates(
                valuation_type="residential",
                property_data={"area_total": 42.5, "property_type": "apartment", "rooms": 2},
                candidate_pool=[
                    {
                        "listing_id": "a",
                        "valuation_type": "residential",
                        "source_name": "avito",
                        "property_type": "apartment",
                        "area_total": 41.5,
                        "rooms": 2,
                        "listing_price": 8300000,
                    }
                ],
                model_name="comparables_residential_v1",
                model_version="2026-03-27",
                feature_schema_version="v1",
            )


if __name__ == "__main__":
    unittest.main()
