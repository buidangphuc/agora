"""Calendar days in Vietnam, the days that the reports of the platform count in."""

from __future__ import annotations

from datetime import date, datetime, timedelta
from zoneinfo import ZoneInfo

VIETNAM = ZoneInfo("Asia/Ho_Chi_Minh")


def vietnam_today() -> date:
    return datetime.now(VIETNAM).date()


def vietnam_monday(moment: datetime) -> datetime:
    day = moment.astimezone(VIETNAM).replace(hour=0, minute=0, second=0, microsecond=0)
    return day - timedelta(days=day.weekday())
