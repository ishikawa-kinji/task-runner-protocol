"""Verwaltung der Windows-Registry-Registrierung für ``trp://`` (HKCU / HKCR)."""

from __future__ import annotations

import ctypes
import shutil
import sys
from dataclasses import dataclass
from pathlib import Path

from trp.protocol import DEFAULT_PROTOCOL

if sys.platform == "win32":
    import winreg
else:  # pragma: no cover - nur für statische Typprüfung außerhalb von Windows
    winreg = None  # type: ignore[assignment]

PROTOCOL_NAME = DEFAULT_PROTOCOL
_USER_PROTOCOL_SUBKEY = rf"Software\Classes\{PROTOCOL_NAME}"
_USER_COMMAND_SUBKEY = rf"{_USER_PROTOCOL_SUBKEY}\shell\open\command"
_MACHINE_COMMAND_SUBKEY = rf"SOFTWARE\Classes\{PROTOCOL_NAME}\shell\open\command"
_CLASSES_ROOT_COMMAND_SUBKEY = rf"{PROTOCOL_NAME}\shell\open\command"


@dataclass(frozen=True)
class RegistrationResult:
    """Ergebnis einer ``register``- oder ``unregister``-Aktion."""

    success: bool
    message: str
    command: str | None = None


@dataclass(frozen=True)
class RegistrationStatus:
    """Aktuelle Registry-Einträge für Benutzer (HKCU) und System (HKLM)."""

    user_command: str | None
    machine_command: str | None


def resolve_pythonw_executable(python_exe: str | Path | None = None) -> Path:
    """Ermittelt ``pythonw.exe`` passend zum aktuellen Interpreter (vermeidet Konsolen-Flash beim Browser-Start)."""
    candidate = Path(python_exe) if python_exe is not None else Path(sys.executable)
    try:
        resolved = candidate.resolve()
    except OSError:
        resolved = candidate

    if resolved.name.lower() == "pythonw.exe":
        return resolved

    sibling = resolved.with_name("pythonw.exe")
    if sibling.is_file():
        return sibling

    pyw = shutil.which("pyw")
    if pyw:
        return Path(pyw)

    return resolved


def format_execution_command(
    app_path: str | Path,
    pythonw_path: str | Path | None = None,
) -> str:
    """Formatiert den Windows-Shell-Befehl ``"<pythonw.exe>" "<trp.pyzw>" "%1"``."""
    app_str = str(app_path).strip()
    if not app_str:
        raise ValueError("Der Anwendungspfad darf nicht leer sein.")

    launcher = resolve_pythonw_executable() if pythonw_path is None else str(pythonw_path).strip()
    if not str(launcher).strip():
        raise ValueError("Der Pfad zu pythonw.exe darf nicht leer sein.")

    return f'"{launcher}" "{app_str}" "%1"'


def is_administrator() -> bool:
    """Prüft, ob der aktuelle Prozess mit Administratorrechten läuft."""
    if sys.platform != "win32":
        return False

    try:
        return bool(ctypes.windll.shell32.IsUserAnAdmin())
    except OSError:
        return False


def _delete_key_tree(root: int, subkey: str) -> None:
    if winreg is None:
        return

    with winreg.OpenKey(root, subkey, 0, winreg.KEY_READ | winreg.KEY_WRITE) as key:
        subkey_count, _, _ = winreg.QueryInfoKey(key)
        child_names = [winreg.EnumKey(key, index) for index in range(subkey_count)]

    for child in child_names:
        _delete_key_tree(root, f"{subkey}\\{child}")

    winreg.DeleteKey(root, subkey)


def _key_exists(root: int, subkey: str) -> bool:
    if winreg is None:
        return False

    try:
        with winreg.OpenKey(root, subkey, 0, winreg.KEY_READ):
            return True
    except FileNotFoundError:
        return False
    except OSError:
        return False


def register_protocol(
    system_wide: bool,
    app_path: str | Path,
    pythonw_override: str | Path | None = None,
) -> RegistrationResult:
    """Registriert ``trp://`` in HKCU (Standard) oder HKCR (``--system``)."""
    if winreg is None:
        return RegistrationResult(False, "Registry-Registrierung wird nur unter Windows unterstützt.")

    try:
        command = format_execution_command(app_path, pythonw_override)
    except ValueError as exc:
        return RegistrationResult(False, str(exc))

    if system_wide:
        if not is_administrator():
            return RegistrationResult(
                False,
                "Für die systemweite Registrierung (HKEY_CLASSES_ROOT) sind Administratorrechte erforderlich. "
                "Starten Sie das Terminal als Administrator oder verwenden Sie 'trp register' ohne '--system'.",
                command,
            )

        try:
            with winreg.CreateKeyEx(winreg.HKEY_CLASSES_ROOT, PROTOCOL_NAME, 0, winreg.KEY_WRITE) as proto_key:
                winreg.SetValueEx(proto_key, "", 0, winreg.REG_SZ, f"URL:{PROTOCOL_NAME} Protocol")
                winreg.SetValueEx(proto_key, "URL Protocol", 0, winreg.REG_SZ, "")

            with winreg.CreateKeyEx(
                winreg.HKEY_CLASSES_ROOT,
                _CLASSES_ROOT_COMMAND_SUBKEY,
                0,
                winreg.KEY_WRITE,
            ) as cmd_key:
                winreg.SetValueEx(cmd_key, "", 0, winreg.REG_SZ, command)

            return RegistrationResult(
                True,
                f"Protokoll '{PROTOCOL_NAME}://' systemweit in HKEY_CLASSES_ROOT\\{PROTOCOL_NAME} registriert.\n"
                f"Befehl: {command}",
                command,
            )
        except OSError as exc:
            return RegistrationResult(False, f"Fehler bei der systemweiten Registrierung: {exc}", command)

    try:
        with winreg.CreateKeyEx(winreg.HKEY_CURRENT_USER, _USER_PROTOCOL_SUBKEY, 0, winreg.KEY_WRITE) as proto_key:
            winreg.SetValueEx(proto_key, "", 0, winreg.REG_SZ, f"URL:{PROTOCOL_NAME} Protocol")
            winreg.SetValueEx(proto_key, "URL Protocol", 0, winreg.REG_SZ, "")

        with winreg.CreateKeyEx(winreg.HKEY_CURRENT_USER, _USER_COMMAND_SUBKEY, 0, winreg.KEY_WRITE) as cmd_key:
            winreg.SetValueEx(cmd_key, "", 0, winreg.REG_SZ, command)

        return RegistrationResult(
            True,
            f"Protokoll '{PROTOCOL_NAME}://' für den aktuellen Benutzer in "
            f"HKEY_CURRENT_USER\\{_USER_PROTOCOL_SUBKEY} registriert.\n"
            f"Befehl: {command}",
            command,
        )
    except OSError as exc:
        return RegistrationResult(False, f"Fehler bei der Benutzer-Registrierung: {exc}", command)


def unregister_protocol(system_wide: bool) -> RegistrationResult:
    """Entfernt die ``trp://``-Registrierung aus HKCU oder HKCR."""
    if winreg is None:
        return RegistrationResult(False, "Registry-Registrierung wird nur unter Windows unterstützt.")

    if system_wide:
        if not is_administrator():
            return RegistrationResult(
                False,
                "Für das Entfernen der systemweiten Registrierung (HKEY_CLASSES_ROOT) sind Administratorrechte erforderlich.",
            )

        try:
            if not _key_exists(winreg.HKEY_CLASSES_ROOT, PROTOCOL_NAME):
                return RegistrationResult(
                    True,
                    f"Kein systemweiter Eintrag unter HKEY_CLASSES_ROOT\\{PROTOCOL_NAME} vorhanden.",
                )

            _delete_key_tree(winreg.HKEY_CLASSES_ROOT, PROTOCOL_NAME)
            return RegistrationResult(
                True,
                f"Systemweite Registrierung HKEY_CLASSES_ROOT\\{PROTOCOL_NAME} entfernt.",
            )
        except OSError as exc:
            return RegistrationResult(False, f"Fehler beim Entfernen der systemweiten Registrierung: {exc}")

    try:
        if not _key_exists(winreg.HKEY_CURRENT_USER, _USER_PROTOCOL_SUBKEY):
            return RegistrationResult(
                True,
                f"Kein Benutzereintrag unter HKEY_CURRENT_USER\\{_USER_PROTOCOL_SUBKEY} vorhanden.",
            )

        _delete_key_tree(winreg.HKEY_CURRENT_USER, _USER_PROTOCOL_SUBKEY)
        return RegistrationResult(
            True,
            f"Benutzer-Registrierung HKEY_CURRENT_USER\\{_USER_PROTOCOL_SUBKEY} entfernt.",
        )
    except OSError as exc:
        return RegistrationResult(False, f"Fehler beim Entfernen der Benutzer-Registrierung: {exc}")


def _read_command_value(root: int, subkey: str) -> str | None:
    if winreg is None:
        return None

    try:
        with winreg.OpenKey(root, subkey, 0, winreg.KEY_READ) as key:
            value, _ = winreg.QueryValueEx(key, "")
            return value if isinstance(value, str) else None
    except OSError:
        return None


def get_registration_status() -> RegistrationStatus:
    """Liest den aktuellen Registrierungsstatus getrennt für HKCU und HKLM aus."""
    if winreg is None:
        return RegistrationStatus(None, None)

    return RegistrationStatus(
        user_command=_read_command_value(winreg.HKEY_CURRENT_USER, _USER_COMMAND_SUBKEY),
        machine_command=_read_command_value(winreg.HKEY_LOCAL_MACHINE, _MACHINE_COMMAND_SUBKEY),
    )
