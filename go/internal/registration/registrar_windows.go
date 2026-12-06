// Package registration verwaltet die Windows-Registry-Registrierung für trp:// (HKCU / HKCR).
package registration

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"trp/internal/protocol"
	"trp/internal/winapi"
)

// ProtocolName ist das registrierte URL-Schema.
const ProtocolName = protocol.DefaultProtocol

const (
	userProtocolSubKey     = `Software\Classes\` + ProtocolName
	userCommandSubKey      = userProtocolSubKey + `\shell\open\command`
	machineCommandSubKey   = `SOFTWARE\Classes\` + ProtocolName + `\shell\open\command`
	classesRootCommandSubK = ProtocolName + `\shell\open\command`
)

// Result beschreibt das Ergebnis einer Register- oder Unregister-Aktion.
type Result struct {
	Success bool
	Message string
	Command string
}

// Status hält den aktuellen Registrierungszustand getrennt nach HKCU und HKLM.
type Status struct {
	UserCommand    string
	MachineCommand string
}

// ResolveHandlerExecutable wählt im selben Verzeichnis bevorzugt das GUI-Binary trpw.exe,
// damit Browser-Starts kein Konsolenfenster öffnen.
func ResolveHandlerExecutable(currentExe string) string {
	trimmed := strings.TrimSpace(currentExe)
	if trimmed == "" {
		return ""
	}

	if strings.EqualFold(filepath.Base(trimmed), "trp.exe") {
		guiCandidate := filepath.Join(filepath.Dir(trimmed), "trpw.exe")
		if info, err := os.Stat(guiCandidate); err == nil && !info.IsDir() {
			return guiCandidate
		}
	}

	return trimmed
}

// FormatExecutionCommand formatiert den Shell-Befehl `"<exe>" "%1"`.
func FormatExecutionCommand(exePath string) (string, error) {
	trimmed := strings.TrimSpace(exePath)
	if trimmed == "" {
		return "", errors.New("Der Pfad zum Executable darf nicht leer sein.")
	}
	return fmt.Sprintf(`"%s" "%%1"`, trimmed), nil
}

// Register registriert trp:// in HKCU (Standard) oder HKCR (systemWide=true).
func Register(systemWide bool, exePath string) Result {
	handlerExe := ResolveHandlerExecutable(exePath)
	command, err := FormatExecutionCommand(handlerExe)
	if err != nil {
		return Result{Success: false, Message: err.Error()}
	}

	if systemWide {
		if !winapi.IsAdministrator() {
			return Result{
				Success: false,
				Command: command,
				Message: "Für die systemweite Registrierung (HKEY_CLASSES_ROOT) sind Administratorrechte erforderlich. " +
					"Starten Sie das Terminal als Administrator oder verwenden Sie 'trp register' ohne '--system'.",
			}
		}

		if err := writeProtocolKeys(syscall.HKEY_CLASSES_ROOT, ProtocolName, classesRootCommandSubK, command); err != nil {
			return Result{
				Success: false,
				Command: command,
				Message: fmt.Sprintf("Fehler bei der systemweiten Registrierung: %v", err),
			}
		}

		return Result{
			Success: true,
			Command: command,
			Message: fmt.Sprintf(
				"Protokoll '%s://' systemweit in HKEY_CLASSES_ROOT\\%s registriert.\nBefehl: %s",
				ProtocolName,
				ProtocolName,
				command,
			),
		}
	}

	if err := writeProtocolKeys(syscall.HKEY_CURRENT_USER, userProtocolSubKey, userCommandSubKey, command); err != nil {
		return Result{
			Success: false,
			Command: command,
			Message: fmt.Sprintf("Fehler bei der Benutzer-Registrierung: %v", err),
		}
	}

	return Result{
		Success: true,
		Command: command,
		Message: fmt.Sprintf(
			"Protokoll '%s://' für den aktuellen Benutzer in HKEY_CURRENT_USER\\%s registriert.\nBefehl: %s",
			ProtocolName,
			userProtocolSubKey,
			command,
		),
	}
}

// Unregister entfernt die trp://-Registrierung aus HKCU oder HKCR.
func Unregister(systemWide bool) Result {
	if systemWide {
		if !winapi.IsAdministrator() {
			return Result{
				Success: false,
				Message: "Für das Entfernen der systemweiten Registrierung (HKEY_CLASSES_ROOT) sind Administratorrechte erforderlich.",
			}
		}

		if !winapi.KeyExists(syscall.HKEY_CLASSES_ROOT, ProtocolName) {
			return Result{
				Success: true,
				Message: fmt.Sprintf("Kein systemweiter Eintrag unter HKEY_CLASSES_ROOT\\%s vorhanden.", ProtocolName),
			}
		}

		if err := winapi.DeleteKeyTree(syscall.HKEY_CLASSES_ROOT, ProtocolName); err != nil {
			return Result{
				Success: false,
				Message: fmt.Sprintf("Fehler beim Entfernen der systemweiten Registrierung: %v", err),
			}
		}

		return Result{
			Success: true,
			Message: fmt.Sprintf("Systemweite Registrierung HKEY_CLASSES_ROOT\\%s entfernt.", ProtocolName),
		}
	}

	if !winapi.KeyExists(syscall.HKEY_CURRENT_USER, userProtocolSubKey) {
		return Result{
			Success: true,
			Message: fmt.Sprintf("Kein Benutzereintrag unter HKEY_CURRENT_USER\\%s vorhanden.", userProtocolSubKey),
		}
	}

	if err := winapi.DeleteKeyTree(syscall.HKEY_CURRENT_USER, userProtocolSubKey); err != nil {
		return Result{
			Success: false,
			Message: fmt.Sprintf("Fehler beim Entfernen der Benutzer-Registrierung: %v", err),
		}
	}

	return Result{
		Success: true,
		Message: fmt.Sprintf("Benutzer-Registrierung HKEY_CURRENT_USER\\%s entfernt.", userProtocolSubKey),
	}
}

// GetStatus liest die aktuell registrierten Befehle aus HKCU und HKLM aus.
func GetStatus() Status {
	userCmd, _ := winapi.ReadString(syscall.HKEY_CURRENT_USER, userCommandSubKey, "", 0)
	machineCmd, _ := winapi.ReadString(syscall.HKEY_LOCAL_MACHINE, machineCommandSubKey, "", 0)
	return Status{
		UserCommand:    userCmd,
		MachineCommand: machineCmd,
	}
}

func writeProtocolKeys(root syscall.Handle, protoSubKey, cmdSubKey, command string) error {
	if err := winapi.SetStringValues(root, protoSubKey, map[string]string{
		"":             fmt.Sprintf("URL:%s Protocol", ProtocolName),
		"URL Protocol": "",
	}); err != nil {
		return err
	}

	return winapi.SetStringValues(root, cmdSubKey, map[string]string{
		"": command,
	})
}
