"""Task Runner Protocol (TRP) — Idiomatische Python-Edition."""

from trp.errors import (
    InvalidUrlError,
    RegistrationError,
    TaskExecutionError,
    TaskNotFoundError,
    TrpError,
)
from trp.models import TaskContext, TaskInfo

__version__ = "0.1.0"

__all__ = [
    "__version__",
    "InvalidUrlError",
    "RegistrationError",
    "TaskContext",
    "TaskExecutionError",
    "TaskInfo",
    "TaskNotFoundError",
    "TrpError",
]
