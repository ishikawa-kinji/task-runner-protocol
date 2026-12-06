# Task Runner Protocol (TRP) — Idiomatische Go-Implementierung

Diese Variante setzt denselben Funktionsumfang wie [../go/](../go/README.md) bewusst nach Go-Konventionen statt nach der C#-Schichtstruktur um.

## Was hier anders gelöst ist als im 1:1-Port (`go/`)

- **Ein kohärentes Kernpaket (`internal/trp`):** `url.go`, `runner.go`, `registry_windows.go`, `presenter_windows.go` und `cli.go` liegen zusammen statt in sechs künstlich getrennten Mini-Paketen. `ParseURL` liefert direkt `trpsdk.Request` statt eines doppelten Zwischen-DTOs.
- **Idiomatische Fehler & Sentinel-Errors:** `(T, error)` mit `ErrInvalidURL`, `ErrAdminRequired`, `ErrTaskNotFound` und `trpsdk.ExitError` (`errors.Is` / `errors.As`) ersetzen C#-ähnliche `Result`-Structs.
- **`context.Context` & `io.Writer` statt Callbacks:** `signal.NotifyContext` wird bis in `exec.CommandContext` durchgereicht; Plugin-Logs fließen direkt über `cmd.Stderr = presenter.LogWriter()` ohne manuelle Scanner-Goroutine.
- **Injizierbares `Presenter`-Interface:** `ConsolePresenter` vs. `MessageBoxPresenter` macht `App.Run(...)` komplett in-process ohne globale Zustandsvariablen testbar.
- **Stdlib-Tools & getrennte Entrypoints:** `flag.NewFlagSet` parst Subcommand-Flags; `cmd/trp` und `cmd/trpw` trennen CLI- und GUI-Binary sauber per Code statt per `-ldflags -X`.
- **Mehrfach-Parameter:** `trpsdk.Request.Values` (`map[string][]string`) unterstützt wie `net/url.Values` auch wiederholte Parameter (`?tag=go&tag=idiomatic`).

## Bauen & Testen

```powershell
# Binaries bauen und alle Tests ausführen
.\build.ps1 -RunTests

# CLI testen
.\dist\trp.exe info
.\dist\trp.exe "trp://example?name=Steve&verbose&tag=go&tag=idiomatic"
```
