package tests

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildBinary(t *testing.T, moduleRoot, outPath, pkgPath, ldflags string) {
	t.Helper()

	args := []string{"build", "-trimpath"}
	if ldflags != "" {
		args = append(args, "-ldflags="+ldflags)
	}
	args = append(args, "-o", outPath, pkgPath)

	cmd := exec.Command("go", args...)
	cmd.Dir = moduleRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s failed: %v\n%s", pkgPath, err, string(out))
	}
}

func runCLI(exePath, workingDir string, args ...string) (int, string, string) {
	cmd := exec.Command(exePath, args...)
	cmd.Dir = workingDir
	cmd.Env = append(os.Environ(), "TRP_NO_GUI=1")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}

	return exitCode, stdout.String(), stderr.String()
}

func TestEndToEndBinariesFromSeparateWorkingDirectory(t *testing.T) {
	moduleRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}

	distDir := t.TempDir()
	tasksDir := filepath.Join(distDir, "tasks")
	if err := os.MkdirAll(tasksDir, 0o755); err != nil {
		t.Fatal(err)
	}

	trpExe := filepath.Join(distDir, "trp.exe")
	trpwExe := filepath.Join(distDir, "trpw.exe")
	exampleExe := filepath.Join(tasksDir, "task.example.exe")
	playVideoExe := filepath.Join(tasksDir, "task.play_video.exe")

	buildBinary(t, moduleRoot, trpExe, "./cmd/trp", "-s -w")
	buildBinary(t, moduleRoot, trpwExe, "./cmd/trp", "-s -w -H=windowsgui -X trp/internal/ui.guiMode=true")
	buildBinary(t, moduleRoot, exampleExe, "./cmd/task_example", "-s -w")
	buildBinary(t, moduleRoot, playVideoExe, "./cmd/task_play_video", "-s -w")

	otherCwd := os.TempDir()

	code, out, errOut := runCLI(trpExe, otherCwd, "help")
	if code != 0 || !strings.Contains(out, "Verwendung:") {
		t.Fatalf("help failed: code=%d out=%q err=%q", code, out, errOut)
	}

	code, out, errOut = runCLI(trpExe, otherCwd, "info")
	if code != 0 {
		t.Fatalf("info failed: code=%d err=%q", code, errOut)
	}
	for _, expected := range []string{"trpw.exe", "example", "play_video", "Gefundene Tasks (2):"} {
		if !strings.Contains(out, expected) {
			t.Fatalf("info output missing %q:\n%s", expected, out)
		}
	}

	code, out, errOut = runCLI(trpExe, otherCwd, "trp://example?name=Steve&verbose")
	if code != 0 {
		t.Fatalf("example task failed: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(out, "[example] Arg 'name' = 'Steve'") || !strings.Contains(out, "Hallo, Steve!") {
		t.Fatalf("unexpected example output:\n%s", out)
	}

	// GUI-Binary trpw.exe sollte bei umgeleiteter Stdout-Pipe ebenfalls sauber exit 0 liefern.
	code, out, errOut = runCLI(trpwExe, otherCwd, "info")
	if code != 0 || !strings.Contains(out, "Windows-GUI ohne Konsolenfenster") {
		t.Fatalf("trpw info failed: code=%d out=%q err=%q", code, out, errOut)
	}

	code, _, errOut = runCLI(trpExe, otherCwd, "trp://nonexistent")
	if code != 1 || !strings.Contains(errOut, "nicht gefunden") {
		t.Fatalf("expected missing task error: code=%d err=%q", code, errOut)
	}

	code, _, errOut = runCLI(trpExe, otherCwd, "trp://../escape")
	if code != 1 || !strings.Contains(errOut, "Path Traversal") {
		t.Fatalf("expected path traversal error: code=%d err=%q", code, errOut)
	}
}
