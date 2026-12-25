import logging
import sys
from typing import TYPE_CHECKING

from loguru import logger

from app.core.request_context import get_request_id

if TYPE_CHECKING:
    from loguru import Record

_NOISY_LOGGERS: tuple[str, ...] = (
    "httpx",
    "httpcore",
    "uvicorn.access",
)


class InterceptHandler(logging.Handler):
    def emit(self, record: logging.LogRecord) -> None:
        try:
            level = logger.level(record.levelname).name
        except ValueError:
            level = record.levelno

        frame, depth = logging.currentframe(), 2
        while frame and frame.f_code.co_filename == logging.__file__:
            frame = frame.f_back
            depth += 1

        logger.opt(depth=depth, exception=record.exc_info).log(
            level, record.getMessage()
        )


def _inject_request_id(record: "Record") -> None:
    record["extra"].setdefault("request_id", get_request_id())


_TEXT_FORMAT = (
    "<green>{time:YYYY-MM-DD HH:mm:ss.SSS}</green> "
    "<level>{level: <8}</level> "
    "<cyan>{name}</cyan>:<cyan>{line}</cyan> "
    "[request_id={extra[request_id]}] - <level>{message}</level>"
)
_FIELDS_KEY = "_text_fields"


def _text_format(record: "Record") -> str:
    fields = " ".join(
        f"{key}={value}"
        for key, value in record["extra"].items()
        if key != "request_id" and not key.startswith("_")
    )
    record["extra"][_FIELDS_KEY] = f" {fields}" if fields else ""
    return _TEXT_FORMAT + "{extra[" + _FIELDS_KEY + "]}\n{exception}"


def configure_logging(
    *,
    level: str = "INFO",
    json_mode: bool = False,
    noisy_loggers: tuple[str, ...] = _NOISY_LOGGERS,
    enqueue: bool = False,
) -> None:
    logger.remove()
    logger.configure(patcher=_inject_request_id)

    resolved_level = level.upper()
    if json_mode:
        logger.add(
            sys.stdout,
            level=resolved_level,
            serialize=True,
            enqueue=enqueue,
            backtrace=False,
            diagnose=False,
        )
    else:
        logger.add(
            sys.stdout,
            level=resolved_level,
            format=_text_format,
            enqueue=enqueue,
            backtrace=False,
            diagnose=False,
        )

    logging.root.handlers = [
        handler
        for handler in logging.root.handlers
        if not isinstance(handler, InterceptHandler)
    ]
    logging.root.addHandler(InterceptHandler())
    logging.root.setLevel(logging.NOTSET)

    for name in noisy_loggers:
        logging.getLogger(name).setLevel(logging.WARNING)


log = logger
