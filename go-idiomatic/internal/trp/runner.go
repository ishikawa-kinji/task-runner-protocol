package trp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"trp-idiomatic/pkg/trpsdk"
)

const createNoWindowFlag = 0x08000000

// ErrTaskNotFound zeigt an, dass kein passendes Plugin-Executable gefunden wurde.
var ErrTaskNotFound = errors.New("Task nicht gefunden")

// PluginInfo beschreibt ein gefundenes Plugin inklusive eventuellem Inspektionsfehler.
type PluginInfo struct {
	TaskName    string
	PluginPath  string
	Description string
	Err         error
}

// GetSearchDirectories liefert die primären Suchpfade für `task.<name>.exe`.
func GetSearchDirectories(baseDir string) []string {
	fullBase := cleanAbsPath(baseDir)
	return []string{fullBase, filepath.Join(fullBase, "tasks")}
}

// ResolvePluginPath sucht `task.<name>.exe` innerhalb der zulässigen Unterpfade von `baseDir`.
func ResolvePluginPath(baseDir, taskName string) string {
	if !IsValidTaskName(taskName) {
		return ""
	}

	fullBase := cleanAbsPath(baseDir)
	exeName := fmt.Sprintf("task.%s.exe", taskName)
	candidates := []string{
		filepath.Join(fullBase, exeName),
		filepath.Join(fullBase, "tasks", exeName),
		filepath.Join(fullBase, "tasks", taskName, exeName),
	}

	for _, candidate := range candidates {
		absCandidate := cleanAbsPath(candidate)
		if !isPathInsideDir(fullBase, absCandidate) {
			continue
		}
		if info, err := os.Stat(absCandidate); err == nil && !info.IsDir() {
			return absCandidate
		}
	}
	return ""
}

// Execute startet das passende Subprocess-Plugin mit Context-Weitergabe und direktem io.Writer-Logstream.
func Execute(ctx context.Context, req trpsdk.Request, baseDir string, logOut io.Writer) (string, error) {
	fullBase := cleanAbsPath(baseDir)
	pluginPath := ResolvePluginPath(fullBase, req.TaskName)
	if pluginPath == "" {
		exeName := fmt.Sprintf("task.%s.exe", req.TaskName)
		searched := []string{
			"  - " + filepath.Join(fullBase, exeName),
			"  - " + filepath.Join(fullBase, "tasks", exeName),
			"  - " + filepath.Join(fullBase, "tasks", req.TaskName, exeName),
		}
		return "", fmt.Errorf("%w: '%s'. Gesuchte Executables:\n%s", ErrTaskNotFound, req.TaskName, strings.Join(searched, "\n"))
	}

	if req.HostDirectory == "" {
		req.HostDirectory = fullBase
	}
	if req.Values == nil {
		req.Values = map[string][]string{}
	}

	stdinBytes, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("Request konnte nicht serialisiert werden: %w", err)
	}

	if logOut == nil {
		logOut = io.Discard
	}

	cmd := exec.CommandContext(ctx, pluginPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindowFlag}
	cmd.Stdin = bytes.NewReader(stdinBytes)
	var stdoutBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = logOut

	runErr := cmd.Run()
	exitCode := 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			return "", fmt.Errorf("Plugin '%s' konnte nicht ausgeführt werden: %w", pluginPath, runErr)
		}
	}

	trimmedOut := strings.TrimSpace(stdoutBuf.String())
	if strings.HasPrefix(trimmedOut, "{") {
		var res trpsdk.WireResult
		if err := json.Unmarshal([]byte(trimmedOut), &res); err == nil {
			status := res.Status
			if status == 0 && exitCode != 0 {
				status = exitCode
			}
			if status != 0 {
				msg := res.Message
				if strings.TrimSpace(msg) == "" {
					msg = fmt.Sprintf("Task '%s' wurde mit Status %d beendet.", req.TaskName, status)
				}
				return "", &trpsdk.ExitError{Code: status, Message: msg}
			}
			return res.Message, nil
		}
	}

	if exitCode != 0 {
		msg := trimmedOut
		if msg == "" {
			msg = fmt.Sprintf("Task '%s' wurde mit Exit-Code %d beendet.", req.TaskName, exitCode)
		}
		return "", &trpsdk.ExitError{Code: exitCode, Message: msg}
	}

	return trimmedOut, nil
}

// Discover durchsucht alle Suchpfade nach `task.*.exe` und fragt Metadaten per `--trp-describe` ab.
func Discover(ctx context.Context, baseDir string) []PluginInfo {
	fullBase := cleanAbsPath(baseDir)
	var discovered []string
	seen := make(map[string]struct{})

	addMatches := func(dir string) {
		matches, err := filepath.Glob(filepath.Join(dir, "task.*.exe"))
		if err != nil {
			return
		}
		for _, match := range matches {
			absMatch := cleanAbsPath(match)
			info, err := os.Stat(absMatch)
			if err != nil || info.IsDir() {
				continue
			}
			key := strings.ToLower(absMatch)
			if _, exists := seen[key]; !exists {
				seen[key] = struct{}{}
				discovered = append(discovered, absMatch)
			}
		}
	}

	addMatches(fullBase)

	tasksDir := filepath.Join(fullBase, "tasks")
	addMatches(tasksDir)

	if entries, err := os.ReadDir(tasksDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				addMatches(filepath.Join(tasksDir, entry.Name()))
			}
		}
	}

	plugins := make([]PluginInfo, 0, len(discovered))
	for _, pluginPath := range discovered {
		plugins = append(plugins, inspectPlugin(ctx, pluginPath))
	}

	sort.Slice(plugins, func(i, j int) bool {
		li, lj := strings.ToLower(plugins[i].TaskName), strings.ToLower(plugins[j].TaskName)
		if li != lj {
			return li < lj
		}
		return strings.ToLower(plugins[i].PluginPath) < strings.ToLower(plugins[j].PluginPath)
	})

	return plugins
}

func inspectPlugin(parentCtx context.Context, pluginPath string) PluginInfo {
	fileName := filepath.Base(pluginPath)
	fallbackName := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	lowerName := strings.ToLower(fileName)
	if strings.HasPrefix(lowerName, "task.") && strings.HasSuffix(lowerName, ".exe") && len(fileName) > len("task..exe") {
		fallbackName = fileName[len("task.") : len(fileName)-len(".exe")]
	}

	ctx, cancel := context.WithTimeout(parentCtx, 3*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, pluginPath, trpsdk.DescribeFlag)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindowFlag}

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderrBuf.String())
		if detail != "" {
			return PluginInfo{TaskName: fallbackName, PluginPath: pluginPath, Err: fmt.Errorf("%w (%s)", err, detail)}
		}
		return PluginInfo{TaskName: fallbackName, PluginPath: pluginPath, Err: err}
	}

	var desc trpsdk.DescribeResponse
	if err := json.Unmarshal(bytes.TrimSpace(stdoutBuf.Bytes()), &desc); err != nil {
		return PluginInfo{
			TaskName:   fallbackName,
			PluginPath: pluginPath,
			Err:        fmt.Errorf("ungültige JSON-Antwort auf %s: %w", trpsdk.DescribeFlag, err),
		}
	}

	effectiveName := fallbackName
	if strings.TrimSpace(desc.Name) != "" {
		if normalized, err := NormalizeTaskName(desc.Name); err == nil {
			effectiveName = normalized
		}
	}

	return PluginInfo{
		TaskName:    effectiveName,
		PluginPath:  pluginPath,
		Description: strings.TrimSpace(desc.Description),
	}
}

func cleanAbsPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return filepath.Clean(abs)
}

func isPathInsideDir(baseDir, candidate string) bool {
	prefix := strings.TrimRight(baseDir, `/\`) + string(os.PathSeparator)
	return strings.HasPrefix(strings.ToLower(candidate), strings.ToLower(prefix))
}
