"""Injizierbare UI-Abstraktion (ConsoleUI vs. MessageBoxUI) ohne globale Klassenvariablen."""

from __future__ import annotations

import ctypes
import os
import sys
from typing import Protocol, TextIO

if sys.platform == "win32":
    from ctypes import wintypes


class UI(Protocol):
    """Gemeinsame Schnittstelle für Terminal- und GUI-Dialog-Ausgaben."""

    @property
    def has_console(self) -> bool: ...

    @property
    def out(self) -> TextIO | None: ...

    def info(self, title: str, message: str) -> None: ...

    def error(self, title: str, message: str) -> None: ...


class ConsoleUI:
    """Schreibt Informationen und Fehler sauber in injizierbare Text-Streams."""

    def __init__(self, out: TextIO | None = None, err: TextIO | None = None) -> None:
        self._out = sys.stdout if out is None else out
        self._err = sys.stderr if err is None else err
        for stream in (self._out, self._err):
            if stream is not None and hasattr(stream, "reconfigure"):
                try:
                    stream.reconfigure(errors="replace")
                except Exception:
                    pass

    @property
    def has_console(self) -> bool:
        return True

    @property
    def out(self) -> TextIO | None:
        return self._out

    def info(self, title: str, message: str) -> None:
        if self._out is not None and message:
            print(message, file=self._out, flush=True)

    def error(self, title: str, message: str) -> None:
        target = self._err if self._err is not None else self._out
        if target is not None and message:
            print(message, file=target, flush=True)


class MessageBoxUI:
    """Zeigt Meldungen unter ``pythonw.exe`` per Win32-MessageBoxW."""

    _MB_OK = 0x00000000
    _MB_ICONERROR = 0x00000010
    _MB_ICONINFORMATION = 0x00000040
    _MB_SETFOREGROUND = 0x00010000

    def __init__(self) -> None:
        self._configured = False

    @property
    def has_console(self) -> bool:
        return False

    @property
    def out(self) -> TextIO | None:
        return None

    def info(self, title: str, message: str) -> None:
        self._show(title, message, self._MB_OK | self._MB_ICONINFORMATION | self._MB_SETFOREGROUND)

    def error(self, title: str, message: str) -> None:
        self._show(title, message, self._MB_OK | self._MB_ICONERROR | self._MB_SETFOREGROUND)

    def _show(self, title: str, message: str, flags: int) -> None:
        if os.environ.get("TRP_NO_GUI") == "1" or sys.platform != "win32":
            return

        user32 = ctypes.windll.user32
        if not self._configured:
            user32.MessageBoxW.argtypes = [
                wintypes.HWND,
                wintypes.LPCWSTR,
                wintypes.LPCWSTR,
                wintypes.UINT,
            ]
            user32.MessageBoxW.restype = ctypes.c_int
            self._configured = True

        user32.MessageBoxW(None, message, title, flags)


def default_ui() -> UI:
    """Wählt automatisch zwischen Konsole (``python.exe``) und Dialog (``pythonw.exe``)."""
    if sys.stdout is not None and hasattr(sys.stdout, "write"):
        return ConsoleUI(out=sys.stdout, err=sys.stderr)
    return MessageBoxUI()
