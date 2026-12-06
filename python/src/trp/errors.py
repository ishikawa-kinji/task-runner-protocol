"""Zentrale EAFP-Exception-Hierarchie für TRP."""

from __future__ import annotations


class TrpError(Exception):
    """Basisfehler für alle domänenspezifischen TRP-Fehler inklusive Exit-Code."""

    def __init__(self, message: str, *, exit_code: int = 1) -> None:
        super().__init__(message)
        self.exit_code = 1 if exit_code == 0 else exit_code


class InvalidUrlError(TrpError):
    """Wird bei ungültigen ``trp://``-URLs, Dekodierungsfehlern oder Path Traversal ausgelöst."""


class TaskNotFoundError(TrpError):
    """Wird ausgelöst, wenn keine passende ``task.<name>.py`` gefunden wurde."""


class TaskExecutionError(TrpError):
    """Wird bei Fehlern während des Ladens oder Ausführens eines Plugins ausgelöst."""


class RegistrationError(TrpError):
    """Wird bei fehlgeschlagenen Registry-Operationen (z. B. fehlende Adminrechte) ausgelöst."""
