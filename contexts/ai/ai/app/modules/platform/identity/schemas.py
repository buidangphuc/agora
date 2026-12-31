from enum import StrEnum

from pydantic import BaseModel


class PrincipalType(StrEnum):
    USER = "user"
    SERVICE = "service"
    ANONYMOUS = "anonymous"


class Principal(BaseModel):
    id: str
    type: PrincipalType = PrincipalType.SERVICE
    scopes: tuple[str, ...] = ()
