from __future__ import annotations

from typing import Literal

from langfuse.langchain import CallbackHandler

from app.modules.ai.llm.trace_mask import mask_trace_content


class MaskedCallbackHandler(CallbackHandler):
    def _get_error_level_and_status_message(
        self, error: BaseException
    ) -> tuple[Literal["DEFAULT", "ERROR"], str]:
        level, message = super()._get_error_level_and_status_message(error)
        return level, str(mask_trace_content(data=message))
