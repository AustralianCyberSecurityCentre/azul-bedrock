"""Models for dispatcher status responses."""

from pydantic import BaseModel


class DispatcherStatusEvent(BaseModel):
    type: str
    reason: str | None = None
    message: str | None = None


class DispatcherStatusResponse(BaseModel):
    statuses: list[DispatcherStatusEvent]