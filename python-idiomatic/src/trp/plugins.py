"""Plugin-Loader mit genau einer klaren Konvention (``def run(ctx)``) und nebenwirkungsfreier ``ast``-Discovery."""

from __future__ import annotations

import ast
import importlib.util
import inspect
import itertools
import logging
import sys
from contextlib import contextmanager
from pathlib import Path
from types import ModuleType
from typing import Iterator

from trp.errors import InvalidUrlError, TaskExecutionError, TaskNotFoundError, TrpError
from trp.models import TaskContext, TaskInfo
from trp.protocol import TrpUrl, is_valid_task_name

_MODULE_COUNTER = itertools.count(1)


def get_search_directories(base_dir: Path) -> list[Path]:
    """Liefert die primären Plugin-Suchverzeichnisse."""
    full_base = base_dir.resolve()
    return [full_base, full_base / "tasks"]


def resolve_plugin_path(base_dir: Path, task_name: str) -> Path:
    """Sucht ``task.<name>.py`` in den zulässigen Suchpfaden oder wirft ``TaskNotFoundError``."""
    if not is_valid_task_name(task_name):
        raise InvalidUrlError(f"Ungültiger Task-Name '{task_name}'.")

    full_base = base_dir.resolve()
    file_name = f"task.{task_name}.py"
    candidates = (
        full_base / file_name,
        full_base / "tasks" / file_name,
        full_base / "tasks" / task_name / file_name,
    )

    for candidate in candidates:
        resolved = candidate.resolve()
        if resolved.is_relative_to(full_base) and resolved.is_file():
            return resolved

    searched = "\n".join(f"  - {c}" for c in candidates)
    raise TaskNotFoundError(f"Task '{task_name}' nicht gefunden. Gesuchte Plugin-Dateien:\n{searched}")


def discover_tasks(base_dir: Path) -> list[TaskInfo]:
    """Inspiziert alle ``task.*.py`` statisch via ``ast.parse``, ohne Plugin-Code auszuführen."""
    full_base = base_dir.resolve()
    discovered: list[Path] = []
    seen_paths: set[str] = set()

    def add_matches(directory: Path) -> None:
        if not directory.is_dir():
            return
        for candidate in directory.glob("task.*.py"):
            if not candidate.is_file():
                continue
            resolved = candidate.resolve()
            key = str(resolved).lower()
            if key not in seen_paths:
                seen_paths.add(key)
                discovered.append(resolved)

    add_matches(full_base)
    tasks_dir = full_base / "tasks"
    add_matches(tasks_dir)
    if tasks_dir.is_dir():
        for sub_dir in tasks_dir.iterdir():
            if sub_dir.is_dir():
                add_matches(sub_dir)

    infos = [_inspect_plugin_ast(path) for path in discovered]
    infos.sort(key=lambda info: (info.name.lower(), str(info.path).lower()))
    return infos


def _inspect_plugin_ast(plugin_path: Path) -> TaskInfo:
    file_name = plugin_path.name
    lower_name = file_name.lower()
    if lower_name.startswith("task.") and lower_name.endswith(".py") and len(file_name) > len("task..py"):
        task_name = file_name[len("task.") : -len(".py")]
    else:
        task_name = plugin_path.stem

    try:
        source = plugin_path.read_text(encoding="utf-8")
        tree = ast.parse(source, filename=str(plugin_path))
    except SyntaxError as exc:
        return TaskInfo(
            name=task_name,
            path=plugin_path,
            error=f"Syntaxfehler in Zeile {exc.lineno}: {exc.msg}",
        )
    except OSError as exc:
        return TaskInfo(name=task_name, path=plugin_path, error=str(exc))

    has_run = any(
        isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) and node.name == "run"
        for node in tree.body
    )
    if not has_run:
        return TaskInfo(
            name=task_name,
            path=plugin_path,
            error=f"Plugin '{file_name}' definiert keine Funktion 'run(ctx)'.",
        )

    docstring = ast.get_docstring(tree)
    description: str | None = None
    if docstring:
        for line in docstring.splitlines():
            stripped = line.strip()
            if stripped:
                description = stripped
                break

    return TaskInfo(name=task_name, path=plugin_path, description=description)


@contextmanager
def _load_plugin_module(plugin_path: Path, full_base: Path) -> Iterator[ModuleType]:
    resolved = plugin_path.resolve()
    if not resolved.is_relative_to(full_base):
        raise TaskExecutionError(f"Ungültiger Plugin-Pfad außerhalb des Basisverzeichnisses: {plugin_path}")

    safe_stem = resolved.stem.replace(".", "_")
    module_name = f"_trp_plugin_{next(_MODULE_COUNTER)}_{safe_stem}"

    spec = importlib.util.spec_from_file_location(module_name, resolved)
    if spec is None or spec.loader is None:
        raise TaskExecutionError(f"Plugin konnte nicht geladen werden: '{resolved}'")

    module = importlib.util.module_from_spec(spec)
    tasks_root = (full_base / "tasks").resolve()

    extra_paths: list[str] = []
    if resolved.parent != full_base and resolved.parent != tasks_root:
        extra_paths.append(str(resolved.parent))
        vendor_dir = resolved.parent / "vendor"
        if vendor_dir.is_dir():
            extra_paths.append(str(vendor_dir))

    prev_dont_write_bytecode = sys.dont_write_bytecode
    inserted_paths: list[str] = []

    try:
        sys.dont_write_bytecode = True
        for p in reversed(extra_paths):
            sys.path.insert(0, p)
            inserted_paths.append(p)

        sys.modules[module_name] = module
        spec.loader.exec_module(module)
        yield module
    finally:
        sys.modules.pop(module_name, None)
        for p in inserted_paths:
            try:
                sys.path.remove(p)
            except ValueError:
                pass
        sys.dont_write_bytecode = prev_dont_write_bytecode


def execute_task(url: TrpUrl, base_dir: Path, logger: logging.Logger) -> tuple[int, str | None]:
    """Lädt das Plugin und führt ``run(ctx)`` aus; Fehler fließen über ``TrpError``."""
    full_base = base_dir.resolve()
    plugin_path = resolve_plugin_path(full_base, url.task_name)

    try:
        with _load_plugin_module(plugin_path, full_base) as module:
            run_fn = getattr(module, "run", None)
            if not callable(run_fn):
                raise TaskExecutionError(
                    f"Plugin '{plugin_path.name}' definiert keine aufrufbare Funktion 'run(ctx)'."
                )

            context = TaskContext(
                protocol=url.protocol,
                task_name=url.task_name,
                raw_task_path=url.raw_task_path,
                raw_url=url.raw_url,
                values=url.values,
                host_directory=full_base,
                logger=logger,
            )

            result = run_fn(context)
            if inspect.isawaitable(result):
                import asyncio

                result = asyncio.run(result)

            if result is None:
                return 0, None
            if isinstance(result, str):
                return 0, result
            if isinstance(result, int) and not isinstance(result, bool):
                if result != 0:
                    raise TaskExecutionError(
                        f"Task '{url.task_name}' wurde mit Status {result} beendet.",
                        exit_code=result,
                    )
                return 0, None

            raise TaskExecutionError(
                f"Ungültiger Rückgabewert von Task '{url.task_name}': {type(result).__name__} "
                "(erwartet str, int oder None)."
            )
    except TrpError:
        raise
    except Exception as exc:
        raise TaskExecutionError(f"Fehler beim Ausführen von Task '{url.task_name}': {exc}") from exc
