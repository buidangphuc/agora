class StepError(Exception):
    def __init__(self, step: str, detail: str, status: int | None = None, summary: dict | None = None):
        super().__init__(f"{step}: {detail}")
        self.step = step
        self.detail = detail
        self.status = status
        self.summary = summary
