"""Messaging settings: the identity.events consumer that erases users."""

from __future__ import annotations

from pydantic import BaseModel, Field


class MessagingSettingsMixin(BaseModel):
    KAFKA_BROKERS: str = "localhost:9092"  # comma-separated bootstrap servers
    ERASURE_TOPIC: str = Field(default="identity.events", min_length=1)
    ERASURE_GROUP: str = Field(default="ai.user-erasure", min_length=1)
    ERASURE_DLQ_TOPIC: str = Field(default="identity.events.ai.dlq", min_length=1)
