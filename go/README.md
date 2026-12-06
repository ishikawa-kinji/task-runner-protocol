# Task Runner Protocol (TRP) — Go-Implementierung (Subprocess-EXEs)

Idiomatische Go-Implementierung von TRP auf Basis **eigenständiger Subprocess-Plugins** (`task.<name>.exe`) ohne CGO und ohne externe Go-Module.

## Architektur & idiomatische Designentscheidungen

```text
dist/
├── trp.exe                  # Terminal-CLI (cmd/trp, ConsolePresenter)
├── trpw.exe                 # Browser-Handler (cmd/trpw, -H=windowsgui, MessageBoxPresenter)
├── installer/trp-go-setup-1.0.0.exe
└── tasks/
    ├── task.play_video.exe  # Eigenständiges Subprocess-Plugin (Portierung von PlayVideoTask)
    └── task.example.exe     # Beispiel-Plugin über pkg/trpsdk
```

- **Flaches Kernpaket (`internal/trp`):** Bündelt URL-Parser (`url.go`), Registry (`registry_windows.go`), Ausgabe (`presenter_windows.go`), Plugin-Runner (`runner.go`) und CLI (`cli.go`) ohne künstliche Schichtgrenzen. `ParseURL` liefert direkt `trpsdk.Request`.
- **Fehler & Lebenszyklus:** `(T, error)` mit Sentinel-Errors (`ErrInvalidURL`, `ErrAdminRequired`, `ErrTaskNotFound`) und `trpsdk.ExitError` (`errors.Is`/`errors.As`), kombiniert mit `context.Context` (`signal.NotifyContext`) bis in Kindprozesse.
- **Direkte Streams & injizierbare UI:** Logs laufen über `cmd.Stderr = presenter.LogWriter()` ohne manuelle Scanner-Goroutine; `Presenter` (`ConsolePresenter` vs. `MessageBoxPresenter`) erlaubt reine In-Process-Tests.
- **Saubere Binaries & Flags:** `flag.NewFlagSet` für `--system`/`-s`; separate Entrypoints `cmd/trp` und `cmd/trpw` ohne `-ldflags -X`-Workaround.

## Bauen, Testen & Installer erstellen

```powershell
# Komplettes dist/-Paket bauen + Tests + Inno-Setup-Installer
.\build.ps1 -RunTests -BuildInstaller

# Optional inklusive sprachoffenem C#-Subprocess-Plugin (task.csharp_demo.exe):
.\build.ps1 -IncludeCSharpExample -RunTests

# Optional inklusive sprachneutralem PowerShell-Manifest-Beispiel (task.ps_demo.json):
.\build.ps1 -IncludeManifestExample -RunTests

# Nur Installer neu bauen
.\installer\build-installer.ps1

# Alle Unit- und E2E-Tests ausführen
go test -v ./...

# CLI testen
.\dist\trp.exe info
.\dist\trp.exe "trp://example?name=Steve&verbose&tag=go&tag=cli"
```

## Eigenes Go-Plugin schreiben (`pkg/trpsdk`)

```go
package main

import (
	"context"
	"trp/pkg/trpsdk"
)

func main() {
	trpsdk.Run("mein_task", "Kurze Beschreibung", func(ctx context.Context, req trpsdk.Request) (string, error) {
		name := req.ArgOr("name", "Welt")
		if req.BoolArg("verbose") {
			req.Logf("Aufgerufen mit %s", req.RawURL)
		}
		return "Hallo, " + name + "!", nil
	})
}
```

## Sprachoffene Plugins & Interpreter per Manifest (`task.<name>.json`)

Da die Kommunikation ausschließlich über `--trp-describe`, `stdin`/`stdout`-JSON und `stderr` läuft, muss ein Plugin nicht in Go geschrieben sein:
- **Kompiliertes Fremd-Binary (C#):** Ein kommentiertes `.NET-10`-Beispiel (null Abhängigkeiten) liegt unter [examples/plugin-csharp/README.md](examples/plugin-csharp/README.md).
- **Skriptsprachen & Interpreter per Manifest (`task.<name>.json`):** Beliebige Interpreter (PowerShell, Python inkl. `.venv`, Node.js, Lua) lassen sich sprachneutral per JSON-Manifest (`name`, `description`, `command`, `args`, `workingDir`, `env` inklusive `${manifestDir}`/`${hostDir}`) einbinden — direkt lauffähig demonstriert unter [examples/plugin-manifest/README.md](examples/plugin-manifest/README.md).
