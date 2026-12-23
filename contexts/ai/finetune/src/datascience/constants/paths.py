"""Fixed artifact paths + MLflow URI — convention, not user-tweakable.

Everything is absolute (derived from the project root), so the pipeline behaves
identically no matter which directory you launch it from.
"""

import os
from pathlib import Path

# .../src/datascience/constants/paths.py -> parents[3] = repo root
PROJECT_ROOT = Path(__file__).resolve().parents[3]

CONFIG_DIR = PROJECT_ROOT / "config"
PARAMS_FILE = CONFIG_DIR / "params.yaml"            # base experiment config (train + tuning)
EXPERIMENTS_FILE = CONFIG_DIR / "experiments.yaml"  # the tuning loop: named variants
HARDWARE_FILE = CONFIG_DIR / "hardware.yaml"        # train/infer GPU targets (perf binding)
PERF_FILE = CONFIG_DIR / "perf.yaml"                # perf sweep grids / objectives / constraints

ARTIFACTS = PROJECT_ROOT / "artifacts"
DATA_DIR = ARTIFACTS / "data_ingestion"
RAW_DATA = DATA_DIR / "data.jsonl"
VALID_DIR = ARTIFACTS / "data_validation"
STATUS_FILE = VALID_DIR / "status.txt"
SPLIT_DIR = ARTIFACTS / "data_transformation"
TRAIN_FILE = SPLIT_DIR / "train.jsonl"
VAL_FILE = SPLIT_DIR / "val.jsonl"
TEST_FILE = SPLIT_DIR / "test.jsonl"
LABEL_MAP = SPLIT_DIR / "label_map.json"      # label names, derived from TRAIN
DATA_VERSION = SPLIT_DIR / "data_version.json"   # content hash + row count -> lineage
TRAINER_DIR = ARTIFACTS / "model_trainer"
MODEL_DIR = TRAINER_DIR / "model"
CKPT_DIR = TRAINER_DIR / "checkpoints"
TRAIN_STATS = TRAINER_DIR / "train_stats.json"   # samples/s + peak memory of the last train run
EVAL_DIR = ARTIFACTS / "model_evaluation"
METRICS_FILE = EVAL_DIR / "metrics.json"
SWEEP_FILE = EVAL_DIR / "threshold_sweep.json"   # per-threshold P/R/F1 on VAL (the sweep curve)
RUN_STATUS = ARTIFACTS / "run_status.json"
LOG_DIR = PROJECT_ROOT / "logs"

# Tuning loop (Layer 2): one subdir per variant (model + metrics + config snapshot)
TUNE_DIR = ARTIFACTS / "tune_runs"
TUNE_RESULTS = TUNE_DIR / "results.json"       # ranked summary the `promote` command reads
DAPT_DIR = ARTIFACTS / "dapt"                  # R4 domain-adapted backbone

# Perf platform: tuned results bound to hardware -> <PERF_DIR>/<role>/<hw_id>/<workload>.json
PERF_DIR = ARTIFACTS / "perf"

# Tracking + registry: the platform MLflow server from MLFLOW_TRACKING_URI; absolute local sqlite when unset.
MLFLOW_URI = os.environ.get("MLFLOW_TRACKING_URI") or f"sqlite:///{PROJECT_ROOT / 'mlflow.db'}"


def ensure_dirs() -> None:
    for d in (DATA_DIR, VALID_DIR, SPLIT_DIR, TRAINER_DIR, CKPT_DIR, EVAL_DIR, LOG_DIR, TUNE_DIR):
        d.mkdir(parents=True, exist_ok=True)
