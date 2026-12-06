# Task Runner Protocol (TRP) — Python-Implementierung (`zipapp`)

Idiomatische Python-Implementierung (Python 3.11+, 0 externe Abhängigkeiten) auf Basis von `zipapp` (`.pyzw`), *EAFP*-Exceptions, `ast`-Discovery, `argparse` und `logging`.

## Architektur & idiomatische Designentscheidungen

```text
dist/
├── trp.pyzw               # Kompletter Host (ca. 12 KB, 0 externe Abhängigkeiten)
├── trp.ps1                # CLI-Wrapper für PowerShell (übergibt &-URLs unverändert)
├── trp.cmd                # CLI-Wrapper für cmd.exe / Windows-PATH
├── runtime/               # Optional: Windows Embeddable Python (wird vom Installer gebündelt)
├── installer/trp-python-setup-1.0.0.exe
└── tasks/
    ├── task.play_video.py # Direkt editierbares Plugin (Portierung von PlayVideoTask)
    └── task.example.py    # Beispiel-Plugin nach der run(ctx)-Konvention
```

- **EAFP statt `TryParse`-Tupeln:** `parse_url`, `resolve_plugin_path` und `register_protocol` liefern direkt den Wert oder lösen `TrpError`-Exceptions (`InvalidUrlError`, `TaskNotFoundError`, `TaskExecutionError`, `RegistrationError`) aus — zentral gefangen in `cli.py`.
- **Nebenwirkungsfreie `ast`-Discovery:** `trp info` liest Modul-Docstrings und prüft per `ast.parse` auf `def run(ctx)`, ohne beim Auflisten Plugin-Code auszuführen.
- **Ein klarer Plugin-Vertrag:** Jede `task.<name>.py` braucht lediglich einen optionalen Modul-Docstring und `def run(ctx: TaskContext) -> int | str | None:`.
- **Injizierbare UI & `logging`:** `ConsoleUI` und `MessageBoxUI` testen ohne globalen Zustand; Logs laufen über `ctx.logger` (`logging.Logger`).

## Bauen, Testen & Installer erstellen

```powershell
# zipapp-Distribution bauen + Tests + Inno-Setup-Installer
.\build.ps1 -RunTests -BuildInstaller

# Nur Installer neu bauen (Auto, SystemPython oder EmbeddedRuntime)
.\installer\build-installer.ps1 -Mode Auto

# Tests direkt ausführen
C:\Apps\Python314\python.exe -m unittest discover -s tests -v

# CLI testen
.\dist\trp.ps1 info
.\dist\trp.ps1 "trp://example?name=Steve&verbose&tag=py&tag=cli"
```

## Eigenes Plugin schreiben

```python
"""Kurze Beschreibung für trp info."""

from trp import TaskContext

def run(ctx: TaskContext) -> str:
    name = ctx.arg("name", "Welt")
    if ctx.bool_arg("verbose"):
        ctx.logger.info("Aufgerufen mit %s", ctx.raw_url)
    return f"Hallo, {name}!"
```
