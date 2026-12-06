package plugins

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"trp/internal/protocol"
)

func TestResolvePluginPathPriorityAndTraversalGuard(t *testing.T) {
	base := t.TempDir()
	tasksDir := filepath.Join(base, "tasks")
	subDir := filepath.Join(tasksDir, "alpha")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	rootExe := filepath.Join(base, "task.alpha.exe")
	tasksExe := filepath.Join(tasksDir, "task.alpha.exe")
	subExe := filepath.Join(subDir, "task.alpha.exe")

	for _, p := range []string{subExe, tasksExe, rootExe} {
		if err := os.WriteFile(p, []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if got := ResolvePluginPath(base, "alpha"); !strings.EqualFold(got, rootExe) {
		t.Fatalf("priority 1 got %q, want %q", got, rootExe)
	}
	_ = os.Remove(rootExe)

	if got := ResolvePluginPath(base, "alpha"); !strings.EqualFold(got, tasksExe) {
		t.Fatalf("priority 2 got %q, want %q", got, tasksExe)
	}
	_ = os.Remove(tasksExe)

	if got := ResolvePluginPath(base, "alpha"); !strings.EqualFold(got, subExe) {
		t.Fatalf("priority 3 got %q, want %q", got, subExe)
	}

	if got := ResolvePluginPath(base, "../evil"); got != "" {
		t.Fatalf("expected empty path for traversal, got %q", got)
	}
}

func TestDiscoverAndExecuteCompiledPlugin(t *testing.T) {
	base := t.TempDir()
	tasksDir := filepath.Join(base, "tasks")
	if err := os.MkdirAll(tasksDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Temporäres Go-Plugin kompilieren, um echtes Subprocess-JSON + stderr-Streaming zu testen.
	pluginSrcDir := t.TempDir()
	modRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	goModContent := "module testplugin\n\ngo 1.24\n\nrequire trp v0.0.0\n\nreplace trp => " + modRoot + "\n"
	if err := os.WriteFile(filepath.Join(pluginSrcDir, "go.mod"), []byte(goModContent), 0o644); err != nil {
		t.Fatal(err)
	}

	pluginCode := `package main

import "trp/pkg/trpsdk"

func main() {
	trpsdk.Run("mini", "Mini-Testplugin", func(ctx trpsdk.Context) trpsdk.Result {
		ctx.Log("streamed-log-line")
		if ctx.BoolArg("fail") {
			return trpsdk.Fail(3, "gewollter Fehler")
		}
		return trpsdk.Ok("Hi " + ctx.ArgOr("who", "Gast"))
	})
}
`
	if err := os.WriteFile(filepath.Join(pluginSrcDir, "main.go"), []byte(pluginCode), 0o644); err != nil {
		t.Fatal(err)
	}

	builtPlugin := filepath.Join(tasksDir, "task.mini.exe")
	buildCmd := exec.Command("go", "build", "-o", builtPlugin, ".")
	buildCmd.Dir = pluginSrcDir
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build temp plugin failed: %v\n%s", err, string(out))
	}

	// Zusätzlich eine defekte Fake-EXE anlegen -> DiscoverTasks darf nicht abbrechen.
	brokenExe := filepath.Join(tasksDir, "task.broken.exe")
	if err := os.WriteFile(brokenExe, []byte("not-a-valid-exe"), 0o644); err != nil {
		t.Fatal(err)
	}

	descriptors := DiscoverTasks(base)
	if len(descriptors) != 2 {
		t.Fatalf("DiscoverTasks len = %d, want 2 (%+v)", len(descriptors), descriptors)
	}

	byName := make(map[string]TaskDescriptor)
	for _, d := range descriptors {
		byName[d.TaskName] = d
	}

	mini, ok := byName["mini"]
	if !ok || mini.LoadError != "" || mini.Description != "Mini-Testplugin" {
		t.Fatalf("unexpected mini descriptor: %+v", mini)
	}
	broken, ok := byName["broken"]
	if !ok || broken.LoadError == "" {
		t.Fatalf("expected LoadError for broken exe: %+v", broken)
	}

	uOk, err := protocol.Parse("trp://mini?who=Go127")
	if err != nil {
		t.Fatal(err)
	}
	var logs []string
	resOk := ExecuteTask(uOk, base, func(line string) {
		logs = append(logs, line)
	})
	if resOk.Status != 0 || resOk.Message != "Hi Go127" {
		t.Fatalf("unexpected ExecuteTask ok result: %+v", resOk)
	}
	if len(logs) != 1 || logs[0] != "streamed-log-line" {
		t.Fatalf("unexpected streamed logs: %+v", logs)
	}

	uFail, err := protocol.Parse("trp://mini?fail")
	if err != nil {
		t.Fatal(err)
	}
	resFail := ExecuteTask(uFail, base, nil)
	if resFail.Status != 3 || resFail.Message != "gewollter Fehler" {
		t.Fatalf("unexpected ExecuteTask fail result: %+v", resFail)
	}

	uMissing, err := protocol.Parse("trp://missing_task")
	if err != nil {
		t.Fatal(err)
	}
	resMissing := ExecuteTask(uMissing, base, nil)
	if resMissing.Status == 0 || !strings.Contains(resMissing.Message, "nicht gefunden") {
		t.Fatalf("unexpected missing task result: %+v", resMissing)
	}
}
