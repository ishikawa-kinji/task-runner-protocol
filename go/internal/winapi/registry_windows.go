// Package winapi kapselt Windows-Registry- und Rechteabfragen ohne CGO.
package winapi

import (
	"fmt"
	"syscall"
	"unsafe"
)

const (
	// KEY_WOW64_64KEY erzwingt die 64-Bit-Registry-Ansicht.
	KEY_WOW64_64KEY uint32 = 0x0100
	// KEY_WOW64_32KEY erzwingt die 32-Bit-Registry-Ansicht (WOW6432Node).
	KEY_WOW64_32KEY uint32 = 0x0200

	errorMoreData    = syscall.Errno(234)
	errorNoMoreItems = syscall.Errno(259)
)

var (
	advapi32        = syscall.NewLazyDLL("advapi32.dll")
	procRegCreateEx = advapi32.NewProc("RegCreateKeyExW")
	procRegSetValEx = advapi32.NewProc("RegSetValueExW")
	procRegDelete   = advapi32.NewProc("RegDeleteKeyW")

	shell32           = syscall.NewLazyDLL("shell32.dll")
	procIsUserAnAdmin = shell32.NewProc("IsUserAnAdmin")
)

// IsAdministrator prüft, ob der aktuelle Prozess erhöhte Rechte besitzt.
func IsAdministrator() bool {
	r1, _, _ := procIsUserAnAdmin.Call()
	return r1 != 0
}

// KeyExists prüft lesend, ob ein Registry-Unterschlüssel existiert.
func KeyExists(root syscall.Handle, subkey string) bool {
	subkeyPtr, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return false
	}

	var handle syscall.Handle
	if err := syscall.RegOpenKeyEx(root, subkeyPtr, 0, syscall.KEY_READ, &handle); err != nil {
		return false
	}
	_ = syscall.RegCloseKey(handle)
	return true
}

// ReadString liest einen REG_SZ- oder REG_EXPAND_SZ-Wert aus der Registry.
func ReadString(root syscall.Handle, subkey, valueName string, viewFlag uint32) (string, error) {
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

	var valType uint32
	var bufLen uint32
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

// SetStringValues legt einen Registry-Schlüssel an (falls nötig) und schreibt REG_SZ-Werte.
func SetStringValues(root syscall.Handle, subkey string, values map[string]string) error {
	subkeyPtr, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return err
	}

	var handle syscall.Handle
	r1, _, _ := procRegCreateEx.Call(
		uintptr(root),
		uintptr(unsafe.Pointer(subkeyPtr)),
		0,
		0,
		0,
		uintptr(syscall.KEY_WRITE),
		0,
		uintptr(unsafe.Pointer(&handle)),
		0,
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
			uintptr(handle),
			uintptr(unsafe.Pointer(namePtr)),
			0,
			uintptr(syscall.REG_SZ),
			uintptr(unsafe.Pointer(&utf16Val[0])),
			uintptr(len(utf16Val)*2),
		)
		if r1 != 0 {
			return syscall.Errno(r1)
		}
	}

	return nil
}

// DeleteKeyTree löscht einen Registry-Schlüssel samt aller Unterschlüssel rekursiv.
func DeleteKeyTree(root syscall.Handle, subkey string) error {
	subkeyPtr, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return err
	}

	var handle syscall.Handle
	if err := syscall.RegOpenKeyEx(root, subkeyPtr, 0, syscall.KEY_READ|syscall.KEY_WRITE, &handle); err != nil {
		return err
	}

	var childNames []string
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
		childNames = append(childNames, syscall.UTF16ToString(buf[:bufLen]))
	}
	_ = syscall.RegCloseKey(handle)

	for _, child := range childNames {
		if err := DeleteKeyTree(root, subkey+`\`+child); err != nil {
			return err
		}
	}

	r1, _, _ := procRegDelete.Call(uintptr(root), uintptr(unsafe.Pointer(subkeyPtr)))
	if r1 != 0 {
		return syscall.Errno(r1)
	}
	return nil
}
