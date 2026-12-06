package registration

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFormatExecutionCommandAndHandlerResolution(t *testing.T) {
	cmd, err := FormatExecutionCommand(`C:\Apps\TRP\trpw.exe`)
	if err != nil {
		t.Fatalf("FormatExecutionCommand failed: %v", err)
	}
	if cmd != `"C:\Apps\TRP\trpw.exe" "%1"` {
		t.Fatalf("cmd = %q", cmd)
	}

	if _, err := FormatExecutionCommand("   "); err == nil {
		t.Fatal("expected error for blank executable path")
	}

	tmpDir := t.TempDir()
	cliExe := filepath.Join(tmpDir, "trp.exe")
	if err := os.WriteFile(cliExe, []byte("cli"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := ResolveHandlerExecutable(cliExe); got != cliExe {
		t.Fatalf("without trpw.exe: got %q, want %q", got, cliExe)
	}

	guiExe := filepath.Join(tmpDir, "trpw.exe")
	if err := os.WriteFile(guiExe, []byte("gui"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := ResolveHandlerExecutable(cliExe); got != guiExe {
		t.Fatalf("with trpw.exe: got %q, want %q", got, guiExe)
	}
}

func TestReadOnlyGetStatus(t *testing.T) {
	_ = GetStatus()
}
