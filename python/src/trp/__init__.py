"""Task Runner Protocol (TRP) - Python-Host (zipapp-Edition)."""

from trp.contracts import TaskContext, TaskResult, TrpTask, trp_task

__version__ = "0.1.0"

__all__ = [
    "__version__",
    "TaskContext",
    "TaskResult",
    "TrpTask",
    "trp_task",
]
