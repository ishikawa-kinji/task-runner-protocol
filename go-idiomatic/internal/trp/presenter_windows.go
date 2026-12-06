package trp

import (
	"fmt"
	"io"
	"os"
	"syscall"
	"unsafe"
)

const (
	mbOK              = 0x00000000
	mbIconError       = 0x00000010
	mbIconInformation = 0x00000040
	mbSetForeground   = 0x00010000
)

var (
	kernel32        = syscall.NewLazyDLL("kernel32.dll")
	procGetFileType = kernel32.NewProc("GetFileType")

	user32          = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW = user32.NewProc("MessageBoxW")
)

// Presenter abstrahiert die Ausgabe zwischen injizierbaren Konsolen-Streams und GUI-Dialogen.
type Presenter interface {
	Info(title, message string)
	Error(title, message string)
	LogWriter() io.Writer
	ModeLabel() string
}

// ConsolePresenter schreibt Meldungen und Logs sauber in übergebene io.Writer.
type ConsolePresenter struct {
	Out io.Writer
	Err io.Writer
}

func (p ConsolePresenter) Info(_ string, message string) {
	if p.Out != nil && message != "" {
		_, _ = fmt.Fprintln(p.Out, message)
	}
}

func (p ConsolePresenter) Error(_ string, message string) {
	w := p.Err
	if w == nil {
		w = p.Out
	}
	if w != nil && message != "" {
		_, _ = fmt.Fprintln(w, message)
	}
}

func (p ConsolePresenter) LogWriter() io.Writer {
	if p.Out == nil {
		return io.Discard
	}
	return p.Out
}

func (p ConsolePresenter) ModeLabel() string {
	return "CLI-Konsole (trp.exe)"
}

// MessageBoxPresenter zeigt bei echtem Browser-Start Win32-Dialoge; bei umgeleitetem Stdout nutzt es die Konsole.
type MessageBoxPresenter struct{}

// NewGuiPresenter liefert je nach Stdout-Handle entweder ConsolePresenter (Pipe/Redirect) oder MessageBoxPresenter.
func NewGuiPresenter() Presenter {
	if hasValidStdHandle(syscall.STD_OUTPUT_HANDLE) {
		return guiRedirectedPresenter{}
	}
	return MessageBoxPresenter{}
}

type guiRedirectedPresenter struct{}

func (guiRedirectedPresenter) Info(_ string, message string) {
	if message != "" {
		_, _ = fmt.Fprintln(os.Stdout, message)
	}
}

func (guiRedirectedPresenter) Error(_ string, message string) {
	if message != "" {
		_, _ = fmt.Fprintln(os.Stderr, message)
	}
}

func (guiRedirectedPresenter) LogWriter() io.Writer {
	return os.Stdout
}

func (guiRedirectedPresenter) ModeLabel() string {
	return "Windows-GUI ohne Konsolenfenster (trpw.exe, Stdout umgeleitet)"
}

func (MessageBoxPresenter) Info(title, message string) {
	showMessageBox(title, message, mbOK|mbIconInformation|mbSetForeground)
}

func (MessageBoxPresenter) Error(title, message string) {
	showMessageBox(title, message, mbOK|mbIconError|mbSetForeground)
}

func (MessageBoxPresenter) LogWriter() io.Writer {
	return io.Discard
}

func (MessageBoxPresenter) ModeLabel() string {
	return "Windows-GUI ohne Konsolenfenster (trpw.exe)"
}

func hasValidStdHandle(stdHandle int) bool {
	handle, err := syscall.GetStdHandle(stdHandle)
	if err != nil || handle == 0 || handle == syscall.InvalidHandle {
		return false
	}
	fileType, _, _ := procGetFileType.Call(uintptr(handle))
	return fileType != 0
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
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(titlePtr)), flags)
}
