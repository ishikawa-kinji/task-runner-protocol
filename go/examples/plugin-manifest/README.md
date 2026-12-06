# Skriptsprachen & Interpreter per Manifest (`task.<name>.json`)

Über ein kleines JSON-Manifest lassen sich beliebige Interpreter und Skriptsprachen (PowerShell, Python inkl. `.venv`, Node.js, Lua usw.) in den Go-Host einhängen — **ohne** sprachspezifischen Code im Go-Host.

## Manifest-Schema

| Feld | Pflicht | Beschreibung |
| :--- | :---: | :--- |
| `name` | Nein | Task-Name für `trp info` (Standard: aus `task.<name>.json`). |
| `description` | Nein | Beschreibung für `trp info`. Fehlt sie, fragt der Host einmalig `--trp-describe` ab; ist sie gesetzt, startet bei `trp info` gar kein Subprocess. |
| `command` | **Ja** | Aufzurufendes Binary (z. B. `powershell.exe`, `python`, `.\.venv\Scripts\python.exe`). Relative Pfade mit `/` oder `\` werden ab `${manifestDir}` aufgelöst. |
| `args` | Nein | Argumentliste, direkt an `exec.Command` übergeben (ohne `cmd /c`). |
| `workingDir` | Nein | Arbeitsverzeichnis (Standard: `${manifestDir}`). |
| `env` | Nein | Zusätzliche/überschriebene Umgebungsvariablen (Keys case-insensitive unter Windows). |

**Unterstützte Platzhalter** in `command`, `args`, `workingDir` und den Werten von `env`:
- `${manifestDir}` — Verzeichnis, in dem die `task.<name>.json` liegt
- `${hostDir}` — Basisverzeichnis von `trp.exe` / `trpw.exe`

---

## Enthaltenes PowerShell-Beispiel testen

```powershell
# Aus go\ heraus bauen (kopiert task.ps_demo.* nach dist\tasks\ps_demo\):
.\build.ps1 -IncludeManifestExample

# Ausführen:
.\dist\trp.exe info
.\dist\trp.exe "trp://ps_demo?name=Steve&verbose&tag=ps&tag=manifest"
.\dist\trp.exe "trp://ps_demo?fail"
```

---

## Vorlagen für weitere Interpreter

### Python (mit lokaler `.venv` und erzwungenem UTF-8)

```json
{
  "name": "py_tool",
  "description": "Python-Skript in eigener .venv",
  "command": ".\\.venv\\Scripts\\python.exe",
  "args": ["-u", "${manifestDir}\\task.py_tool.py"],
  "workingDir": "${manifestDir}",
  "env": {
    "PYTHONUTF8": "1",
    "PYTHONUNBUFFERED": "1"
  }
}
```

### Node.js / Deno / Lua

```json
{
  "name": "node_tool",
  "description": "Node.js-Subprocess-Plugin",
  "command": "node",
  "args": ["${manifestDir}\\task.node_tool.mjs"],
  "env": {
    "NODE_ENV": "production"
  }
}
```
