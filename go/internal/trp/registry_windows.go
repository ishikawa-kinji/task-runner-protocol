package trp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// Für Offline-Builds nutzt dieser Prototyp direkt syscall statt golang.org/x/sys/windows/registry.
const (
	KeyWOW64_64Key uint32 = 0x0100
	KeyWOW64_32Key uint32 = 0x0200

	errorMoreData    = syscall.Errno(234)
	errorNoMoreItems = syscall.Errno(259)

	userProtocolSubKey     = `Software\Classes\` + DefaultProtocol
	userCommandSubKey      = userProtocolSubKey + `\shell\open\command`
	machineCommandSubKey   = `SOFTWARE\Classes\` + DefaultProtocol + `\shell\open\command`
	classesRootCommandSubK = DefaultProtocol + `\shell\open\command`
)

// ErrAdminRequired signalisiert fehlende Administratorrechte bei --system-Operationen.
var ErrAdminRequired = errors.New("Administratorrechte erforderlich")

// RegistrationStatus enthält die aktuell eingetragenen Startbefehle getrennt nach HKCU und HKLM.
type RegistrationStatus struct {
	UserCommand    string
	MachineCommand string
}

var (
	advapi32        = syscall.NewLazyDLL("advapi32.dll")
	procRegCreateEx = advapi32.NewProc("RegCreateKeyExW")
	procRegSetValEx = advapi32.NewProc("RegSetValueExW")
	procRegDelete   = advapi32.NewProc("RegDeleteKeyW")

	shell32           = syscall.NewLazyDLL("shell32.dll")
	procIsUserAnAdmin = shell32.NewProc("IsUserAnAdmin")
)

// IsAdministrator prüft über shell32!IsUserAnAdmin, ob der Prozess erhöht läuft.
func IsAdministrator() bool {
	r1, _, _ := procIsUserAnAdmin.Call()
	return r1 != 0
}

// ReadRegistryString liest einen REG_SZ- oder REG_EXPAND_SZ-Wert aus der Windows-Registry.
func ReadRegistryString(root syscall.Handle, subkey, valueName string, viewFlag uint32) (string, error) {
	subkeyPtr, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return "", err
	}

	var handle syscall.Handle
	if err := syscall.RegOpenKeyEx(root, subkeyPtr, 0, syscall.KEY_READ|viewFlag, &handle); err != nil {
		return "", err
	}
	defer syscall.RegCloseKey(handle)

	var valuePtr *uint16
	if valueName != "" {
		valuePtr, err = syscall.UTF16PtrFromString(valueName)
		if err != nil {
			return "", err
		}
	}

	var valType, bufLen uint32
	if err := syscall.RegQueryValueEx(handle, valuePtr, nil, &valType, nil, &bufLen); err != nil {
		return "", err
	}
	if valType != syscall.REG_SZ && valType != syscall.REG_EXPAND_SZ {
		return "", fmt.Errorf("unerwarteter Registry-Werttyp %d", valType)
	}
	if bufLen == 0 {
		return "", nil
	}

	buf := make([]uint16, (bufLen+1)/2)
	if err := syscall.RegQueryValueEx(handle, valuePtr, nil, &valType, (*byte)(unsafe.Pointer(&buf[0])), &bufLen); err != nil {
		return "", err
	}
	return syscall.UTF16ToString(buf), nil
}

// ResolveHandlerExecutable bevorzugt im selben Verzeichnis das GUI-Binary trpw.exe.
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

// FormatExecutionCommand formatiert den Shell-Aufruf `"<exe>" "%1"`.
func FormatExecutionCommand(exePath string) (string, error) {
	trimmed := strings.TrimSpace(exePath)
	if trimmed == "" {
		return "", errors.New("der Pfad zum Executable darf nicht leer sein")
	}
	return fmt.Sprintf(`"%s" "%%1"`, trimmed), nil
}

// RegisterProtocol registriert trp:// in HKCU (Standard) oder HKCR (systemWide=true).
func RegisterProtocol(systemWide bool, exePath string) (string, error) {
	handlerExe := ResolveHandlerExecutable(exePath)
	command, err := FormatExecutionCommand(handlerExe)
	if err != nil {
		return "", err
	}

	if systemWide {
		if !IsAdministrator() {
			return "", fmt.Errorf(
				"%w: für HKEY_CLASSES_ROOT Terminal als Administrator starten oder ohne '--system' registrieren",
				ErrAdminRequired,
			)
		}
		if err := writeProtocolKeys(syscall.HKEY_CLASSES_ROOT, DefaultProtocol, classesRootCommandSubK, command); err != nil {
			return "", fmt.Errorf("systemweite Registrierung fehlgeschlagen: %w", err)
		}
		return fmt.Sprintf(
			"Protokoll '%s://' systemweit in HKEY_CLASSES_ROOT\\%s registriert.\nBefehl: %s",
			DefaultProtocol, DefaultProtocol, command,
		), nil
	}

	if err := writeProtocolKeys(syscall.HKEY_CURRENT_USER, userProtocolSubKey, userCommandSubKey, command); err != nil {
		return "", fmt.Errorf("Benutzer-Registrierung fehlgeschlagen: %w", err)
	}
	return fmt.Sprintf(
		"Protokoll '%s://' für den aktuellen Benutzer in HKEY_CURRENT_USER\\%s registriert.\nBefehl: %s",
		DefaultProtocol, userProtocolSubKey, command,
	), nil
}

// UnregisterProtocol entfernt die trp://-Registrierung aus HKCU oder HKCR.
func UnregisterProtocol(systemWide bool) (string, error) {
	if systemWide {
		if !IsAdministrator() {
			return "", fmt.Errorf("%w: Entfernen unter HKEY_CLASSES_ROOT erfordert Administratorrechte", ErrAdminRequired)
		}
		if !keyExists(syscall.HKEY_CLASSES_ROOT, DefaultProtocol) {
			return fmt.Sprintf("Kein systemweiter Eintrag unter HKEY_CLASSES_ROOT\\%s vorhanden.", DefaultProtocol), nil
		}
		if err := deleteKeyTree(syscall.HKEY_CLASSES_ROOT, DefaultProtocol); err != nil {
			return "", fmt.Errorf("systemweite Registrierung konnte nicht entfernt werden: %w", err)
		}
		return fmt.Sprintf("Systemweite Registrierung HKEY_CLASSES_ROOT\\%s entfernt.", DefaultProtocol), nil
	}

	if !keyExists(syscall.HKEY_CURRENT_USER, userProtocolSubKey) {
		return fmt.Sprintf("Kein Benutzereintrag unter HKEY_CURRENT_USER\\%s vorhanden.", userProtocolSubKey), nil
	}
	if err := deleteKeyTree(syscall.HKEY_CURRENT_USER, userProtocolSubKey); err != nil {
		return "", fmt.Errorf("Benutzer-Registrierung konnte nicht entfernt werden: %w", err)
	}
	return fmt.Sprintf("Benutzer-Registrierung HKEY_CURRENT_USER\\%s entfernt.", userProtocolSubKey), nil
}

// GetRegistrationStatus liest den Registrierungsstatus getrennt für HKCU und HKLM.
func GetRegistrationStatus() RegistrationStatus {
	userCmd, _ := ReadRegistryString(syscall.HKEY_CURRENT_USER, userCommandSubKey, "", 0)
	machineCmd, _ := ReadRegistryString(syscall.HKEY_LOCAL_MACHINE, machineCommandSubKey, "", 0)
	return RegistrationStatus{UserCommand: userCmd, MachineCommand: machineCmd}
}

func keyExists(root syscall.Handle, subkey string) bool {
	ptr, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return false
	}
	var handle syscall.Handle
	if err := syscall.RegOpenKeyEx(root, ptr, 0, syscall.KEY_READ, &handle); err != nil {
		return false
	}
	_ = syscall.RegCloseKey(handle)
	return true
}

func writeProtocolKeys(root syscall.Handle, protoSubKey, cmdSubKey, command string) error {
	if err := setStringValues(root, protoSubKey, map[string]string{
		"":             fmt.Sprintf("URL:%s Protocol", DefaultProtocol),
		"URL Protocol": "",
	}); err != nil {
		return err
	}
	return setStringValues(root, cmdSubKey, map[string]string{"": command})
}

func setStringValues(root syscall.Handle, subkey string, values map[string]string) error {
	subkeyPtr, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return err
	}

	var handle syscall.Handle
	r1, _, _ := procRegCreateEx.Call(
		uintptr(root), uintptr(unsafe.Pointer(subkeyPtr)),
		0, 0, 0, uintptr(syscall.KEY_WRITE), 0, uintptr(unsafe.Pointer(&handle)), 0,
	)
	if r1 != 0 {
		return syscall.Errno(r1)
	}
	defer syscall.RegCloseKey(handle)

	for name, val := range values {
		var namePtr *uint16
		if name != "" {
			namePtr, err = syscall.UTF16PtrFromString(name)
			if err != nil {
				return err
			}
		}
		utf16Val, err := syscall.UTF16FromString(val)
		if err != nil {
			return err
		}
		r1, _, _ := procRegSetValEx.Call(
			uintptr(handle), uintptr(unsafe.Pointer(namePtr)),
			0, uintptr(syscall.REG_SZ),
			uintptr(unsafe.Pointer(&utf16Val[0])), uintptr(len(utf16Val)*2),
		)
		if r1 != 0 {
			return syscall.Errno(r1)
		}
	}
	return nil
}

func deleteKeyTree(root syscall.Handle, subkey string) error {
	subkeyPtr, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return err
	}

	var handle syscall.Handle
	if err := syscall.RegOpenKeyEx(root, subkeyPtr, 0, syscall.KEY_READ|syscall.KEY_WRITE, &handle); err != nil {
		return err
	}

	var children []string
	buf := make([]uint16, 256)
	for index := uint32(0); ; index++ {
		bufLen := uint32(len(buf))
		err := syscall.RegEnumKeyEx(handle, index, &buf[0], &bufLen, nil, nil, nil, nil)
		if err == errorNoMoreItems {
			break
		}
		if err == errorMoreData {
			buf = make([]uint16, bufLen+1)
			bufLen = uint32(len(buf))
			err = syscall.RegEnumKeyEx(handle, index, &buf[0], &bufLen, nil, nil, nil, nil)
		}
		if err != nil {
			_ = syscall.RegCloseKey(handle)
			return err
		}
		children = append(children, syscall.UTF16ToString(buf[:bufLen]))
	}
	_ = syscall.RegCloseKey(handle)

	for _, child := range children {
		if err := deleteKeyTree(root, subkey+`\`+child); err != nil {
			return err
		}
	}

	r1, _, _ := procRegDelete.Call(uintptr(root), uintptr(unsafe.Pointer(subkeyPtr)))
	if r1 != 0 {
		return syscall.Errno(r1)
	}
	return nil
}
