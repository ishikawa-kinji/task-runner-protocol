// Package ui trennt Terminal-Ausgaben (trp.exe) sauber von Win32-MessageBox-Dialogen (trpw.exe).
package ui

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

const (
	mbOK              = 0x00000000
	mbIconError       = 0x00000010
	mbIconInformation = 0x00000040
	mbSetForeground   = 0x00010000
)

// guiMode wird beim Build von trpw.exe per -ldflags="-X trp/internal/ui.guiMode=true" gesetzt.
var guiMode = "false"

var (
	kernel32        = syscall.NewLazyDLL("kernel32.dll")
	procGetFileType = kernel32.NewProc("GetFileType")

	user32          = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW = user32.NewProc("MessageBoxW")
)

// IsGuiBinary meldet, ob das aktuelle Executable als Windows-GUI-Subsystem (trpw.exe) gebaut wurde.
func IsGuiBinary() bool {
	return strings.EqualFold(guiMode, "true")
}

// HasConsole prüft, ob gültige Konsolen- oder Pipe-Streams zur Ausgabe bereitstehen.
func HasConsole() bool {
	if !IsGuiBinary() {
		return true
	}

	handle, err := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE)
	if err != nil || handle == 0 || handle == syscall.InvalidHandle {
		return false
	}

	fileType, _, _ := procGetFileType.Call(uintptr(handle))
	return fileType != 0
}

// ShowInfo gibt eine Information auf stdout oder per MessageBoxW aus.
func ShowInfo(title, message string) {
	if HasConsole() {
		fmt.Fprintln(os.Stdout, message)
		return
	}

	showMessageBox(title, message, mbOK|mbIconInformation|mbSetForeground)
}

// ShowError gibt eine Fehlermeldung auf stderr oder per MessageBoxW aus.
func ShowError(title, message string) {
	if HasConsole() {
		fmt.Fprintln(os.Stderr, message)
		return
	}

	showMessageBox(title, message, mbOK|mbIconError|mbSetForeground)
}

// WriteLog schreibt eine Logzeile nach stdout, sofern ein Stream verfügbar ist.
func WriteLog(message string) {
	if HasConsole() {
		fmt.Fprintln(os.Stdout, message)
	}
}

func showMessageBox(title, message string, flags uintptr) {
	if os.Getenv("TRP_NO_GUI") == "1" {
		return
	}

	textPtr, err1 := syscall.UTF16PtrFromString(message)
	titlePtr, err2 := syscall.UTF16PtrFromString(title)
	if err1 != nil || err2 != nil {
		return
	}

	_, _, _ = procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(textPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		flags,
	)
}
