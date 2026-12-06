"""Vertragsdefinitionen zwischen TRP-Host und dynamischen Python-Task-Plugins."""

from __future__ import annotations

from collections.abc import Callable, Mapping
from dataclasses import dataclass
from typing import Protocol, TypeVar, runtime_checkable

_T = TypeVar("_T")


@dataclass(frozen=True)
class TaskContext:
    """Kontextinformationen und URL-Parameter für einen ausgeführten Task."""

    protocol: str
    task_name: str
    raw_task_path: str
    raw_url: str
    arguments: Mapping[str, str]
    host_directory: str
    log: Callable[[str], None]

    def get_arg(self, key: str, default: str | None = None) -> str | None:
        """Liefert den Wert eines URL-Parameters (case-insensitive) oder ``default``."""
        if not isinstance(key, str) or not key.strip():
            raise ValueError("Der Parametername darf nicht leer sein.")

        key_lower = key.lower()
        for existing_key, value in self.arguments.items():
            if existing_key.lower() == key_lower:
                return value
        return default

    def get_bool_arg(self, key: str) -> bool:
        """Wertet ein Flag oder boolesches Argument aus (``""``, ``"1"``, ``"true"``, ``"yes"``)."""
        value = self.get_arg(key)
        if value is None:
            return False

        if value == "":
            return True

        return value.lower() in ("1", "true", "yes")


@dataclass(frozen=True)
class TaskResult:
    """Ergebnis eines ausgeführten Tasks."""

    status: int = 0
    message: str | None = None

    @classmethod
    def ok(cls, message: str | None = None) -> TaskResult:
        """Erstellt ein erfolgreiches Ergebnis mit Status ``0``."""
        return cls(0, message)

    @classmethod
    def fail(cls, status: int = 1, message: str | None = None) -> TaskResult:
        """Erstellt ein Fehlerergebnis mit einem Exit-Code ungleich ``0``."""
        return cls(1 if status == 0 else status, message)


@runtime_checkable
class TrpTask(Protocol):
    """Optionales Klassen-Interface für Task-Plugins (alternativ zu ``run(ctx)``)."""

    description: str

    def execute(self, context: TaskContext) -> TaskResult:
        """Führt die Task-Logik mit dem übergebenen Kontext aus."""
        ...


def trp_task(name: str, description: str = "") -> Callable[[_T], _T]:
    """Dekorator zur expliziten Angabe von Task-Name und Beschreibung auf Funktion oder Klasse."""
    if not isinstance(name, str) or not name.strip():
        raise ValueError("Der Task-Name für @trp_task darf nicht leer sein.")

    def decorator(target: _T) -> _T:
        setattr(target, "__trp_task_name__", name.strip())
        setattr(target, "__trp_task_description__", description.strip())
        return target

    return decorator
