// Package plugins sucht, inspiziert und startet dynamische Subprocess-Plugins (task.<name>.exe).
package plugins

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"trp/internal/protocol"
	"trp/pkg/trpsdk"
)

const createNoWindowFlag = 0x08000000

// TaskDescriptor beschreibt ein gefundenes Plugin-Executable für `trp info`.
type TaskDescriptor struct {
	TaskName    string
	PluginPath  string
	Description string
	LoadError   string
}

// GetSearchDirectories liefert die primären Suchverzeichnisse für Plugin-Executables.
func GetSearchDirectories(baseDir string) []string {
	fullBase := cleanAbsPath(baseDir)
	return []string{
		fullBase,
		filepath.Join(fullBase, "tasks"),
	}
}

// ResolvePluginPath sucht `task.<name>.exe` innerhalb der zulässigen Suchpfade von `baseDir`.
func ResolvePluginPath(baseDir, taskName string) string {
	if !protocol.IsValidTaskName(taskName) {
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
		info, err := os.Stat(absCandidate)
		if err == nil && !info.IsDir() {
			return absCandidate
		}
	}

	return ""
}

// ExecuteTask startet das passende Plugin als Subprocess mit JSON über stdin/stdout und Live-Logs über stderr.
func ExecuteTask(u protocol.TrpUrl, baseDir string, log func(string)) trpsdk.Result {
	fullBase := cleanAbsPath(baseDir)
	pluginPath := ResolvePluginPath(fullBase, u.TaskName)
	if pluginPath == "" {
		exeName := fmt.Sprintf("task.%s.exe", u.TaskName)
		searched := []string{
			"  - " + filepath.Join(fullBase, exeName),
			"  - " + filepath.Join(fullBase, "tasks", exeName),
			"  - " + filepath.Join(fullBase, "tasks", u.TaskName, exeName),
		}
		return trpsdk.Fail(
			1,
			fmt.Sprintf("Task '%s' nicht gefunden. Gesuchte Executables:\n%s", u.TaskName, strings.Join(searched, "\n")),
		)
	}

	argsMap := u.Arguments
	if argsMap == nil {
		argsMap = map[string]string{}
	}

	ctxPayload := trpsdk.Context{
		Protocol:      u.Protocol,
		TaskName:      u.TaskName,
		RawTaskPath:   u.RawTaskPath,
		RawURL:        u.RawURL,
		Arguments:     argsMap,
		HostDirectory: fullBase,
	}

	stdinBytes, err := json.Marshal(ctxPayload)
	if err != nil {
		return trpsdk.Fail(1, fmt.Sprintf("Task-Kontext konnte nicht serialisiert werden: %v", err))
	}

	cmd := exec.Command(pluginPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindowFlag}
	cmd.Stdin = bytes.NewReader(stdinBytes)

	var stdoutBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf

	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return trpsdk.Fail(1, fmt.Sprintf("Stderr-Pipe für '%s' fehlgeschlagen: %v", u.TaskName, err))
	}

	if err := cmd.Start(); err != nil {
		return trpsdk.Fail(1, fmt.Sprintf("Plugin '%s' konnte nicht gestartet werden: %v", pluginPath, err))
	}

	scanDone := make(chan struct{})
	go func() {
		defer close(scanDone)
		scanner := bufio.NewScanner(stderrPipe)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			if log != nil {
				log(scanner.Text())
			}
		}
	}()

	waitErr := cmd.Wait()
	<-scanDone

	exitCode := 0
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			return trpsdk.Fail(1, fmt.Sprintf("Fehler beim Warten auf Task '%s': %v", u.TaskName, waitErr))
		}
	}

	trimmedOut := strings.TrimSpace(stdoutBuf.String())
	if strings.HasPrefix(trimmedOut, "{") {
		var res trpsdk.Result
		if err := json.Unmarshal([]byte(trimmedOut), &res); err == nil {
			if res.Status == 0 && exitCode != 0 {
				res.Status = exitCode
			}
			return res
		}
	}

	if exitCode != 0 {
		msg := trimmedOut
		if msg == "" {
			msg = fmt.Sprintf("Task '%s' wurde mit Exit-Code %d beendet.", u.TaskName, exitCode)
		}
		return trpsdk.Fail(exitCode, msg)
	}

	return trpsdk.Ok(trimmedOut)
}

// DiscoverTasks sucht alle `task.*.exe` in den Suchpfaden und fragt deren Metadaten via `--trp-describe` ab.
func DiscoverTasks(baseDir string) []TaskDescriptor {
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

	descriptors := make([]TaskDescriptor, 0, len(discovered))
	for _, pluginPath := range discovered {
		descriptors = append(descriptors, inspectPlugin(pluginPath))
	}

	sort.Slice(descriptors, func(i, j int) bool {
		li := strings.ToLower(descriptors[i].TaskName)
		lj := strings.ToLower(descriptors[j].TaskName)
		if li != lj {
			return li < lj
		}
		return strings.ToLower(descriptors[i].PluginPath) < strings.ToLower(descriptors[j].PluginPath)
	})

	return descriptors
}

func inspectPlugin(pluginPath string) TaskDescriptor {
	fileName := filepath.Base(pluginPath)
	fallbackName := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	lowerName := strings.ToLower(fileName)
	if strings.HasPrefix(lowerName, "task.") && strings.HasSuffix(lowerName, ".exe") && len(fileName) > len("task..exe") {
		fallbackName = fileName[len("task.") : len(fileName)-len(".exe")]
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, pluginPath, trpsdk.DescribeFlag)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindowFlag}

	var stdoutBuf bytes.Buffer
	var stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderrBuf.String())
		if detail != "" {
			return TaskDescriptor{
				TaskName:   fallbackName,
				PluginPath: pluginPath,
				LoadError:  fmt.Sprintf("%v (%s)", err, detail),
			}
		}
		return TaskDescriptor{
			TaskName:   fallbackName,
			PluginPath: pluginPath,
			LoadError:  err.Error(),
		}
	}

	var desc trpsdk.DescribeResponse
	if err := json.Unmarshal(bytes.TrimSpace(stdoutBuf.Bytes()), &desc); err != nil {
		return TaskDescriptor{
			TaskName:   fallbackName,
			PluginPath: pluginPath,
			LoadError:  fmt.Sprintf("Ungültige JSON-Antwort auf %s: %v", trpsdk.DescribeFlag, err),
		}
	}

	effectiveName := fallbackName
	if strings.TrimSpace(desc.Name) != "" {
		if normalized, err := protocol.NormalizeTaskName(desc.Name); err == nil {
			effectiveName = normalized
		}
	}

	return TaskDescriptor{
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
