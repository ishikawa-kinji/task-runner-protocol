# Task Runner Protocol (TRP) — Drei Sprachen im Architekturvergleich

Dieses Repository demonstriert exemplarisch, wie ein benutzerdefiniertes Windows-URL-Protokoll (`trp://...`) inklusive dynamisch nachladbarer Tasks (`play_video`, `example`), CLI-Diagnose, Registry-Integration (`HKCU` / `HKCR`) und Inno-Setup-7-Installer in **C#**, **Python** und **Go** umgesetzt werden kann.

## Projektstruktur

```text
task-runner-protocol/
├── build-all.ps1       # Zentrales Build-, Test- & Installer-Skript für alle 3 Varianten
├── test.html           # Browser-Testseite mit trp://-Beispiel-Links
├── old/                # Ursprüngliche LuaRT-Skripte (Referenz / Archiv)
├── csharp/             # .NET 10 Single-File-WinExe + Plugin-DLLs (AssemblyLoadContext)
├── python/             # Python zipapp (.pyzw) + PowerShell/CMD-Wrapper + .py-Plugins
└── go/                 # Go Subprocess-Architektur (trp.exe + trpw.exe + task.<name>.exe)
```

## Architekturvergleich

| Merkmal | [C# (.NET 10)](csharp/README.md) | [Python (`zipapp`)](python/README.md) | [Go (Subprocess)](go/README.md) |
| :--- | :--- | :--- | :--- |
| **Host-Binary** | `trp.exe` (`WinExe`, `AttachConsole` + `MessageBoxW`) | `trp.pyzw` + `trp.ps1` / `trp.cmd` + `pythonw.exe` | `trp.exe` (CLI) + `trpw.exe` (Browser-GUI) |
| **Plugin-Format** | `tasks\task.<name>.dll` (`AssemblyLoadContext`) | `tasks\task.<name>.py` (`importlib`) | `tasks\task.<name>.exe` (`stdin`/`stdout`-JSON) |
| **Abhängigkeiten** | .NET 10 Desktop Runtime (oder Self-Contained) | Python 3.11+ (oder `dist\runtime\` Embeddable) | Keine (`CGO_ENABLED=0`, nativ self-contained) |
| **Plugin-Workflow** | Typsicher, braucht `dotnet publish` | Zero-Build (`.py` ablegen & sofort nutzen) | Sprachoffen, braucht `go build` |
| **Installer** | [csharp/installer/trp.iss](csharp/installer/trp.iss) | [python/installer/trp.iss](python/installer/trp.iss) | [go/installer/trp.iss](go/installer/trp.iss) |

Alle drei Installer unterstützen gleichermaßen **Benutzer- (`HKCU` + `%LOCALAPPDATA%\Programs`)** und **System-Installation (`HKLM` + `Program Files`)**, wählbare Komponenten (`core`, `playvideo`, `samples`) sowie den optionalen `PATH`-Eintrag inklusive sauberer Deinstallation.

## Alles bauen, testen & paketieren

```powershell
# Alle drei Implementierungen bauen, testen und als Inno-Setup-7-Installer erzeugen
.\build-all.ps1

# Einzelne Sprache auswählen oder Schritte überspringen
.\build-all.ps1 -Target Go
.\build-all.ps1 -Target CSharp,Python -SkipTests
.\build-all.ps1 -Target Python -PythonInstallerMode SystemPython
```

Die fertigen Pakete landen jeweils im lokalen `dist\`-Ordner (von Git ignoriert):
- `csharp\dist\installer\trp-csharp-setup-1.0.0.exe`
- `python\dist\installer\trp-python-setup-1.0.0.exe`
- `go\dist\installer\trp-go-setup-1.0.0.exe`

## Weiterführende Dokumentation

- [C#-Implementierung (.NET 10)](csharp/README.md)
- [Python-Implementierung (`zipapp`)](python/README.md)
- [Go-Implementierung (Subprocess-EXEs)](go/README.md)
- Browser-Testseite: [test.html](test.html)
