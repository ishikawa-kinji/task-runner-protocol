package trp

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseURLAndSentinelErrors(t *testing.T) {
	req, err := ParseURL(`TRP://play-video/?filepath=D%3A%5CVideos%5CFilm+1.mp4&tag=go&tag=idiomatic&fullscreen`, `C:\TRP`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Protocol != "trp" || req.TaskName != "play_video" {
		t.Fatalf("unexpected header: %+v", req)
	}
	if got := req.ArgOr("FILEPATH", ""); got != `D:\Videos\Film 1.mp4` {
		t.Fatalf("filepath = %q", got)
	}
	if got := req.Args("tag"); !reflect.DeepEqual(got, []string{"go", "idiomatic"}) {
		t.Fatalf("Args('tag') = %v", got)
	}
	if !req.BoolArg("FULLSCREEN") {
		t.Fatal("expected fullscreen flag to be true")
	}

	for _, invalid := range []string{"", "http://x", "trp://", "trp://../evil", `trp://a\b`, "trp://x?k=%ZZ", "trp://x?k=%FF"} {
		if _, err := ParseURL(invalid, "."); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("ParseURL(%q) err = %v, want ErrInvalidURL", invalid, err)
		}
	}
}

func TestRegistrationAndPluginPaths(t *testing.T) {
	cmd, err := FormatExecutionCommand(`C:\Apps\TRP\trpw.exe`)
	if err != nil || cmd != `"C:\Apps\TRP\trpw.exe" "%1"` {
		t.Fatalf("FormatExecutionCommand = (%q, %v)", cmd, err)
	}
	_ = GetRegistrationStatus()

	base := t.TempDir()
	cliExe := filepath.Join(base, "trp.exe")
	guiExe := filepath.Join(base, "trpw.exe")
	_ = os.WriteFile(cliExe, []byte("cli"), 0o644)
	if got := ResolveHandlerExecutable(cliExe); got != cliExe {
		t.Fatalf("without trpw.exe got %q", got)
	}
	_ = os.WriteFile(guiExe, []byte("gui"), 0o644)
	if got := ResolveHandlerExecutable(cliExe); got != guiExe {
		t.Fatalf("with trpw.exe got %q", got)
	}

	tasksDir := filepath.Join(base, "tasks")
	subDir := filepath.Join(tasksDir, "demo")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rootPlugin := filepath.Join(base, "task.demo.exe")
	tasksPlugin := filepath.Join(tasksDir, "task.demo.exe")
	subPlugin := filepath.Join(subDir, "task.demo.exe")
	for _, p := range []string{subPlugin, tasksPlugin, rootPlugin} {
		_ = os.WriteFile(p, []byte("stub"), 0o644)
	}

	if got := ResolvePluginPath(base, "demo"); !strings.EqualFold(got, rootPlugin) {
		t.Fatalf("priority 1 = %q", got)
	}
	_ = os.Remove(rootPlugin)
	if got := ResolvePluginPath(base, "demo"); !strings.EqualFold(got, tasksPlugin) {
		t.Fatalf("priority 2 = %q", got)
	}
	_ = os.Remove(tasksPlugin)
	if got := ResolvePluginPath(base, "demo"); !strings.EqualFold(got, subPlugin) {
		t.Fatalf("priority 3 = %q", got)
	}
	if got := ResolvePluginPath(base, "../evil"); got != "" {
		t.Fatalf("traversal returned %q", got)
	}

	// .exe muss auf derselben Suchstufe vor .json priorisiert werden.
	hybridDir := filepath.Join(tasksDir, "hybrid")
	if err := os.MkdirAll(hybridDir, 0o755); err != nil {
		t.Fatal(err)
	}
	jsonSub := filepath.Join(hybridDir, "task.hybrid.json")
	exeSub := filepath.Join(hybridDir, "task.hybrid.exe")
	_ = os.WriteFile(jsonSub, []byte(`{"command":"powershell.exe"}`), 0o644)
	if got := ResolvePluginPath(base, "hybrid"); !strings.EqualFold(got, jsonSub) {
		t.Fatalf("manifest fallback got %q, want %q", got, jsonSub)
	}
	_ = os.WriteFile(exeSub, []byte("exe"), 0o644)
	if got := ResolvePluginPath(base, "hybrid"); !strings.EqualFold(got, exeSub) {
		t.Fatalf("exe priority got %q, want %q", got, exeSub)
	}
}

func TestManifestLoadingEnvMergeAndStaticDiscovery(t *testing.T) {
	hostDir := t.TempDir()
	manifestDir := filepath.Join(hostDir, "tasks", "script_demo")
	if err := os.MkdirAll(manifestDir, 0o755); err != nil {
		t.Fatal(err)
	}

	manifestPath := filepath.Join(manifestDir, "task.script_demo.json")
	manifestJSON := `{
  "name": "script_demo",
  "description": "Statische Beschreibung ohne Subprocess-Start",
  "command": ".\\bin\\tool.exe",
  "args": ["--root", "${hostDir}", "--here", "${manifestDir}"],
  "workingDir": "${manifestDir}",
  "env": {
    "TRP_GREETING": "Hallo",
    "TRP_ORIGIN": "${hostDir}"
  }
}`
	if err := os.WriteFile(manifestPath, []byte(manifestJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	m, err := loadPluginManifest(manifestPath, hostDir)
	if err != nil {
		t.Fatalf("loadPluginManifest failed: %v", err)
	}
	wantCmd := filepath.Join(manifestDir, "bin", "tool.exe")
	if !strings.EqualFold(m.Command, wantCmd) {
		t.Fatalf("Command = %q, want %q", m.Command, wantCmd)
	}
	if !reflect.DeepEqual(m.Args, []string{"--root", cleanAbsPath(hostDir), "--here", cleanAbsPath(manifestDir)}) {
		t.Fatalf("Args = %v", m.Args)
	}
	if !strings.EqualFold(m.WorkingDir, manifestDir) {
		t.Fatalf("WorkingDir = %q, want %q", m.WorkingDir, manifestDir)
	}
	if m.Env["TRP_GREETING"] != "Hallo" || !strings.EqualFold(m.Env["TRP_ORIGIN"], hostDir) {
		t.Fatalf("Env = %+v", m.Env)
	}

	merged := mergeEnv([]string{"Path=C:\\Windows", "TRP_GREETING=Old"}, map[string]string{
		"trp_greeting": "New",
		"EXTRA_VAR":    "42",
	})
	if !reflect.DeepEqual(merged, []string{"Path=C:\\Windows", "trp_greeting=New", "EXTRA_VAR=42"}) {
		t.Fatalf("mergeEnv = %v", merged)
	}

	// Defekte Manifeste sowie dynamischer --trp-describe-Fallback testen
	_ = os.WriteFile(filepath.Join(hostDir, "tasks", "task.bad_json.json"), []byte("{kaputt"), 0o644)
	_ = os.WriteFile(filepath.Join(hostDir, "tasks", "task.no_cmd.json"), []byte(`{"description":"x"}`), 0o644)
	dynScriptPath := filepath.Join(hostDir, "tasks", "dyn_describe.ps1")
	_ = os.WriteFile(
		dynScriptPath,
		[]byte("if ($args[0] -eq '--trp-describe') { '{\"name\":\"ps_dyn\",\"description\":\"Dyn-Describe\"}' }\n"),
		0o644,
	)
	_ = os.WriteFile(
		filepath.Join(hostDir, "tasks", "task.ps_dyn.json"),
		[]byte(`{
  "command": "powershell.exe",
  "args": ["-NoProfile", "-ExecutionPolicy", "Bypass", "-File", "${manifestDir}\\dyn_describe.ps1"]
}`),
		0o644,
	)

	plugins := Discover(context.Background(), hostDir)
	byName := make(map[string]PluginInfo, len(plugins))
	for _, p := range plugins {
		byName[p.TaskName] = p
	}

	// script_demo verweist auf nicht existierendes .\bin\tool.exe, darf aber statisch ohne Fehler entdeckt werden!
	if sd := byName["script_demo"]; sd.Err != nil || sd.Description != "Statische Beschreibung ohne Subprocess-Start" {
		t.Fatalf("static discovery failed: %+v", sd)
	}
	if bj := byName["bad_json"]; bj.Err == nil {
		t.Fatalf("expected error for invalid JSON manifest: %+v", bj)
	}
	if nc := byName["no_cmd"]; nc.Err == nil {
		t.Fatalf("expected error for missing command: %+v", nc)
	}
	if dyn := byName["ps_dyn"]; dyn.Err != nil || dyn.Description != "Dyn-Describe" {
		t.Fatalf("dynamic describe fallback failed: %+v", dyn)
	}
}

func TestAppRunInProcessWithInjectablePresenter(t *testing.T) {
	base := t.TempDir()
	tasksDir := filepath.Join(base, "tasks")
	if err := os.MkdirAll(tasksDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Echtes Mini-Plugin kompilieren, um App.Run komplett in-process über ConsolePresenter zu testen.
	pluginSrc := t.TempDir()
	modRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(
		filepath.Join(pluginSrc, "go.mod"),
		[]byte("module mini\n\ngo 1.24\n\nrequire trp v0.0.0\n\nreplace trp => "+modRoot+"\n"),
		0o644,
	)
	_ = os.WriteFile(
		filepath.Join(pluginSrc, "main.go"),
		[]byte(`package main

import (
	"context"
	"trp/pkg/trpsdk"
)

func main() {
	trpsdk.Run("echo_mini", "In-Process DI Test", func(_ context.Context, req trpsdk.Request) (string, error) {
		req.Log("stderr-via-iowriter")
		if req.BoolArg("fail") {
			return "", trpsdk.Exit(7, "exit-seven")
		}
		return "OK:" + req.ArgOr("name", "Gast"), nil
	})
}
`),
		0o644,
	)

	buildCmd := exec.Command("go", "build", "-o", filepath.Join(tasksDir, "task.echo_mini.exe"), ".")
	buildCmd.Dir = pluginSrc
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build mini plugin: %v\n%s", err, string(out))
	}
	_ = os.WriteFile(filepath.Join(tasksDir, "task.broken.exe"), []byte("invalid-exe"), 0o644)

	var outBuf, errBuf bytes.Buffer
	app := App{
		ExePath:   filepath.Join(base, "trp.exe"),
		BaseDir:   base,
		Presenter: ConsolePresenter{Out: &outBuf, Err: &errBuf},
	}
	ctx := context.Background()

	if code := app.Run(ctx, []string{"info"}); code != 0 {
		t.Fatalf("info exit = %d, err = %s", code, errBuf.String())
	}
	infoOut := outBuf.String()
	if !strings.Contains(infoOut, "echo_mini: In-Process DI Test") || !strings.Contains(infoOut, "broken [FEHLER:") {
		t.Fatalf("unexpected info output:\n%s", infoOut)
	}

	outBuf.Reset()
	errBuf.Reset()
	if code := app.Run(ctx, []string{"trp://echo_mini?name=Go"}); code != 0 {
		t.Fatalf("task exit = %d, err = %s", code, errBuf.String())
	}
	if !strings.Contains(outBuf.String(), "stderr-via-iowriter") || !strings.Contains(outBuf.String(), "OK:Go") {
		t.Fatalf("unexpected task stdout:\n%s", outBuf.String())
	}

	outBuf.Reset()
	errBuf.Reset()
	if code := app.Run(ctx, []string{"trp://echo_mini?fail"}); code != 7 {
		t.Fatalf("fail exit = %d, want 7 (err=%s)", code, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "exit-seven") {
		t.Fatalf("expected exit-seven on errBuf, got %q", errBuf.String())
	}
}
