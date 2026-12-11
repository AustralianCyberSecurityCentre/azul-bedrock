"""Models for dispatcher status responses."""

from pydantic import BaseModel


class DispatcherStatusEvent(BaseModel):
    """Dispatcher status event."""

    type: str
    reason: str | None = None
    message: str | None = None


class DispatcherStatusResponse(BaseModel):
    """Dispatcher status responses."""

    statuses: list[DispatcherStatusEvent]
