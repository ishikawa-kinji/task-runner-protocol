package trp_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildExe(t *testing.T, moduleRoot, outPath, pkgPath, ldflags string) {
	t.Helper()
	args := []string{"build", "-trimpath", "-ldflags=" + ldflags, "-o", outPath, pkgPath}
	cmd := exec.Command("go", args...)
	cmd.Dir = moduleRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s failed: %v\n%s", pkgPath, err, string(out))
	}
}

func runExe(exePath, dir string, args ...string) (int, string, string) {
	cmd := exec.Command(exePath, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TRP_NO_GUI=1")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			code = -1
		}
	}
	return code, stdout.String(), stderr.String()
}

func TestEndToEndIdiomaticBinaries(t *testing.T) {
	moduleRoot, err := filepath.Abs(filepath.Join("..", ".."))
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

	buildExe(t, moduleRoot, trpExe, "./cmd/trp", "-s -w")
	buildExe(t, moduleRoot, trpwExe, "./cmd/trpw", "-s -w -H=windowsgui")
	buildExe(t, moduleRoot, exampleExe, "./cmd/task_example", "-s -w")
	buildExe(t, moduleRoot, playVideoExe, "./cmd/task_play_video", "-s -w")

	psDemoDir := filepath.Join(tasksDir, "ps_demo")
	if err := os.MkdirAll(psDemoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, fileName := range []string{"task.ps_demo.json", "task.ps_demo.ps1"} {
		src := filepath.Join(moduleRoot, "examples", "plugin-manifest", fileName)
		raw, err := os.ReadFile(src)
		if err != nil {
			t.Fatalf("read %s: %v", src, err)
		}
		if err := os.WriteFile(filepath.Join(psDemoDir, fileName), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	otherCwd := os.TempDir()

	code, out, errOut := runExe(trpExe, otherCwd, "help")
	if code != 0 || !strings.Contains(out, "Idiomatic Go") {
		t.Fatalf("help failed: code=%d out=%q err=%q", code, out, errOut)
	}

	code, out, errOut = runExe(trpExe, otherCwd, "info")
	if code != 0 {
		t.Fatalf("info failed: code=%d err=%q", code, errOut)
	}
	for _, want := range []string{"trpw.exe", "example", "play_video", "ps_demo", "Gefundene Tasks (3):"} {
		if !strings.Contains(out, want) {
			t.Fatalf("info missing %q:\n%s", want, out)
		}
	}

	code, out, errOut = runExe(trpExe, otherCwd, "trp://ps_demo?name=Steve&verbose&tag=ps&tag=manifest")
	if code != 0 {
		t.Fatalf("ps_demo failed: code=%d out=%q err=%q", code, out, errOut)
	}
	for _, want := range []string{
		"TRP_DEMO_GREETING:      Grüße",
		"[ps_demo] Values['tag'] = [ps, manifest]",
		"Grüße Steve aus PowerShell",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("ps_demo output missing %q:\n%s", want, out)
		}
	}

	code, _, errOut = runExe(trpExe, otherCwd, "trp://ps_demo?fail")
	if code != 2 || !strings.Contains(errOut, "Simulierter Fehler aus dem PowerShell-Manifest-Plugin.") {
		t.Fatalf("ps_demo fail test: code=%d err=%q", code, errOut)
	}

	code, out, errOut = runExe(trpExe, otherCwd, "trp://example?name=Steve&verbose&tag=go&tag=idiomatic")
	if code != 0 {
		t.Fatalf("example failed: code=%d out=%q err=%q", code, out, errOut)
	}
	for _, want := range []string{"[example] Values['tag'] = [go idiomatic]", "Hallo, Steve!"} {
		if !strings.Contains(out, want) {
			t.Fatalf("example output missing %q:\n%s", want, out)
		}
	}

	code, out, errOut = runExe(trpwExe, otherCwd, "info")
	if code != 0 || !strings.Contains(out, "Windows-GUI ohne Konsolenfenster") {
		t.Fatalf("trpw info failed: code=%d out=%q err=%q", code, out, errOut)
	}

	code, _, errOut = runExe(trpExe, otherCwd, "trp://missing_plugin")
	if code != 1 || !strings.Contains(errOut, "Task nicht gefunden") {
		t.Fatalf("expected missing task error, got code=%d err=%q", code, errOut)
	}

	code, _, errOut = runExe(trpExe, otherCwd, "trp://../escape")
	if code != 1 || !strings.Contains(errOut, "Path Traversal") {
		t.Fatalf("expected traversal error, got code=%d err=%q", code, errOut)
	}
}
