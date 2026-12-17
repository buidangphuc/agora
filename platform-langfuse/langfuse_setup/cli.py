import argparse
import json
import sys

import httpx
from langfuse import Langfuse

from langfuse_setup import definitions as d
from langfuse_setup.api import LangfuseApi
from langfuse_setup.bootstrap import fail, run_bootstrap
from langfuse_setup.errors import StepError
from langfuse_setup.experiment import run_experiment
from langfuse_setup.settings import load_settings


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="langfuse_setup")
    sub = parser.add_subparsers(dest="command", required=True)
    sub.add_parser("bootstrap")
    experiment = sub.add_parser("experiment")
    experiment.add_argument("--dataset", default=d.DATASET_NAME)
    experiment.add_argument("--run-name", required=True)
    return parser


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    try:
        settings = load_settings(need_gateway=args.command == "experiment")
        api = LangfuseApi(settings.base_url, settings.public_key, settings.secret_key)
        try:
            if args.command == "bootstrap":
                run_bootstrap(api, settings)
                return 0
            if args.dataset != d.DATASET_NAME:
                raise StepError("dataset", f"only dataset {d.DATASET_NAME!r} is supported")
            sdk = Langfuse(
                public_key=settings.public_key, secret_key=settings.secret_key, base_url=settings.base_url
            )
            try:
                with httpx.Client(base_url=settings.gateway_url, timeout=30) as gateway:
                    summary = run_experiment(api, sdk, gateway, args.run_name)
            finally:
                sdk.shutdown()
            print(json.dumps(summary, ensure_ascii=False))
            return 0
        finally:
            api.close()
    except StepError as error:
        return fail(error) if args.command == "bootstrap" else _fail_experiment(error)


def _fail_experiment(error: StepError) -> int:
    print(f"experiment failed at step '{error.step}': {error.detail}", file=sys.stderr)
    return 1
