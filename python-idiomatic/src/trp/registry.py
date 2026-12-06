"""Windows-Registry-Verwaltung für ``trp://`` mit Exceptions statt Result-Objekten."""

from __future__ import annotations

import ctypes
import shutil
import sys
from dataclasses import dataclass
from pathlib import Path

from trp.errors import RegistrationError
from trp.protocol import DEFAULT_PROTOCOL

if sys.platform == "win32":
    import winreg
else:  # pragma: no cover
    winreg = None  # type: ignore[assignment]

PROTOCOL_NAME = DEFAULT_PROTOCOL
_USER_PROTOCOL_SUBKEY = rf"Software\Classes\{PROTOCOL_NAME}"
_USER_COMMAND_SUBKEY = rf"{_USER_PROTOCOL_SUBKEY}\shell\open\command"
_MACHINE_COMMAND_SUBKEY = rf"SOFTWARE\Classes\{PROTOCOL_NAME}\shell\open\command"
_CLASSES_ROOT_COMMAND_SUBKEY = rf"{PROTOCOL_NAME}\shell\open\command"


@dataclass(frozen=True, slots=True)
class RegistrationStatus:
    """Aktuelle Registry-Einträge für Benutzer (HKCU) und System (HKLM)."""

    user_command: str | None
    machine_command: str | None


def resolve_pythonw_executable(python_exe: str | Path | None = None) -> Path:
    """Ermittelt ``pythonw.exe`` passend zum aktiven Interpreter."""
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
    return Path(pyw) if pyw else resolved


def format_execution_command(app_path: str | Path, pythonw_path: str | Path | None = None) -> str:
    """Formatiert ``"<pythonw.exe>" "<trp.pyzw>" "%1"``."""
    app_str = str(app_path).strip()
    if not app_str:
        raise ValueError("Der Anwendungspfad darf nicht leer sein.")

    launcher = resolve_pythonw_executable() if pythonw_path is None else str(pythonw_path).strip()
    if not str(launcher).strip():
        raise ValueError("Der Pfad zu pythonw.exe darf nicht leer sein.")

    return f'"{launcher}" "{app_str}" "%1"'


def is_administrator() -> bool:
    """Prüft, ob der aktuelle Prozess erhöhte Rechte besitzt."""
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
        children = [winreg.EnumKey(key, idx) for idx in range(subkey_count)]

    for child in children:
        _delete_key_tree(root, f"{subkey}\\{child}")

    winreg.DeleteKey(root, subkey)


def _key_exists(root: int, subkey: str) -> bool:
    if winreg is None:
        return False
    try:
        with winreg.OpenKey(root, subkey, 0, winreg.KEY_READ):
            return True
    except OSError:
        return False


def register_protocol(
    system_wide: bool,
    app_path: str | Path,
    pythonw_override: str | Path | None = None,
) -> str:
    """Registriert ``trp://`` in HKCU oder HKCR und wirft bei Fehlern ``RegistrationError``."""
    if winreg is None:
        raise RegistrationError("Registry-Registrierung wird nur unter Windows unterstützt.")

    try:
        command = format_execution_command(app_path, pythonw_override)
    except ValueError as exc:
        raise RegistrationError(str(exc)) from exc

    if system_wide:
        if not is_administrator():
            raise RegistrationError(
                "Für die systemweite Registrierung (HKEY_CLASSES_ROOT) sind Administratorrechte erforderlich. "
                "Starten Sie das Terminal als Administrator oder verwenden Sie 'trp register' ohne '--system'."
            )
        root, proto_key, cmd_key = winreg.HKEY_CLASSES_ROOT, PROTOCOL_NAME, _CLASSES_ROOT_COMMAND_SUBKEY
        scope_text = f"systemweit in HKEY_CLASSES_ROOT\\{PROTOCOL_NAME}"
    else:
        root, proto_key, cmd_key = winreg.HKEY_CURRENT_USER, _USER_PROTOCOL_SUBKEY, _USER_COMMAND_SUBKEY
        scope_text = f"für den aktuellen Benutzer in HKEY_CURRENT_USER\\{_USER_PROTOCOL_SUBKEY}"

    try:
        with winreg.CreateKeyEx(root, proto_key, 0, winreg.KEY_WRITE) as key:
            winreg.SetValueEx(key, "", 0, winreg.REG_SZ, f"URL:{PROTOCOL_NAME} Protocol")
            winreg.SetValueEx(key, "URL Protocol", 0, winreg.REG_SZ, "")
        with winreg.CreateKeyEx(root, cmd_key, 0, winreg.KEY_WRITE) as key:
            winreg.SetValueEx(key, "", 0, winreg.REG_SZ, command)
    except OSError as exc:
        raise RegistrationError(f"Fehler bei der Registrierung: {exc}") from exc

    return f"Protokoll '{PROTOCOL_NAME}://' {scope_text} registriert.\nBefehl: {command}"


def unregister_protocol(system_wide: bool) -> str:
    """Entfernt die ``trp://``-Registrierung aus HKCU oder HKCR."""
    if winreg is None:
        raise RegistrationError("Registry-Registrierung wird nur unter Windows unterstützt.")

    if system_wide:
        if not is_administrator():
            raise RegistrationError(
                "Für das Entfernen der systemweiten Registrierung (HKEY_CLASSES_ROOT) sind Administratorrechte erforderlich."
            )
        root, subkey, label = winreg.HKEY_CLASSES_ROOT, PROTOCOL_NAME, f"HKEY_CLASSES_ROOT\\{PROTOCOL_NAME}"
    else:
        root, subkey, label = winreg.HKEY_CURRENT_USER, _USER_PROTOCOL_SUBKEY, f"HKEY_CURRENT_USER\\{_USER_PROTOCOL_SUBKEY}"

    if not _key_exists(root, subkey):
        return f"Kein Eintrag unter {label} vorhanden."

    try:
        _delete_key_tree(root, subkey)
    except OSError as exc:
        raise RegistrationError(f"Fehler beim Entfernen von {label}: {exc}") from exc

    return f"Registrierung {label} entfernt."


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
    """Liest den aktuellen Registrierungsstatus für HKCU und HKLM."""
    return RegistrationStatus(
        user_command=_read_command_value(winreg.HKEY_CURRENT_USER, _USER_COMMAND_SUBKEY) if winreg else None,
        machine_command=_read_command_value(winreg.HKEY_LOCAL_MACHINE, _MACHINE_COMMAND_SUBKEY) if winreg else None,
    )
