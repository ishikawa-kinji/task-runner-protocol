// Package app implementiert den CLI- und Protokoll-Dispatcher des Go-TRP-Hosts.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"trp/internal/plugins"
	"trp/internal/protocol"
	"trp/internal/registration"
	"trp/internal/ui"
)

// Version beschreibt die aktuelle Version des Go-Prototyps.
const Version = "0.1.0"

// Run führt den TRP-Host mit den übergebenen Argumenten aus und liefert den Exit-Code.
func Run(args []string, exePathOverride, baseDirOverride string) int {
	exePath, baseDir := resolveHostPaths(exePathOverride, baseDirOverride)

	if len(args) == 0 {
		ui.ShowInfo("TRP - Hilfe", buildHelpText())
		return 0
	}

	command := args[0]

	if isHelpCommand(command) {
		ui.ShowInfo("TRP - Hilfe", buildHelpText())
		return 0
	}

	if strings.EqualFold(command, "info") {
		ui.ShowInfo("TRP - Info", buildInfoReport(exePath, baseDir))
		return 0
	}

	if strings.EqualFold(command, "register") {
		systemWide := hasSystemFlag(args[1:])
		res := registration.Register(systemWide, exePath)
		if res.Success {
			ui.ShowInfo("TRP - Registrierung", res.Message)
			return 0
		}
		ui.ShowError("TRP - Registrierungsfehler", res.Message)
		return 1
	}

	if strings.EqualFold(command, "unregister") {
		systemWide := hasSystemFlag(args[1:])
		res := registration.Unregister(systemWide)
		if res.Success {
			ui.ShowInfo("TRP - Registrierung entfernt", res.Message)
			return 0
		}
		ui.ShowError("TRP - Fehler beim Entfernen", res.Message)
		return 1
	}

	parsedURL, err := protocol.Parse(command)
	if err != nil {
		ui.ShowError("TRP - Ungültige URL", err.Error())
		return 1
	}

	taskResult := plugins.ExecuteTask(parsedURL, baseDir, ui.WriteLog)
	if taskResult.Status != 0 {
		msg := strings.TrimSpace(taskResult.Message)
		if msg == "" {
			msg = fmt.Sprintf("Task '%s' wurde mit Status %d beendet.", parsedURL.TaskName, taskResult.Status)
		}
		ui.ShowError(fmt.Sprintf("TRP - Task-Fehler (%s)", parsedURL.TaskName), msg)
	} else if strings.TrimSpace(taskResult.Message) != "" && ui.HasConsole() {
		fmt.Fprintln(os.Stdout, taskResult.Message)
	}

	return taskResult.Status
}

func resolveHostPaths(exePathOverride, baseDirOverride string) (string, string) {
	exePath := strings.TrimSpace(exePathOverride)
	if exePath == "" {
		if resolved, err := os.Executable(); err == nil {
			exePath = resolved
		}
	}

	baseDir := strings.TrimSpace(baseDirOverride)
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

func isHelpCommand(command string) bool {
	return strings.EqualFold(command, "help") ||
		strings.EqualFold(command, "-h") ||
		strings.EqualFold(command, "--help") ||
		command == "/?"
}

func hasSystemFlag(extraArgs []string) bool {
	for _, arg := range extraArgs {
		if strings.EqualFold(arg, "--system") || strings.EqualFold(arg, "-s") {
			return true
		}
	}
	return false
}

func buildHelpText() string {
	return strings.Join([]string{
		fmt.Sprintf("Task Runner Protocol (TRP) - Go Subprocess Prototype v%s", Version),
		"",
		"Verwendung:",
		"  trp.exe info                    Status, Suchpfade und gefundene Task-EXEs anzeigen",
		"  trp.exe register [--system]     trp://-Protokoll registrieren (Standard: HKCU, --system: HKCR)",
		"  trp.exe unregister [--system]   trp://-Registrierung wieder entfernen",
		"  trp.exe <trp://task?args>       Task ausführen",
		"  trp.exe help                    Diese Hilfe anzeigen",
	}, "\n")
}

func buildInfoReport(exePath, baseDir string) string {
	handlerExe := registration.ResolveHandlerExecutable(exePath)
	expectedCmd, err := registration.FormatExecutionCommand(handlerExe)
	if err != nil {
		expectedCmd = "(unbekannt)"
	}

	modeLabel := "CLI-Konsole (trp.exe)"
	if ui.IsGuiBinary() {
		modeLabel = "Windows-GUI ohne Konsolenfenster (trpw.exe)"
	}

	status := registration.GetStatus()
	searchDirs := plugins.GetSearchDirectories(baseDir)
	tasks := plugins.DiscoverTasks(baseDir)

	lines := []string{
		fmt.Sprintf("Task Runner Protocol (TRP) - Systeminfo (Go v%s)", Version),
		"=================================================",
		fmt.Sprintf("Protokoll:          %s://", registration.ProtocolName),
		fmt.Sprintf("Binary-Modus:       %s", modeLabel),
		fmt.Sprintf("Aktuelle Binary:    %s", exePath),
		fmt.Sprintf("Protokoll-Handler:  %s", handlerExe),
		fmt.Sprintf("Basisverzeichnis:   %s", baseDir),
		"",
		"Registrierungsstatus:",
		fmt.Sprintf("  HKCU (Benutzer):  %s", formatRegistrationState(status.UserCommand, expectedCmd)),
		fmt.Sprintf("  HKLM (System):    %s", formatRegistrationState(status.MachineCommand, expectedCmd)),
		"",
		"Suchpfade für Task-Plugins (task.<name>.exe):",
	}

	for _, dir := range searchDirs {
		lines = append(lines, "  - "+dir)
	}
	lines = append(lines, "  - "+filepath.Join(baseDir, "tasks", "<name>", "task.<name>.exe"))
	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf("Gefundene Tasks (%d):", len(tasks)))

	if len(tasks) == 0 {
		lines = append(lines, "  (keine task.*.exe gefunden)")
	} else {
		for _, task := range tasks {
			switch {
			case task.LoadError != "":
				lines = append(lines, fmt.Sprintf("  - %s [FEHLER: %s] (%s)", task.TaskName, task.LoadError, task.PluginPath))
			case task.Description != "":
				lines = append(lines, fmt.Sprintf("  - %s: %s (%s)", task.TaskName, task.Description, task.PluginPath))
			default:
				lines = append(lines, fmt.Sprintf("  - %s (%s)", task.TaskName, task.PluginPath))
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
