"""Konsolen- und Win32-MessageBox-Ausgabe für python.exe (CLI) und pythonw.exe (Browser-Start)."""

from __future__ import annotations

import ctypes
import os
import sys

if sys.platform == "win32":
    from ctypes import wintypes


class NativeUi:
    """Abstrahiert Ausgaben zwischen Terminal-Konsole (``python.exe``) und GUI-Dialog (``pythonw.exe``)."""

    _MB_OK = 0x00000000
    _MB_ICONERROR = 0x00000010
    _MB_ICONINFORMATION = 0x00000040
    _MB_SETFOREGROUND = 0x00010000

    _initialized: bool = False
    _has_console: bool = False
    _message_box_configured: bool = False

    @classmethod
    def initialize(cls) -> None:
        """Prüft die Verfügbarkeit von Standard-Streams und konfiguriert robuste Fehlerbehandlung."""
        cls._has_console = sys.stdout is not None and hasattr(sys.stdout, "write")
        if cls._has_console:
            for stream in (sys.stdout, sys.stderr):
                if stream is not None and hasattr(stream, "reconfigure"):
                    try:
                        stream.reconfigure(errors="replace")
                    except Exception:
                        pass
        cls._initialized = True

    @classmethod
    def has_console(cls) -> bool:
        """Gibt zurück, ob ein aktiver Konsolen- oder Pipe-Stream vorhanden ist."""
        if not cls._initialized:
            cls.initialize()
        return cls._has_console

    @classmethod
    def show_info(cls, title: str, message: str) -> None:
        """Zeigt eine Information in der Konsole oder per Win32-MessageBox."""
        if not cls._initialized:
            cls.initialize()

        if cls._has_console:
            print(message, file=sys.stdout, flush=True)
            return

        cls._show_message_box(
            title,
            message,
            cls._MB_OK | cls._MB_ICONINFORMATION | cls._MB_SETFOREGROUND,
        )

    @classmethod
    def show_error(cls, title: str, message: str) -> None:
        """Zeigt eine Fehlermeldung auf Stderr oder per Win32-MessageBox."""
        if not cls._initialized:
            cls.initialize()

        if cls._has_console:
            print(message, file=sys.stderr, flush=True)
            return

        cls._show_message_box(
            title,
            message,
            cls._MB_OK | cls._MB_ICONERROR | cls._MB_SETFOREGROUND,
        )

    @classmethod
    def write_log(cls, message: str) -> None:
        """Schreibt eine Task-Logzeile auf Stdout, sofern eine Konsole verbunden ist."""
        if not cls._initialized:
            cls.initialize()

        if cls._has_console and sys.stdout is not None:
            print(message, file=sys.stdout, flush=True)

    @classmethod
    def _show_message_box(cls, title: str, message: str, flags: int) -> None:
        if os.environ.get("TRP_NO_GUI") == "1" or sys.platform != "win32":
            return

        user32 = ctypes.windll.user32
        if not cls._message_box_configured:
            user32.MessageBoxW.argtypes = [
                wintypes.HWND,
                wintypes.LPCWSTR,
                wintypes.LPCWSTR,
                wintypes.UINT,
            ]
            user32.MessageBoxW.restype = ctypes.c_int
            cls._message_box_configured = True

        user32.MessageBoxW(None, message, title, flags)
