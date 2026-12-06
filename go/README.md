# Task Runner Protocol (TRP) — Go-Implementierung (Subprocess-EXEs)

Dieser Ordner enthält die Go-Implementierung von TRP auf Basis **eigenständiger Subprocess-Plugins** (`task.<name>.exe`) ohne CGO und ohne externe Go-Module — komplett unabhängig von den C#- und Python-Varianten im Repository.

## Architektur: `trp.exe` + `trpw.exe` + `task.<name>.exe`

```text
dist/
├── trp.exe                  # Terminal-CLI (Console-Subsystem, kein Enter-Redraw-Problem)
├── trpw.exe                 # Protokoll-Handler für Browser (GUI-Subsystem, kein Konsolen-Flash)
└── tasks/
    ├── task.play_video.exe  # Eigenständiges Subprocess-Plugin (Portierung von PlayVideoTask)
    └── task.example.exe     # Beispiel-Plugin über pkg/trpsdk
```

- **CLI vs. Browser sauber getrennt:** Beide Binaries stammen aus demselben Quellcode (`cmd/trp`). `trp.exe` läuft normal im Terminal; `trp register` trägt bevorzugt die nebenliegende `trpw.exe` in der Windows-Registry ein (`HKCU` Standard, `--system` für `HKCR`), sodass Browser-Aufrufe (`trp://...`) niemals ein Terminal-Fenster aufblitzen lassen und Fehler per `MessageBoxW` melden.
- **Zero-Dependency:** Alle Windows-APIs (Registry, `MessageBoxW`, `IsUserAnAdmin`, `CREATE_NO_WINDOW`) nutzen ausschließlich die Go-Standardbibliothek (`syscall`).

## Subprocess-Protokoll (`stdin` / `stdout` / `stderr`)

1. **Discovery (`trp info`):** Der Host startet gefundene `task.*.exe` (in `.`, `tasks\`, `tasks\<name>\`) mit `--trp-describe` und liest JSON von `stdout`:
   ```json
   { "name": "example", "description": "..." }
   ```
2. **Ausführung (`trp://task?args`):**
   - `trp.exe` / `trpw.exe` startet `task.<name>.exe` versteckt (`CREATE_NO_WINDOW`) und sendet den `Context` als JSON über **`stdin`**.
   - Logzeilen schreibt das Plugin zeilenweise auf **`stderr`** (werden live gestreamt).
   - Das Ergebnis liefert das Plugin als JSON `{ "status": 0, "message": "..." }` auf **`stdout`**.

## Bauen, Testen & Installer erstellen

```powershell
# Komplettes dist/-Paket bauen + Tests + Inno-Setup-Installer
.\build.ps1 -RunTests -BuildInstaller

# Nur Installer neu bauen
.\installer\build-installer.ps1

# Alle Unit- und E2E-Tests ausführen
go test -v ./...

# CLI testen
.\dist\trp.exe info
.\dist\trp.exe "trp://example?name=Steve&verbose"
```

## Eigenes Go-Plugin schreiben (`pkg/trpsdk`)

```go
package main

import "trp/pkg/trpsdk"

func main() {
	trpsdk.Run("mein_task", "Kurze Beschreibung", func(ctx trpsdk.Context) trpsdk.Result {
		name := ctx.ArgOr("name", "Welt")
		if ctx.BoolArg("verbose") {
			ctx.Logf("Aufgerufen mit %s", ctx.RawURL)
		}
		return trpsdk.Ok("Hallo, " + name + "!")
	})
}
```

Anschließend kompilieren und in `dist\tasks\task.mein_task.exe` ablegen:

```powershell
go build -trimpath -ldflags="-s -w" -o .\dist\tasks\task.mein_task.exe .\mein_plugin
```
