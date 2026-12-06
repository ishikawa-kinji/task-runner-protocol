"""Portierung von task.play_video / PlayVideoTask.cs für die Python-TRP-Edition."""

from __future__ import annotations

import json
import os
import subprocess
import sys
from pathlib import Path

from trp.contracts import TaskContext, TaskResult, trp_task

if sys.platform == "win32":
    import winreg
else:  # pragma: no cover
    winreg = None  # type: ignore[assignment]

DEFAULT_MOVIE_META_PATH = Path(r"E:\Videos\Filme\_meta.json")
DESCRIPTION = "Spielt ein Video in VLC ab (Parameter: filepath oder type+id, optional fullscreen=1)."


def _find_vlc_executable() -> Path | None:
    if sys.platform == "win32" and winreg is not None:
        for view_flag in (winreg.KEY_WOW64_64KEY, winreg.KEY_WOW64_32KEY):
            try:
                with winreg.OpenKey(
                    winreg.HKEY_LOCAL_MACHINE,
                    r"SOFTWARE\VideoLAN\VLC",
                    0,
                    winreg.KEY_READ | view_flag,
                ) as vlc_key:
                    for value_name in ("", "InstallDir"):
                        try:
                            raw_value, _ = winreg.QueryValueEx(vlc_key, value_name)
                        except OSError:
                            continue

                        if not isinstance(raw_value, str) or not raw_value.strip():
                            continue

                        path_value = Path(raw_value)
                        if value_name == "" and path_value.is_file():
                            return path_value

                        candidate = path_value / "vlc.exe"
                        if candidate.is_file():
                            return candidate
            except OSError:
                continue

    fallback_roots = [
        os.environ.get("ProgramFiles", ""),
        os.environ.get("ProgramFiles(x86)", ""),
    ]
    for root in fallback_roots:
        if not root:
            continue
        candidate = Path(root) / "VideoLAN" / "VLC" / "vlc.exe"
        if candidate.is_file():
            return candidate

    return None


def _resolve_media_path(context: TaskContext) -> tuple[str | None, str | None]:
    direct_filepath = context.get_arg("filepath")
    if direct_filepath is not None and direct_filepath.strip():
        return direct_filepath, None

    media_type = context.get_arg("type")
    media_id = context.get_arg("id")
    if not media_type or not media_type.strip() or not media_id or not media_id.strip():
        return None, "Bitte entweder 'filepath' oder beide Parameter 'type' und 'id' angeben."

    meta_arg = context.get_arg("meta")
    if meta_arg is not None and meta_arg.strip():
        meta_path = Path(meta_arg)
    elif media_type.lower() == "movie":
        meta_path = DEFAULT_MOVIE_META_PATH
    else:
        return None, f"Unbekannter Medientyp '{media_type}' ohne 'meta'-Pfad."

    if not meta_path.is_file():
        return None, f"Metadaten-Datei nicht gefunden: {meta_path}"

    try:
        data = json.loads(meta_path.read_text(encoding="utf-8"))
    except Exception as exc:
        return None, f"Fehler beim Lesen von '{meta_path}': {exc}"

    if not isinstance(data, dict):
        return None, f"Ungültiges JSON-Format in '{meta_path}' (erwartet Objekt)."

    if media_id not in data:
        return None, f"Media-ID '{media_id}' nicht in '{meta_path}' gefunden."

    entry = data[media_id]
    if isinstance(entry, dict):
        file_value = entry.get("file")
        if isinstance(file_value, str) and file_value.strip():
            return file_value, None

    return None, f"Eintrag '{media_id}' in '{meta_path}' enthält kein gültiges 'file'-Feld."


@trp_task("play_video", description=DESCRIPTION)
def run(context: TaskContext) -> TaskResult:
    """Startet VLC mit einer direkt angegebenen Datei oder einem Metadaten-Eintrag."""
    vlc_path = _find_vlc_executable()
    if vlc_path is None:
        return TaskResult.fail(
            1,
            r"VLC wurde nicht gefunden (geprüft: HKLM\SOFTWARE\VideoLAN\VLC sowie Standard-Installationspfade).",
        )

    media_path, resolve_error = _resolve_media_path(context)
    if media_path is None:
        return TaskResult.fail(1, resolve_error or "Keine gültige Videodatei angegeben.")

    fullscreen = context.get_bool_arg("fullscreen")
    cmd = [str(vlc_path), media_path]
    if fullscreen:
        cmd.append("--fullscreen")

    suffix = " --fullscreen" if fullscreen else ""
    context.log(f'Starte VLC: "{vlc_path}" "{media_path}"{suffix}')

    try:
        completed = subprocess.run(cmd, check=False)
        return TaskResult(completed.returncode)
    except OSError as exc:
        return TaskResult.fail(1, f"VLC-Prozess konnte nicht gestartet werden: {exc}")
