# Task Runner Protocol (TRP) — Python-Implementierung (`zipapp`)

Dieser Ordner enthält die reine Standardbibliothek-Implementierung von TRP auf Basis von Python `zipapp` (`.pyzw`), komplett unabhängig von den C#- und Go-Varianten im Repository.

## Konzept: „2- bis 3-Dateien-Look“ ohne PyInstaller

Statt einer großen PyInstaller-`.exe` wird das Host-Paket `src/trp/` über das eingebaute Python-Modul `zipapp` in eine einzige kompakte Archivdatei `trp.pyzw` verpackt:

```text
dist/
├── trp.pyzw               # Kompletter Host (ca. 13 KB, 0 externe Abhängigkeiten)
├── trp.ps1                # CLI-Wrapper für PowerShell (übergibt &-URLs unverändert)
├── trp.cmd                # CLI-Wrapper für cmd.exe / Windows-PATH
└── tasks/
    ├── task.play_video.py # Direkt editierbares Plugin (Portierung von PlayVideoTask)
    └── task.example.py    # Klassenbasiertes Beispiel-Plugin
```

- **Terminal-Aufrufe (`trp info`, `trp register`):** In PowerShell greift bevorzugt `trp.ps1`, in `cmd.exe` `trp.cmd`. Dadurch bleibt `trp "trp://example?name=Steve&verbose"` auch in PowerShell sauber, weil `cmd.exe` ein unquotiertes `&` nicht fälschlich als Befehlstrenner interpretiert. Beide Launcher starten `python.exe` mit `trp.pyzw` synchron im Terminal, ohne `WinExe`-Prompt-Problem.
- **Browser-/URL-Start (`trp://...`):** `trp register` trägt `"<pfad>\pythonw.exe" "<pfad>\trp.pyzw" "%1"` in die Registry ein (`HKCU` Standard, `--system` für `HKCR`). Da `pythonw.exe` ohne Konsolenfenster läuft, blitzt kein Terminal auf; Meldungen erscheinen per Win32 `MessageBoxW`.
- **Optional ohne globales Python:** Legt man ein offizielles *Windows Embeddable Python Package* in `dist\runtime\python.exe` ab, nutzen `trp.ps1` und `trp.cmd` dieses automatisch vorrangig.

## Bauen, Testen & Installer erstellen

```powershell
# zipapp-Distribution bauen + Tests + Inno-Setup-Installer (erstellt dist/)
.\build.ps1 -RunTests -BuildInstaller

# Nur Installer neu bauen (Auto, SystemPython oder EmbeddedRuntime)
.\installer\build-installer.ps1 -Mode Auto

# Tests direkt ausführen
C:\Apps\Python314\python.exe -m unittest discover -s tests -v

# CLI testen (PowerShell)
.\dist\trp.ps1 info
.\dist\trp.ps1 "trp://example?name=Steve&verbose"

# CLI testen (cmd.exe)
cmd /c '.\dist\trp.cmd "trp://example?name=Steve&verbose"'
```

> [!NOTE]
> Die Root-Datei `.gitignore` hält `dist/` und `__pycache__/` aus Git heraus. Ist unter `dist\runtime\` ein Windows Embeddable Python Package abgelegt, bündelt der Installer (`-Mode Auto` oder `-Mode EmbeddedRuntime`) diese Runtime automatisch mit.

## Eigene Plugins schreiben

Plugins werden automatisch in `<Basisverzeichnis>\task.<name>.py`, `<Basisverzeichnis>\tasks\task.<name>.py` oder `<Basisverzeichnis>\tasks\<name>\task.<name>.py` gesucht. Da `trp.pyzw` auf `sys.path[0]` liegt, kann jedes Plugin direkt `from trp import TaskContext, TaskResult, trp_task` importieren.

### Variante 1: Funktion (`run`)

```python
from trp import TaskContext, TaskResult, trp_task

@trp_task("mein_task", description="Kurze Beschreibung")
def run(ctx: TaskContext) -> TaskResult:
    name = ctx.get_arg("name", "Welt")
    return TaskResult.ok(f"Hallo, {name}!")
```

### Variante 2: Klasse (`execute`)

```python
from trp import TaskContext, TaskResult, trp_task

@trp_task("mein_task", description="Kurze Beschreibung")
class MeinTask:
    def execute(self, context: TaskContext) -> TaskResult:
        if context.get_bool_arg("dry_run"):
            context.log("Dry-Run aktiv")
        return TaskResult.ok()
```
