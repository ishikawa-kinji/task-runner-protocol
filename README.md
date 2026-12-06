# Task Runner Protocol (TRP) — Drei Sprachen im Architekturvergleich

Dieses Repository demonstriert exemplarisch, wie ein benutzerdefiniertes Windows-URL-Protokoll (`trp://...`) inklusive dynamisch nachladbarer Tasks (`play_video`, `example`), CLI-Diagnose, Registry-Integration (`HKCU` / `HKCR`) und Inno-Setup-7-Installer in **C#**, **Python** und **Go** jeweils **sprachidiomatisch** umgesetzt wird.

> [!NOTE]
> **Hinweis zu den früheren 1:1-C#-Portierungen:** `python/` und `go/` wurden nachträglich auf ihre sprachidiomatischen Entwürfe umgestellt. Die ursprünglichen 1:1-Portierungen der C#-Schichtstruktur bleiben dauerhaft im Commit [`6b177ee`](https://github.com/ishikawa-kinji/task-runner-protocol/tree/6b177eeaee7d53ad3ee5d0b84bcdf9c06f56210534e49eb09147b9f3647501e2) abrufbar (siehe [`python/`](https://github.com/ishikawa-kinji/task-runner-protocol/tree/6b177eeaee7d53ad3ee5d0b84bcdf9c06f56210534e49eb09147b9f3647501e2/python) und [`go/`](https://github.com/ishikawa-kinji/task-runner-protocol/tree/6b177eeaee7d53ad3ee5d0b84bcdf9c06f56210534e49eb09147b9f3647501e2/go) auf GitHub).

## Projektstruktur

```text
task-runner-protocol/
├── build-all.ps1       # Zentrales Build-, Test- & Installer-Skript für alle 3 Varianten
├── test.html           # Browser-Testseite mit trp://-Beispiel-Links
├── old/                # Ursprüngliche LuaRT-Skripte (historische Referenz)
├── csharp/             # .NET 10 Single-File-WinExe + Plugin-DLLs (AssemblyLoadContext)
├── python/             # Idiomatisches Python zipapp (EAFP, ast-Discovery, argparse, logging)
└── go/                 # Idiomatisches Go Subprocess-Design (trp.exe + trpw.exe + task.<name>.exe)
```

---

## Die drei Implementierungen und ihre Herangehensweise

### 1. [C# (.NET 10)](csharp/README.md) — Plugin-DLLs & `AssemblyLoadContext`
- **Ansatz:** Ein kompakter Single-File-`WinExe`-Host (`trp.exe`, ~223 KB Framework-Dependent) prüft per Win32-Handle-Erkennung (`GetStdHandle`/`GetFileType`/`AttachConsole`), ob er im Terminal oder ohne Konsole (per `MessageBoxW`) läuft. Plugins sind isolierte `.NET`-DLLs (`tasks\task.<name>.dll`) über ein collectible `PluginLoadContext` mit Vertrag (`ITrpTask`, `[TrpTask]`) aus `Trp.Abstractions`.
- **Stärken:** Winzige Plugins (~11 KB), starke Typisierung, eigene Abhängigkeitsisolation per `.deps.json`, vollständiges `samples\Task.Example`-SDK-Projekt.

### 2. [Python (`zipapp`)](python/README.md) — EAFP, `ast` & Zero-Build-Plugins
- **Ansatz:** Bündelt den Host als kompaktes `zipapp`-Archiv (`trp.pyzw`, ~12 KB, 0 externe Pakete) mit `trp.ps1`/`trp.cmd` (CLI) und `pythonw.exe` (Browser). Fehler laufen nach EAFP-Prinzip über `TrpError`-Exceptions (`InvalidUrlError`, `TaskNotFoundError`, `TaskExecutionError`, `RegistrationError`), CLI über `argparse`, Logs über `logging`, UI über injizierbare `ConsoleUI`/`MessageBoxUI`. `trp info` liest Beschreibungen statisch per `ast.parse`, ohne Plugin-Code auszuführen; neue Plugins brauchen nur Modul-Docstring + `def run(ctx)`.
- **Stärken:** Zero-Build für neue Tasks (`.py` ablegen genügt), kleinste Codebasis; optionales *Embedded Python* (`dist\runtime\`) wird vom Installer automatisch mitgebündelt.

### 3. [Go (Subprocess)](go/README.md) — Prozessisoliert, sprachoffen & self-contained
- **Ansatz:** Getrennte Entrypoints (`cmd/trp` für Terminal, `cmd/trpw` mit `-H=windowsgui` für Browser) nutzen ein flaches Kernpaket (`internal/trp`) mit `(T, error)` + Sentinel-Errors, `context.Context` (`signal.NotifyContext`), `io.Writer`-Logstreaming, `flag.FlagSet` und injizierbarem `Presenter`. Plugins (`tasks\task.<name>.exe`) sind eigenständige Executables, die per `stdin`/`stdout`-JSON (`pkg/trpsdk`) und `--trp-describe` kommunizieren; zusätzlich erlauben generische Manifeste (`task.<name>.json` inkl. `command`, `args`, `workingDir`, `env`) das direkte Einbinden beliebiger Interpreter.
- **Stärken:** Komplett `CGO_ENABLED=0` ohne Runtime-Installation, saubere Terminal- und Browser-UX, sprachoffenes JSON-Subprocess-Protokoll (demonstriert durch das C#-Plugin-Beispiel unter [go/examples/plugin-csharp/](go/examples/plugin-csharp/README.md) sowie das PowerShell-Manifest-Beispiel unter [go/examples/plugin-manifest/](go/examples/plugin-manifest/README.md)).

---

## Architekturvergleich

| Merkmal | [C# (.NET 10)](csharp/README.md) | [Python (`zipapp`)](python/README.md) | [Go (Subprocess)](go/README.md) |
| :--- | :--- | :--- | :--- |
| **Host-Binary** | `trp.exe` (`WinExe`) | `trp.pyzw` + `trp.ps1`/`trp.cmd` + `pythonw.exe` | `trp.exe` (CLI) + `trpw.exe` (GUI) |
| **Plugin-Format** | `tasks\task.<name>.dll` | `tasks\task.<name>.py` (`def run(ctx)`) | `tasks\task.<name>.exe` (`stdin`/`stdout`-JSON) |
| **Fehlerfluss** | `TryParse` + `TaskResult` | `TrpError`-Exceptions (EAFP) | `(T, error)` + `trpsdk.ExitError` |
| **Abhängigkeiten** | .NET 10 Desktop Runtime (o. Self-Contained) | Python 3.11+ (o. `dist\runtime\`) | Keine (`CGO_ENABLED=0`, nativ self-contained) |
| **Installer** | [csharp/installer/trp.iss](csharp/installer/trp.iss) | [python/installer/trp.iss](python/installer/trp.iss) | [go/installer/trp.iss](go/installer/trp.iss) |

Alle drei Installer unterstützen gleichermaßen **Benutzer- (`HKCU` + `%LOCALAPPDATA%\Programs`)** und **System-Installation (`HKLM` + `Program Files`)**, wählbare Komponenten (`core`, `playvideo`, `samples`) sowie den optionalen `PATH`-Eintrag inklusive sauberer Deinstallation.

---

## Alles bauen, testen & paketieren

```powershell
# Alle drei Implementierungen bauen, testen und als Inno-Setup-7-Installer erzeugen:
.\build-all.ps1

# Einzelne Sprache auswählen oder Schritte überspringen:
.\build-all.ps1 -Target Go
.\build-all.ps1 -Target CSharp,Python -SkipTests
.\build-all.ps1 -Target Python -PythonInstallerMode SystemPython
```

Die fertigen Pakete landen jeweils lokal unter `dist\` (von Git ignoriert):
- `csharp\dist\installer\trp-csharp-setup-1.0.0.exe`
- `python\dist\installer\trp-python-setup-1.0.0.exe`
- `go\dist\installer\trp-go-setup-1.0.0.exe`

Browser-Tests für registrierte Handler lassen sich direkt über [test.html](test.html) anstoßen.
