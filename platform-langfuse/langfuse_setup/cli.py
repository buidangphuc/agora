import argparse
import json
import sys

import httpx
from langfuse import Langfuse

from langfuse_setup import definitions as d
from langfuse_setup.api import LangfuseApi
from langfuse_setup.assistant_experiment import (
    JUDGE_TIMEOUT,
    TRACE_TIMEOUT,
    is_assistant_dataset,
    parse_dataset,
    run_assistant_experiment,
)
from langfuse_setup.bootstrap import fail, run_bootstrap
from langfuse_setup.errors import StepError
from langfuse_setup.experiment import run_experiment
from langfuse_setup.settings import load_settings
from langfuse_setup.team_ai import LangfuseTraces, team_ai_address, team_ai_caller


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="langfuse_setup")
    sub = parser.add_subparsers(dest="command", required=True)
    sub.add_parser("bootstrap")
    experiment = sub.add_parser("experiment")
    experiment.add_argument("--dataset", default=d.DATASET_NAME)
    experiment.add_argument("--run-name", required=True)
    experiment.add_argument("--trace-timeout", type=float, default=TRACE_TIMEOUT)
    experiment.add_argument("--judge-timeout", type=float, default=JUDGE_TIMEOUT)
    return parser


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    assistant = args.command == "experiment" and is_assistant_dataset(args.dataset)
    try:
        if assistant:
            return _run_assistant(args)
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


def _run_assistant(args: argparse.Namespace) -> int:
    try:
        settings = load_settings()
    except StepError as error:
        raise StepError("langfuse-config", error.detail) from None
    parse_dataset(args.dataset)
    call_assistant = team_ai_caller(team_ai_address())
    api = LangfuseApi(settings.base_url, settings.public_key, settings.secret_key)
    sdk = Langfuse(public_key=settings.public_key, secret_key=settings.secret_key, base_url=settings.base_url)
    try:
        summary = run_assistant_experiment(
            api=api,
            client=sdk,
            call_assistant=call_assistant,
            traces=LangfuseTraces(api),
            dataset=args.dataset,
            run_name=args.run_name,
            trace_timeout=args.trace_timeout,
            judge_timeout=args.judge_timeout,
        )
    except StepError as error:
        if error.summary:
            print(json.dumps(error.summary, ensure_ascii=False))
        raise
    finally:
        sdk.shutdown()
        api.close()
    print(json.dumps(summary, ensure_ascii=False))
    return 0
