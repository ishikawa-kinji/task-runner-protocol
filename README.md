# Task Runner Protocol (TRP) — Drei Sprachen & idiomatische Varianten

Dieses Repository zeigt exemplarisch, wie ein benutzerdefiniertes Windows-URL-Protokoll (`trp://...`) inklusive dynamisch nachladbarer Tasks (`play_video`, `example`), CLI-Diagnose, Registry-Integration (`HKCU` / `HKCR`) und optionaler Inno-Setup-7-Installer in **C#**, **Python** und **Go** umgesetzt wird — sowohl als direkter Architekturvergleich (1:1-Portierungen vom C#-Entwurf) als auch in bewusst **sprachidiomatischen** Varianten.

## Projektstruktur

```text
task-runner-protocol/
├── build-all.ps1       # Zentrales Build-, Test- & Installer-Skript für csharp/, python/, go/
├── test.html           # Browser-Testseite mit trp://-Beispiel-Links
├── old/                # Ursprüngliche LuaRT-Skripte (historische Referenz)
├── csharp/             # Produktive .NET-10-Referenzimplementierung
├── python/             # Python zipapp (1:1-Architekturport von C#)
├── python-idiomatic/   # Python zipapp (idiomatisch: EAFP, ast, logging, argparse)
├── go/                 # Go Subprocess-Architektur (1:1-Architekturport von C#)
└── go-idiomatic/       # Go Subprocess-Architektur (idiomatisch: flaches Paket, error, io.Writer)
```

---

## Die Implementierungen im Überblick

### 1. [C# (.NET 10)](csharp/README.md) — Ausgangspunkt & Referenzarchitektur
- **Ansatz:** Ein kompakter Single-File-`WinExe`-Host (`trp.exe`, ~223 KB Framework-Dependent) erkennt beim Start per Win32-Handle-Prüfung (`GetStdHandle`/`GetFileType`/`AttachConsole`), ob er aus einem Terminal oder per `MessageBoxW` aus dem Browser gestartet wurde. Tasks werden als isolierte `.NET`-DLLs (`tasks\task.<name>.dll`) über `AssemblyLoadContext` dynamisch nachgeladen und durch `ITrpTask` + `[TrpTask]` beschrieben.
- **Besonderheiten:** Kleinste Plugins (~11 KB), starke Typisierung, eigenes `samples\Task.Example`-SDK-Projekt sowie Inno-Setup-7-Installer ([csharp/installer/trp.iss](csharp/installer/trp.iss)).

### 2. [Python (`zipapp`, C#-Port)](python/README.md) — 1:1-Portierung der Struktur
- **Ansatz:** Überträgt die C#-Architektur (Schichten `protocol`, `plugins`, `registration`, `ui`, `cli`, `TryParse`-Tupel, `NativeUi`-Klasse, Dekorator `@trp_task` + Klassen-/Funktions-Loader) direkt auf die Python-Standardbibliothek und bündelt den Host als kompaktes `zipapp`-Archiv (`trp.pyzw`, ~13 KB) samt `trp.ps1`/`trp.cmd`-Wrapper und `pythonw.exe` für fensterlose Browser-Starts.
- **Besonderheiten:** Zero-Build für Plugins (`.py` ablegen genügt) plus Inno-Setup-7-Installer ([python/installer/trp.iss](python/installer/trp.iss)) mit automatischer Bündelung eines optionalen *Embedded Python* (`dist\runtime\`).

### 3. [Python Idiomatic (`python-idiomatic/`)](python-idiomatic/README.md) — EAFP, `ast` & Standardbibliothek
- **Ansatz:** Löst dieselbe Aufgabe nach Python-Konventionen: `TrpError`-Exceptions (*EAFP*) statt `TryParse`-Tupeln, genau ein klarer Plugin-Vertrag (`def run(ctx)` + Modul-Docstring), statische und komplett nebenwirkungsfreie Plugin-Erkennung per `ast.parse` bei `trp info`, echtes `logging` statt Callback, `argparse`, injizierbare `UI`-Objekte (`ConsoleUI`/`MessageBoxUI`) ohne globalen Zustand sowie `pyproject.toml`.

### 4. [Go (Subprocess, C#-Port)](go/README.md) — 1:1-Portierung auf Subprocess-EXEs
- **Ansatz:** Da Go unter Windows keine nativen In-Process-Plugins unterstützt, kommuniziert der Host (`trp.exe` für Terminal, `trpw.exe` per `-ldflags -H=windowsgui` für Browser) mit eigenständigen Plugin-Binaries (`tasks\task.<name>.exe`) über `stdin`/`stdout`-JSON, `stderr`-Logstreaming und `--trp-describe`. Die interne Paketstruktur spiegelt dabei noch die C#-Schichten und `Result`-Structs wider.
- **Besonderheiten:** Vollständig `CGO_ENABLED=0` ohne Laufzeitumgebung, sprachoffenes Plugin-Protokoll und Inno-Setup-7-Installer ([go/installer/trp.iss](go/installer/trp.iss)).

### 5. [Go Idiomatic (`go-idiomatic/`)](go-idiomatic/README.md) — Flache Pakete, `error` & `io.Writer`
- **Ansatz:** Streicht die künstlichen Schichtgrenzen zugunsten eines einzigen kohärenten Kernpakets (`internal/trp`), gibt idiomatisch `(T, error)` mit Sentinel-Errors (`ErrInvalidURL`, `ErrAdminRequired`, `ErrTaskNotFound`) und `trpsdk.ExitError` zurück, streamt Logs direkt über `cmd.Stderr = io.Writer`, reicht `context.Context` (`signal.NotifyContext`) bis in Kindprozesse durch, injiziert ein `Presenter`-Interface, nutzt `flag.FlagSet` und trennt `cmd/trp` sowie `cmd/trpw` sauber als eigene Entrypoints.

---

## Architekturvergleich (kompakt)

| Merkmal | `csharp/` | `python/` / `python-idiomatic/` | `go/` / `go-idiomatic/` |
| :--- | :--- | :--- | :--- |
| **Host-Binary** | `trp.exe` (`WinExe`) | `trp.pyzw` + `trp.ps1`/`trp.cmd` + `pythonw.exe` | `trp.exe` (CLI) + `trpw.exe` (GUI) |
| **Plugin-Format** | `task.<name>.dll` | `task.<name>.py` | `task.<name>.exe` (`stdin`/`stdout`-JSON) |
| **Abhängigkeiten** | .NET 10 Runtime (o. Self-Contained) | Python 3.11+ (o. `dist\runtime\`) | Keine (`CGO_ENABLED=0`) |
| **Installer** | [csharp/installer/trp.iss](csharp/installer/trp.iss) | [python/installer/trp.iss](python/installer/trp.iss) | [go/installer/trp.iss](go/installer/trp.iss) |

---

## Bauen & Testen

```powershell
# Produktive & Port-Varianten komplett bauen, testen und als Inno-Setup-7-Installer paketieren:
.\build-all.ps1

# Einzelne Targets über build-all.ps1:
.\build-all.ps1 -Target Go
.\build-all.ps1 -Target CSharp,Python -SkipTests

# Sprachidiomatische Varianten direkt bauen & testen:
.\go-idiomatic\build.ps1 -RunTests
.\python-idiomatic\build.ps1 -RunTests
```

Browser-Tests für registrierte Handler lassen sich direkt über [test.html](test.html) anstoßen.
