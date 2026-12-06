"""CLI-Einstiegspunkt mit ``argparse``, ``logging``-Integration und zentralem ``TrpError``-Handling."""

from __future__ import annotations

import argparse
import logging
import sys
from collections.abc import Sequence
from pathlib import Path

from trp import __version__
from trp.errors import InvalidUrlError, TrpError
from trp.plugins import discover_tasks, execute_task, get_search_directories
from trp.protocol import parse_url
from trp.registry import (
    PROTOCOL_NAME,
    format_execution_command,
    get_registration_status,
    register_protocol,
    resolve_pythonw_executable,
    unregister_protocol,
)
from trp.ui import UI, default_ui


def resolve_host_paths(
    base_dir_override: Path | None = None,
    app_path_override: Path | None = None,
) -> tuple[Path, Path]:
    """Ermittelt ``(app_path, base_dir)`` für ``.pyzw``-ZipApps und Quell-Aufrufe."""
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
        return module_path, module_path.parent.parent.parent

    return module_path, Path.cwd().resolve()


def _parse_system_flag(command: str, extra_args: Sequence[str]) -> bool:
    parser = argparse.ArgumentParser(prog=f"trp {command}", add_help=False, exit_on_error=False)
    parser.add_argument("--system", "-s", action="store_true")
    try:
        ns = parser.parse_args(list(extra_args))
        return bool(ns.system)
    except (argparse.ArgumentError, SystemExit) as exc:
        raise InvalidUrlError(f"Ungültige Optionen für '{command}': {exc}") from exc


def _build_help_text() -> str:
    return "\n".join(
        [
            f"Task Runner Protocol (TRP) - Idiomatic Python v{__version__}",
            "",
            "Verwendung:",
            "  trp info                    Status, Suchpfade und statisch erkannte Tasks anzeigen",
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
        f"Task Runner Protocol (TRP) - Systeminfo (Idiomatic Python v{__version__})",
        "================================================================",
        f"Protokoll:        {PROTOCOL_NAME}://",
        f"Python-Runtime:   {sys.executable}",
        f"GUI-Launcher:     {pythonw_path}",
        f"Anwendung:        {app_path}",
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
    lines.append(f"Gefundene Tasks ({len(tasks)}, statisch via ast):")

    if not tasks:
        lines.append("  (keine task.*.py gefunden)")
    else:
        for task in tasks:
            if task.error is not None:
                lines.append(f"  - {task.name} [FEHLER: {task.error}] ({task.path})")
            elif task.description:
                lines.append(f"  - {task.name}: {task.description} ({task.path})")
            else:
                lines.append(f"  - {task.name} ({task.path})")

    return "\n".join(lines)


def _create_task_logger(task_name: str, ui: UI) -> tuple[logging.Logger, logging.Handler | None]:
    logger = logging.getLogger(f"trp.task.{task_name}")
    logger.setLevel(logging.INFO)
    logger.propagate = False

    if ui.has_console and ui.out is not None:
        handler = logging.StreamHandler(ui.out)
        handler.setFormatter(logging.Formatter("%(message)s"))
        logger.addHandler(handler)
        return logger, handler

    return logger, None


def main(
    argv: Sequence[str] | None = None,
    *,
    base_dir: Path | None = None,
    app_path: Path | None = None,
    ui: UI | None = None,
) -> int:
    """Haupteinstiegspunkt mit zentralem EAFP-Fehlerfang."""
    active_ui = default_ui() if ui is None else ui
    args = list(sys.argv[1:] if argv is None else argv)
    resolved_app, resolved_base = resolve_host_paths(base_dir, app_path)

    if not args or args[0].lower() in ("help", "-h", "--help", "/?"):
        active_ui.info("TRP - Hilfe", _build_help_text())
        return 0

    command = args[0]
    cmd_lower = command.lower()

    try:
        if cmd_lower == "info":
            active_ui.info("TRP - Info", _build_info_report(resolved_app, resolved_base))
            return 0

        if cmd_lower == "register":
            system_wide = _parse_system_flag("register", args[1:])
            msg = register_protocol(system_wide, resolved_app)
            active_ui.info("TRP - Registrierung", msg)
            return 0

        if cmd_lower == "unregister":
            system_wide = _parse_system_flag("unregister", args[1:])
            msg = unregister_protocol(system_wide)
            active_ui.info("TRP - Registrierung entfernt", msg)
            return 0

        url = parse_url(command)
        logger, handler = _create_task_logger(url.task_name, active_ui)
        try:
            exit_code, output_message = execute_task(url, resolved_base, logger)
        finally:
            if handler is not None:
                logger.removeHandler(handler)
                handler.close()

        if output_message and output_message.strip() and active_ui.has_console:
            active_ui.info(f"TRP - {url.task_name}", output_message)

        return exit_code

    except TrpError as exc:
        active_ui.error("TRP - Fehler", str(exc))
        return exc.exit_code


if __name__ == "__main__":
    raise SystemExit(main())
