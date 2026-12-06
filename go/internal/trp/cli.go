package trp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"trp/pkg/trpsdk"
)

// Version beschreibt die aktuelle Version der idiomatischen Go-Variante.
const Version = "0.1.0"

// App kapselt Pfade und Presenter für den CLI- und Protokoll-Dispatcher.
type App struct {
	ExePath   string
	BaseDir   string
	Presenter Presenter
}

// Run wertet Argumente über flag.FlagSet / Subcommands aus und gibt den Exit-Code zurück.
func (a App) Run(ctx context.Context, args []string) int {
	presenter := a.Presenter
	if presenter == nil {
		presenter = ConsolePresenter{Out: os.Stdout, Err: os.Stderr}
	}

	exePath, baseDir := a.resolvePaths()

	if len(args) == 0 || isHelpCommand(args[0]) {
		presenter.Info("TRP - Hilfe", buildHelpText())
		return 0
	}

	switch strings.ToLower(args[0]) {
	case "info":
		presenter.Info("TRP - Info", buildInfoReport(ctx, exePath, baseDir, presenter))
		return 0

	case "register":
		systemWide, err := parseSystemFlag("register", args[1:])
		if err != nil {
			presenter.Error("TRP - Registrierungsfehler", err.Error())
			return 1
		}
		msg, err := RegisterProtocol(systemWide, exePath)
		if err != nil {
			presenter.Error("TRP - Registrierungsfehler", err.Error())
			return 1
		}
		presenter.Info("TRP - Registrierung", msg)
		return 0

	case "unregister":
		systemWide, err := parseSystemFlag("unregister", args[1:])
		if err != nil {
			presenter.Error("TRP - Fehler beim Entfernen", err.Error())
			return 1
		}
		msg, err := UnregisterProtocol(systemWide)
		if err != nil {
			presenter.Error("TRP - Fehler beim Entfernen", err.Error())
			return 1
		}
		presenter.Info("TRP - Registrierung entfernt", msg)
		return 0
	}

	req, err := ParseURL(args[0], baseDir)
	if err != nil {
		presenter.Error("TRP - Ungültige URL", err.Error())
		return 1
	}

	msg, err := Execute(ctx, req, baseDir, presenter.LogWriter())
	if err != nil {
		code := 1
		var exitErr *trpsdk.ExitError
		if errors.As(err, &exitErr) && exitErr.Code != 0 {
			code = exitErr.Code
		}
		presenter.Error(fmt.Sprintf("TRP - Task-Fehler (%s)", req.TaskName), err.Error())
		return code
	}

	if strings.TrimSpace(msg) != "" {
		// Bei reinen Konsolen-/Redirect-Läufen Abschlussmeldung auf den Log-Stream schreiben.
		if _, ok := presenter.(MessageBoxPresenter); !ok {
			_, _ = fmt.Fprintln(presenter.LogWriter(), msg)
		}
	}

	return 0
}

func (a App) resolvePaths() (string, string) {
	exePath := strings.TrimSpace(a.ExePath)
	if exePath == "" {
		if resolved, err := os.Executable(); err == nil {
			exePath = resolved
		}
	}

	baseDir := strings.TrimSpace(a.BaseDir)
	if baseDir == "" && exePath != "" {
		baseDir = filepath.Dir(exePath)
	}
	if baseDir == "" {
		if wd, err := os.Getwd(); err == nil {
			baseDir = wd
		}
	}

	if absBase, err := filepath.Abs(baseDir); err == nil {
		baseDir = filepath.Clean(absBase)
	}
	if exePath != "" {
		if absExe, err := filepath.Abs(exePath); err == nil {
			exePath = filepath.Clean(absExe)
		}
	}
	return exePath, baseDir
}

func parseSystemFlag(cmdName string, extraArgs []string) (bool, error) {
	fs := flag.NewFlagSet(cmdName, flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var systemWide bool
	fs.BoolVar(&systemWide, "system", false, "systemweit in HKEY_CLASSES_ROOT")
	fs.BoolVar(&systemWide, "s", false, "systemweit in HKEY_CLASSES_ROOT")

	if err := fs.Parse(extraArgs); err != nil {
		return false, fmt.Errorf("ungültige Optionen für '%s': %w", cmdName, err)
	}
	return systemWide, nil
}

func isHelpCommand(command string) bool {
	return strings.EqualFold(command, "help") ||
		strings.EqualFold(command, "-h") ||
		strings.EqualFold(command, "--help") ||
		command == "/?"
}

func buildHelpText() string {
	return strings.Join([]string{
		fmt.Sprintf("Task Runner Protocol (TRP) - Idiomatic Go v%s", Version),
		"",
		"Verwendung:",
		"  trp.exe info                    Status, Suchpfade und gefundene Task-Plugins anzeigen",
		"  trp.exe register [--system]     trp://-Protokoll registrieren (Standard: HKCU, --system: HKCR)",
		"  trp.exe unregister [--system]   trp://-Registrierung wieder entfernen",
		"  trp.exe <trp://task?args>       Task ausführen",
		"  trp.exe help                    Diese Hilfe anzeigen",
	}, "\n")
}

func buildInfoReport(ctx context.Context, exePath, baseDir string, presenter Presenter) string {
	handlerExe := ResolveHandlerExecutable(exePath)
	expectedCmd, err := FormatExecutionCommand(handlerExe)
	if err != nil {
		expectedCmd = "(unbekannt)"
	}

	status := GetRegistrationStatus()
	searchDirs := GetSearchDirectories(baseDir)
	plugins := Discover(ctx, baseDir)

	lines := []string{
		fmt.Sprintf("Task Runner Protocol (TRP) - Systeminfo (Idiomatic Go v%s)", Version),
		"===========================================================",
		fmt.Sprintf("Protokoll:          %s://", DefaultProtocol),
		fmt.Sprintf("Binary-Modus:       %s", presenter.ModeLabel()),
		fmt.Sprintf("Aktuelle Binary:    %s", exePath),
		fmt.Sprintf("Protokoll-Handler:  %s", handlerExe),
		fmt.Sprintf("Basisverzeichnis:   %s", baseDir),
		"",
		"Registrierungsstatus:",
		fmt.Sprintf("  HKCU (Benutzer):  %s", formatRegistrationState(status.UserCommand, expectedCmd)),
		fmt.Sprintf("  HKLM (System):    %s", formatRegistrationState(status.MachineCommand, expectedCmd)),
		"",
		"Suchpfade für Task-Plugins (task.<name>.exe / task.<name>.json):",
	}

	for _, dir := range searchDirs {
		lines = append(lines, "  - "+dir)
	}
	lines = append(lines, "  - "+filepath.Join(baseDir, "tasks", "<name>", "task.<name>.exe / .json"))
	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf("Gefundene Tasks (%d):", len(plugins)))

	if len(plugins) == 0 {
		lines = append(lines, "  (keine task.*.exe / task.*.json gefunden)")
	} else {
		for _, plugin := range plugins {
			switch {
			case plugin.Err != nil:
				lines = append(lines, fmt.Sprintf("  - %s [FEHLER: %v] (%s)", plugin.TaskName, plugin.Err, plugin.PluginPath))
			case plugin.Description != "":
				lines = append(lines, fmt.Sprintf("  - %s: %s (%s)", plugin.TaskName, plugin.Description, plugin.PluginPath))
			default:
				lines = append(lines, fmt.Sprintf("  - %s (%s)", plugin.TaskName, plugin.PluginPath))
			}
		}
	}

	return strings.Join(lines, "\n")
}

func formatRegistrationState(registeredCommand, expectedCommand string) string {
	if strings.TrimSpace(registeredCommand) == "" {
		return "nicht registriert"
	}
	if strings.EqualFold(registeredCommand, expectedCommand) {
		return fmt.Sprintf("aktiv (aktuell: %s)", registeredCommand)
	}
	return fmt.Sprintf("aktiv, aber anderer Pfad (%s)", registeredCommand)
}
