"""Spielt ein Video in VLC ab (Parameter: filepath oder type+id, optional fullscreen=1)."""

from __future__ import annotations

import json
import os
import subprocess
import sys
from pathlib import Path

from trp import TaskContext, TrpError

if sys.platform == "win32":
    import winreg
else:  # pragma: no cover
    winreg = None  # type: ignore[assignment]

DEFAULT_MOVIE_META_PATH = Path(r"E:\Videos\Filme\_meta.json")


def _find_vlc_executable() -> Path:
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

    for env_name in ("ProgramFiles", "ProgramFiles(x86)"):
        root = os.environ.get(env_name)
        if root:
            candidate = Path(root) / "VideoLAN" / "VLC" / "vlc.exe"
            if candidate.is_file():
                return candidate

    raise TrpError(
        r"VLC wurde nicht gefunden (geprüft: HKLM\SOFTWARE\VideoLAN\VLC sowie Standard-Installationspfade)."
    )


def _resolve_media_path(ctx: TaskContext) -> str:
    direct_filepath = ctx.arg("filepath")
    if direct_filepath is not None and direct_filepath.strip():
        return direct_filepath

    media_type = ctx.arg("type")
    media_id = ctx.arg("id")
    if not media_type or not media_type.strip() or not media_id or not media_id.strip():
        raise TrpError("Bitte entweder 'filepath' oder beide Parameter 'type' und 'id' angeben.")

    meta_arg = ctx.arg("meta")
    if meta_arg is not None and meta_arg.strip():
        meta_path = Path(meta_arg)
    elif media_type.lower() == "movie":
        meta_path = DEFAULT_MOVIE_META_PATH
    else:
        raise TrpError(f"Unbekannter Medientyp '{media_type}' ohne 'meta'-Pfad.")

    if not meta_path.is_file():
        raise TrpError(f"Metadaten-Datei nicht gefunden: {meta_path}")

    try:
        data = json.loads(meta_path.read_text(encoding="utf-8"))
    except Exception as exc:
        raise TrpError(f"Fehler beim Lesen von '{meta_path}': {exc}") from exc

    if not isinstance(data, dict):
        raise TrpError(f"Ungültiges JSON-Format in '{meta_path}' (erwartet Objekt).")

    if media_id not in data:
        raise TrpError(f"Media-ID '{media_id}' nicht in '{meta_path}' gefunden.")

    entry = data[media_id]
    if isinstance(entry, dict):
        file_value = entry.get("file")
        if isinstance(file_value, str) and file_value.strip():
            return file_value

    raise TrpError(f"Eintrag '{media_id}' in '{meta_path}' enthält kein gültiges 'file'-Feld.")


def run(ctx: TaskContext) -> int:
    """Startet VLC mit einer direkt angegebenen Datei oder einem Metadaten-Eintrag."""
    vlc_path = _find_vlc_executable()
    media_path = _resolve_media_path(ctx)
    fullscreen = ctx.bool_arg("fullscreen")

    cmd = [str(vlc_path), media_path]
    if fullscreen:
        cmd.append("--fullscreen")

    suffix = " --fullscreen" if fullscreen else ""
    ctx.logger.info('Starte VLC: "%s" "%s"%s', vlc_path, media_path, suffix)

    try:
        completed = subprocess.run(cmd, check=False)
        return completed.returncode
    except OSError as exc:
        raise TrpError(f"VLC-Prozess konnte nicht gestartet werden: {exc}") from exc
