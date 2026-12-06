"""Datenmodelle für URL-Kontext und statische Plugin-Metadaten."""

from __future__ import annotations

import logging
from collections.abc import Mapping
from dataclasses import dataclass
from pathlib import Path


@dataclass(frozen=True, slots=True)
class TaskContext:
    """Kontextinformationen, Parameter (mit Mehrfachwerten) und Logger für ein Plugin."""

    protocol: str
    task_name: str
    raw_task_path: str
    raw_url: str
    values: Mapping[str, tuple[str, ...]]
    host_directory: Path
    logger: logging.Logger

    def arg(self, key: str, default: str | None = None) -> str | None:
        """Liefert den letzten Wert eines Parameters (O(1) über kleingeschriebenen Key) oder ``default``."""
        vals = self.args(key)
        return vals[-1] if vals else default

    def args(self, key: str) -> tuple[str, ...]:
        """Liefert alle Werte eines Parameters (z. B. ``?tag=a&tag=b``)."""
        if not isinstance(key, str) or not key.strip():
            raise ValueError("Der Parametername darf nicht leer sein.")

        norm_key = key.lower()
        if norm_key in self.values:
            return self.values[norm_key]

        for existing_key, vals in self.values.items():
            if existing_key.lower() == norm_key:
                return vals
        return ()

    def bool_arg(self, key: str) -> bool:
        """Wertet Flags und boolesche Parameter aus (``""``, ``"1"``, ``"true"``, ``"yes"``)."""
        value = self.arg(key)
        if value is None:
            return False
        if value == "":
            return True
        return value.lower() in ("1", "true", "yes")


@dataclass(frozen=True, slots=True)
class TaskInfo:
    """Metadaten eines statisch per ``ast`` erkannten Plugins."""

    name: str
    path: Path
    description: str | None = None
    error: str | None = None
