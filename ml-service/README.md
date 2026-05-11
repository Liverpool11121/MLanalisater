# ML Service

Python FastAPI service responsible for:

- receiving normalized property payloads
- returning `p10`, `p50`, `p90`
- returning factors and summary
- exposing stable model and feature schema versions

The current implementation uses a deterministic stub predictor behind the final API contract.

