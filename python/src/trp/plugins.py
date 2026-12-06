"""Sucht, lädt und inspiziert dynamische Python-Task-Plugins (``task.<name>.py``)."""

from __future__ import annotations

import importlib.util
import inspect
import itertools
import sys
from collections.abc import Callable
from contextlib import contextmanager
from dataclasses import dataclass
from pathlib import Path
from types import ModuleType
from typing import Any, Iterator

from trp.contracts import TaskContext, TaskResult
from trp.protocol import TrpUrl, is_valid_task_name, normalize_task_name

_MODULE_COUNTER = itertools.count(1)


@dataclass(frozen=True)
class TaskDescriptor:
    """Metadaten zu einer gefundenen Task-Plugin-Datei."""

    task_name: str
    plugin_path: str
    entry_name: str | None = None
    description: str | None = None
    load_error: str | None = None


def get_search_directories(base_dir: Path) -> list[Path]:
    """Gibt die primären Suchverzeichnisse für Plugins zurück."""
    full_base = base_dir.resolve()
    return [full_base, full_base / "tasks"]


def resolve_plugin_path(base_dir: Path, task_name: str) -> Path | None:
    """Sucht ``task.<name>.py`` in den zulässigen Suchpfaden innerhalb von ``base_dir``."""
    if not is_valid_task_name(task_name):
        return None

    full_base = base_dir.resolve()
    file_name = f"task.{task_name}.py"
    candidates = (
        full_base / file_name,
        full_base / "tasks" / file_name,
        full_base / "tasks" / task_name / file_name,
    )

    for candidate in candidates:
        try:
            resolved = candidate.resolve()
        except OSError:
            continue

        if resolved.is_relative_to(full_base) and resolved.is_file():
            return resolved

    return None


@contextmanager
def _load_plugin_module(plugin_path: Path, full_base: Path) -> Iterator[ModuleType]:
    resolved = plugin_path.resolve()
    if not resolved.is_relative_to(full_base):
        raise ValueError(f"Ungültiger Plugin-Pfad außerhalb des Basisverzeichnisses: {plugin_path}")

    safe_stem = resolved.stem.replace(".", "_")
    module_name = f"_trp_plugin_{next(_MODULE_COUNTER)}_{safe_stem}"

    spec = importlib.util.spec_from_file_location(module_name, resolved)
    if spec is None or spec.loader is None:
        raise ImportError(f"Plugin konnte nicht als Python-Modul geladen werden: '{resolved}'")

    module = importlib.util.module_from_spec(spec)

    tasks_root = (full_base / "tasks").resolve()
    extra_sys_paths: list[str] = []
    if resolved.parent != full_base and resolved.parent != tasks_root:
        extra_sys_paths.append(str(resolved.parent))
        vendor_dir = resolved.parent / "vendor"
        if vendor_dir.is_dir():
            extra_sys_paths.append(str(vendor_dir))

    prev_dont_write_bytecode = sys.dont_write_bytecode
    inserted_paths: list[str] = []

    try:
        sys.dont_write_bytecode = True
        for path_str in reversed(extra_sys_paths):
            sys.path.insert(0, path_str)
            inserted_paths.append(path_str)

        sys.modules[module_name] = module
        spec.loader.exec_module(module)
        yield module
    finally:
        sys.modules.pop(module_name, None)
        for path_str in inserted_paths:
            try:
                sys.path.remove(path_str)
            except ValueError:
                pass
        sys.dont_write_bytecode = prev_dont_write_bytecode


def _is_task_class(obj: Any, module_name: str) -> bool:
    if not inspect.isclass(obj):
        return False
    if getattr(obj, "__module__", None) != module_name:
        return False
    if getattr(obj, "_is_protocol", False) or inspect.isabstract(obj):
        return False
    execute_attr = getattr(obj, "execute", None)
    return callable(execute_attr)


def _matches_task_name(decorated_name: str, target_task_name: str) -> bool:
    if decorated_name.lower() == target_task_name.lower():
        return True
    normalized, _ = normalize_task_name(decorated_name)
    return normalized is not None and normalized.lower() == target_task_name.lower()


def _select_plugin_entry(
    module: ModuleType,
    target_task_name: str,
    plugin_path: Path,
) -> tuple[Any | None, str | None]:
    seen_ids: set[int] = set()
    decorated: list[Any] = []
    for value in vars(module).values():
        if getattr(value, "__module__", None) != module.__name__:
            continue
        if not hasattr(value, "__trp_task_name__"):
            continue
        if id(value) in seen_ids:
            continue
        seen_ids.add(id(value))
        decorated.append(value)

    for candidate in decorated:
        attr_name = getattr(candidate, "__trp_task_name__", "")
        if isinstance(attr_name, str) and _matches_task_name(attr_name, target_task_name):
            return candidate, None

    if len(decorated) == 1:
        return decorated[0], None

    if len(decorated) > 1:
        names = ", ".join(getattr(c, "__name__", repr(c)) for c in decorated)
        return (
            None,
            f"Mehrere @trp_task-Einstiegspunkte in '{plugin_path.name}' gefunden ({names}), "
            f"aber keiner mit Namen '{target_task_name}'.",
        )

    run_fn = getattr(module, "run", None)
    if callable(run_fn) and not inspect.isclass(run_fn) and getattr(run_fn, "__module__", None) == module.__name__:
        return run_fn, None

    task_classes: list[type[Any]] = []
    seen_class_ids: set[int] = set()
    for value in vars(module).values():
        if _is_task_class(value, module.__name__) and id(value) not in seen_class_ids:
            seen_class_ids.add(id(value))
            task_classes.append(value)

    if len(task_classes) == 1:
        return task_classes[0], None

    if len(task_classes) > 1:
        names = ", ".join(cls.__name__ for cls in task_classes)
        return (
            None,
            f"Mehrere Task-Klassen mit execute() in '{plugin_path.name}' gefunden ({names}), "
            f"aber keine mit @trp_task(\"{target_task_name}\") markiert.",
        )

    return (
        None,
        f"Kein gültiger Einstiegspunkt in '{plugin_path.name}' gefunden "
        "(erwartet 'run(ctx)', eine Klasse mit 'execute(self, ctx)' oder '@trp_task').",
    )


def _extract_description(entry: Any, module: ModuleType) -> str | None:
    attr_desc = getattr(entry, "__trp_task_description__", None)
    if isinstance(attr_desc, str) and attr_desc.strip():
        return attr_desc.strip()

    if inspect.isclass(entry):
        cls_desc = getattr(entry, "description", None)
        if isinstance(cls_desc, str) and cls_desc.strip():
            return cls_desc.strip()

        try:
            sig = inspect.signature(entry)
            requires_args = any(
                p.default is inspect.Parameter.empty
                and p.kind in (inspect.Parameter.POSITIONAL_ONLY, inspect.Parameter.POSITIONAL_OR_KEYWORD, inspect.Parameter.KEYWORD_ONLY)
                for p in sig.parameters.values()
            )
            if not requires_args:
                instance = entry()
                inst_desc = getattr(instance, "description", None)
                if isinstance(inst_desc, str) and inst_desc.strip():
                    return inst_desc.strip()
        except Exception:
            pass

    mod_desc = getattr(module, "DESCRIPTION", None)
    if isinstance(mod_desc, str) and mod_desc.strip():
        return mod_desc.strip()

    raw_doc = getattr(entry, "__doc__", None) or getattr(module, "__doc__", None)
    if isinstance(raw_doc, str) and raw_doc.strip():
        first_line = inspect.cleandoc(raw_doc).splitlines()[0].strip()
        if first_line:
            return first_line

    return None


def _normalize_task_result(raw_result: Any, task_name: str) -> TaskResult:
    if isinstance(raw_result, TaskResult):
        return raw_result
    if raw_result is None:
        return TaskResult.ok()
    if isinstance(raw_result, int) and not isinstance(raw_result, bool):
        return TaskResult(raw_result)
    return TaskResult.fail(
        1,
        f"Ungültiger Rückgabewert von Task '{task_name}': {type(raw_result).__name__} (erwartet TaskResult, int oder None).",
    )


def execute_task(
    url: TrpUrl,
    base_dir: Path,
    log: Callable[[str], None],
) -> TaskResult:
    """Sucht, lädt und startet das passende Python-Plugin für ``url``."""
    full_base = base_dir.resolve()
    plugin_path = resolve_plugin_path(full_base, url.task_name)
    if plugin_path is None:
        candidates = (
            full_base / f"task.{url.task_name}.py",
            full_base / "tasks" / f"task.{url.task_name}.py",
            full_base / "tasks" / url.task_name / f"task.{url.task_name}.py",
        )
        searched = "\n".join(f"  - {c}" for c in candidates)
        return TaskResult.fail(
            1,
            f"Task '{url.task_name}' nicht gefunden. Gesuchte Plugin-Dateien:\n{searched}",
        )

    try:
        with _load_plugin_module(plugin_path, full_base) as module:
            entry, select_error = _select_plugin_entry(module, url.task_name, plugin_path)
            if entry is None:
                return TaskResult.fail(1, select_error or f"Kein Task-Einstiegspunkt in '{plugin_path}' gefunden.")

            context = TaskContext(
                protocol=url.protocol,
                task_name=url.task_name,
                raw_task_path=url.raw_task_path,
                raw_url=url.raw_url,
                arguments=url.arguments,
                host_directory=str(full_base),
                log=log,
            )

            if inspect.isclass(entry):
                instance = entry()
                raw_result = instance.execute(context)
            else:
                raw_result = entry(context)

            if inspect.isawaitable(raw_result):
                import asyncio

                raw_result = asyncio.run(raw_result)

            return _normalize_task_result(raw_result, url.task_name)
    except Exception as exc:
        return TaskResult.fail(1, f"Fehler beim Ausführen von Task '{url.task_name}': {exc}")


def _inspect_plugin(plugin_path: Path, full_base: Path) -> TaskDescriptor:
    file_name = plugin_path.name
    lower_name = file_name.lower()
    if lower_name.startswith("task.") and lower_name.endswith(".py") and len(file_name) > len("task..py"):
        fallback_name = file_name[len("task.") : -len(".py")]
    else:
        fallback_name = plugin_path.stem

    try:
        with _load_plugin_module(plugin_path, full_base) as module:
            entry, select_error = _select_plugin_entry(module, fallback_name, plugin_path)
            if entry is None:
                return TaskDescriptor(fallback_name, str(plugin_path), load_error=select_error)

            effective_name = fallback_name
            attr_name = getattr(entry, "__trp_task_name__", None)
            if isinstance(attr_name, str):
                normalized, _ = normalize_task_name(attr_name)
                if normalized is not None:
                    effective_name = normalized

            entry_name = getattr(entry, "__name__", type(entry).__name__)
            description = _extract_description(entry, module)
            return TaskDescriptor(
                task_name=effective_name,
                plugin_path=str(plugin_path),
                entry_name=entry_name,
                description=description,
            )
    except Exception as exc:
        return TaskDescriptor(fallback_name, str(plugin_path), load_error=str(exc))


def discover_tasks(base_dir: Path) -> list[TaskDescriptor]:
    """Durchsucht alle Suchpfade nach ``task.*.py`` und inspiziert die gefundenen Plugins."""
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

    descriptors = [_inspect_plugin(path, full_base) for path in discovered]
    descriptors.sort(key=lambda d: (d.task_name.lower(), d.plugin_path.lower()))
    return descriptors
