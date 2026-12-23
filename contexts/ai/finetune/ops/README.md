# Ops

`.env.example` holds the job settings to run the pipeline on the host against the agora local stack.

The local MinIO/MLflow compose stack was dropped. Tracking and the model registry use the platform
MLflow server: set `MLFLOW_TRACKING_URI` (the fixed sqlite default in `constants/paths.py` is used
only when it is unset).
