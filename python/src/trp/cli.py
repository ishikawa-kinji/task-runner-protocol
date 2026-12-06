"""CLI-Einstiegspunkt für Task Runner Protocol (TRP) in Python."""

from __future__ import annotations

import sys
from collections.abc import Sequence
from pathlib import Path

from trp import __version__
from trp.plugins import discover_tasks, execute_task, get_search_directories
from trp.protocol import parse_url
from trp.registration import (
    PROTOCOL_NAME,
    format_execution_command,
    get_registration_status,
    register_protocol,
    resolve_pythonw_executable,
    unregister_protocol,
)
from trp.ui import NativeUi


def resolve_host_paths(
    base_dir_override: Path | None = None,
    app_path_override: Path | None = None,
) -> tuple[Path, Path]:
    """Ermittelt ``(app_path, base_dir)`` zuverlässig für ``.pyzw``-ZipApps und Quell-Aufrufe."""
    if base_dir_override is not None:
        resolved_base = base_dir_override.resolve()
        resolved_app = (
            app_path_override.resolve()
            if app_path_override is not None
            else (resolved_base / "trp.pyzw")
        )
        return resolved_app, resolved_base

    if app_path_override is not None:
        resolved_app = app_path_override.resolve()
        return resolved_app, resolved_app.parent

    module_path = Path(__file__).resolve()
    for parent in module_path.parents:
        if parent.suffix.lower() in (".pyz", ".pyzw") and parent.is_file():
            return parent, parent.parent

    if sys.argv and sys.argv[0]:
        try:
            arg0 = Path(sys.argv[0]).resolve()
            if arg0.suffix.lower() in (".pyz", ".pyzw") and arg0.is_file():
                return arg0, arg0.parent
        except OSError:
            pass

    if module_path.parent.name == "trp" and module_path.parent.parent.name == "src":
        project_root = module_path.parent.parent.parent
        return module_path, project_root

    return module_path, Path.cwd().resolve()


def _is_help_command(command: str) -> bool:
    return command.lower() in ("help", "-h", "--help", "/?")


def _has_system_flag(extra_args: Sequence[str]) -> bool:
    return any(arg.lower() in ("--system", "-s") for arg in extra_args)


def _build_help_text() -> str:
    return "\n".join(
        [
            f"Task Runner Protocol (TRP) - Python Prototype v{__version__}",
            "",
            "Verwendung:",
            "  trp info                    Status, Suchpfade und gefundene Task-Plugins anzeigen",
            "  trp register [--system]     trp://-Protokoll registrieren (Standard: HKCU, --system: HKCR)",
            "  trp unregister [--system]   trp://-Registrierung wieder entfernen",
            "  trp <trp://task?args>       Task ausführen",
            "  trp help                    Diese Hilfe anzeigen",
        ]
    )


def _format_registration_state(registered_command: str | None, expected_command: str) -> str:
    if not registered_command or not registered_command.strip():
        return "nicht registriert"

    if registered_command.lower() == expected_command.lower():
        return f"aktiv (aktuell: {registered_command})"

    return f"aktiv, aber anderer Pfad ({registered_command})"


def _build_info_report(app_path: Path, base_dir: Path) -> str:
    pythonw_path = resolve_pythonw_executable()
    expected_command = format_execution_command(app_path, pythonw_path)
    status = get_registration_status()
    search_dirs = get_search_directories(base_dir)
    tasks = discover_tasks(base_dir)

    lines = [
        f"Task Runner Protocol (TRP) - Systeminfo (Python v{__version__})",
        "====================================================",
        f"Protokoll:      {PROTOCOL_NAME}://",
        f"Python-Runtime: {sys.executable}",
        f"GUI-Launcher:   {pythonw_path}",
        f"Anwendung:      {app_path}",
        f"Basisverzeichnis: {base_dir}",
        "",
        "Registrierungsstatus:",
        f"  HKCU (Benutzer): {_format_registration_state(status.user_command, expected_command)}",
        f"  HKLM (System):   {_format_registration_state(status.machine_command, expected_command)}",
        "",
        "Suchpfade für Task-Plugins (task.<name>.py):",
    ]

    for search_dir in search_dirs:
        lines.append(f"  - {search_dir}")
    lines.append(f"  - {base_dir / 'tasks' / '<name>' / 'task.<name>.py'}")
    lines.append("")
    lines.append(f"Gefundene Tasks ({len(tasks)}):")

    if not tasks:
        lines.append("  (keine task.*.py gefunden)")
    else:
        for task in tasks:
            if task.load_error is not None:
                lines.append(f"  - {task.task_name} [FEHLER: {task.load_error}] ({task.plugin_path})")
            elif task.description:
                lines.append(f"  - {task.task_name}: {task.description} ({task.plugin_path})")
            else:
                lines.append(f"  - {task.task_name} ({task.plugin_path})")

    return "\n".join(lines)


def main(
    argv: Sequence[str] | None = None,
    *,
    base_dir: Path | None = None,
    app_path: Path | None = None,
) -> int:
    """Haupteinstiegspunkt für CLI- und Protokoll-Aufrufe."""
    NativeUi.initialize()
    args = list(sys.argv[1:] if argv is None else argv)
    resolved_app, resolved_base = resolve_host_paths(base_dir, app_path)

    if not args:
        NativeUi.show_info("TRP - Hilfe", _build_help_text())
        return 0

    command = args[0]

    if _is_help_command(command):
        NativeUi.show_info("TRP - Hilfe", _build_help_text())
        return 0

    if command.lower() == "info":
        NativeUi.show_info("TRP - Info", _build_info_report(resolved_app, resolved_base))
        return 0

    if command.lower() == "register":
        system_wide = _has_system_flag(args[1:])
        reg_result = register_protocol(system_wide, resolved_app)
        if reg_result.success:
            NativeUi.show_info("TRP - Registrierung", reg_result.message)
            return 0
        NativeUi.show_error("TRP - Registrierungsfehler", reg_result.message)
        return 1

    if command.lower() == "unregister":
        system_wide = _has_system_flag(args[1:])
        unreg_result = unregister_protocol(system_wide)
        if unreg_result.success:
            NativeUi.show_info("TRP - Registrierung entfernt", unreg_result.message)
            return 0
        NativeUi.show_error("TRP - Fehler beim Entfernen", unreg_result.message)
        return 1

    url, parse_error = parse_url(command)
    if url is None:
        NativeUi.show_error("TRP - Ungültige URL", parse_error or "Unbekannter URL-Fehler.")
        return 1

    task_result = execute_task(url, resolved_base, NativeUi.write_log)
    if task_result.status != 0:
        message = (
            task_result.message
            if task_result.message and task_result.message.strip()
            else f"Task '{url.task_name}' wurde mit Status {task_result.status} beendet."
        )
        NativeUi.show_error(f"TRP - Task-Fehler ({url.task_name})", message)
    elif task_result.message and task_result.message.strip() and NativeUi.has_console():
        print(task_result.message, file=sys.stdout, flush=True)

    return task_result.status


if __name__ == "__main__":
    raise SystemExit(main())
