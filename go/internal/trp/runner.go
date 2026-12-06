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

	"trp/pkg/trpsdk"
)

const createNoWindowFlag = 0x08000000

// ErrTaskNotFound zeigt an, dass kein passendes Plugin-Executable oder Manifest gefunden wurde.
var ErrTaskNotFound = errors.New("Task nicht gefunden")

// PluginInfo beschreibt ein gefundenes Plugin (Executable oder Manifest) inklusive eventuellem Fehler.
type PluginInfo struct {
	TaskName    string
	PluginPath  string
	Description string
	Err         error
}

// PluginManifest beschreibt ein sprachneutrales Interpreter-Manifest (task.<name>.json).
type PluginManifest struct {
	Name        string            `json:"name,omitempty"`
	Description string            `json:"description,omitempty"`
	Command     string            `json:"command"`
	Args        []string          `json:"args,omitempty"`
	WorkingDir  string            `json:"workingDir,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
}

// GetSearchDirectories liefert die primären Suchpfade für `task.<name>.exe` und `task.<name>.json`.
func GetSearchDirectories(baseDir string) []string {
	fullBase := cleanAbsPath(baseDir)
	return []string{fullBase, filepath.Join(fullBase, "tasks")}
}

// ResolvePluginPath sucht pro Suchstufe erst `task.<name>.exe` und dann `task.<name>.json`.
func ResolvePluginPath(baseDir, taskName string) string {
	if !IsValidTaskName(taskName) {
		return ""
	}

	fullBase := cleanAbsPath(baseDir)
	exeName := fmt.Sprintf("task.%s.exe", taskName)
	jsonName := fmt.Sprintf("task.%s.json", taskName)

	candidates := []string{
		filepath.Join(fullBase, exeName),
		filepath.Join(fullBase, jsonName),
		filepath.Join(fullBase, "tasks", exeName),
		filepath.Join(fullBase, "tasks", jsonName),
		filepath.Join(fullBase, "tasks", taskName, exeName),
		filepath.Join(fullBase, "tasks", taskName, jsonName),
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

// Execute startet das passende Subprocess-Plugin (.exe oder .json-Manifest) mit direktem io.Writer-Logstream.
func Execute(ctx context.Context, req trpsdk.Request, baseDir string, logOut io.Writer) (string, error) {
	fullBase := cleanAbsPath(baseDir)
	pluginPath := ResolvePluginPath(fullBase, req.TaskName)
	if pluginPath == "" {
		exeName := fmt.Sprintf("task.%s.exe", req.TaskName)
		jsonName := fmt.Sprintf("task.%s.json", req.TaskName)
		searched := []string{
			"  - " + filepath.Join(fullBase, exeName) + " (.json)",
			"  - " + filepath.Join(fullBase, "tasks", exeName) + " (.json)",
			"  - " + filepath.Join(fullBase, "tasks", req.TaskName, jsonName),
		}
		return "", fmt.Errorf("%w: '%s'. Gesuchte Plugins:\n%s", ErrTaskNotFound, req.TaskName, strings.Join(searched, "\n"))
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

	cmd, err := buildPluginCommand(ctx, pluginPath, fullBase)
	if err != nil {
		return "", err
	}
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

// Discover durchsucht alle Suchpfade nach `task.*.exe` und `task.*.json`.
func Discover(ctx context.Context, baseDir string) []PluginInfo {
	fullBase := cleanAbsPath(baseDir)
	var discovered []string
	seen := make(map[string]struct{})

	addMatches := func(dir string) {
		for _, pattern := range []string{"task.*.exe", "task.*.json"} {
			matches, err := filepath.Glob(filepath.Join(dir, pattern))
			if err != nil {
				continue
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
		plugins = append(plugins, inspectPlugin(ctx, pluginPath, fullBase))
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

func expandManifestString(raw, manifestDir, hostDir string) string {
	return strings.NewReplacer(
		"${manifestDir}", manifestDir,
		"${hostDir}", hostDir,
	).Replace(raw)
}

func loadPluginManifest(manifestPath, hostDir string) (PluginManifest, error) {
	rawBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		return PluginManifest{}, fmt.Errorf("Manifest '%s' konnte nicht gelesen werden: %w", manifestPath, err)
	}

	var m PluginManifest
	if err := json.Unmarshal(rawBytes, &m); err != nil {
		return PluginManifest{}, fmt.Errorf("ungültiges JSON in Manifest '%s': %w", filepath.Base(manifestPath), err)
	}

	manifestDir := filepath.Dir(cleanAbsPath(manifestPath))
	cleanHost := cleanAbsPath(hostDir)

	m.Command = strings.TrimSpace(expandManifestString(m.Command, manifestDir, cleanHost))
	if m.Command == "" {
		return PluginManifest{}, fmt.Errorf("Manifest '%s' enthält kein gültiges 'command'-Feld", filepath.Base(manifestPath))
	}
	if strings.ContainsAny(m.Command, `/\`) && !filepath.IsAbs(m.Command) {
		m.Command = cleanAbsPath(filepath.Join(manifestDir, m.Command))
	}

	if len(m.Args) > 0 {
		expandedArgs := make([]string, len(m.Args))
		for i, arg := range m.Args {
			expandedArgs[i] = expandManifestString(arg, manifestDir, cleanHost)
		}
		m.Args = expandedArgs
	}

	m.WorkingDir = strings.TrimSpace(expandManifestString(m.WorkingDir, manifestDir, cleanHost))
	if m.WorkingDir == "" {
		m.WorkingDir = manifestDir
	} else if !filepath.IsAbs(m.WorkingDir) {
		m.WorkingDir = cleanAbsPath(filepath.Join(manifestDir, m.WorkingDir))
	}

	if len(m.Env) > 0 {
		expandedEnv := make(map[string]string, len(m.Env))
		for k, v := range m.Env {
			trimmedKey := strings.TrimSpace(k)
			if trimmedKey == "" {
				continue
			}
			expandedEnv[trimmedKey] = expandManifestString(v, manifestDir, cleanHost)
		}
		m.Env = expandedEnv
	}

	return m, nil
}

func mergeEnv(base []string, overrides map[string]string) []string {
	merged := make([]string, len(base), len(base)+len(overrides))
	copy(merged, base)

	if len(overrides) == 0 {
		return merged
	}

	indexByKey := make(map[string]int, len(merged))
	for i, entry := range merged {
		if eqIdx := strings.IndexByte(entry, '='); eqIdx > 0 {
			indexByKey[strings.ToLower(entry[:eqIdx])] = i
		}
	}

	keys := make([]string, 0, len(overrides))
	for k := range overrides {
		if strings.TrimSpace(k) != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	for _, k := range keys {
		pair := k + "=" + overrides[k]
		lowerKey := strings.ToLower(k)
		if idx, exists := indexByKey[lowerKey]; exists {
			merged[idx] = pair
		} else {
			indexByKey[lowerKey] = len(merged)
			merged = append(merged, pair)
		}
	}

	return merged
}

func buildPluginCommand(ctx context.Context, pluginPath, hostDir string, extraArgs ...string) (*exec.Cmd, error) {
	if strings.EqualFold(filepath.Ext(pluginPath), ".json") {
		manifest, err := loadPluginManifest(pluginPath, hostDir)
		if err != nil {
			return nil, err
		}

		cmdArgs := make([]string, 0, len(manifest.Args)+len(extraArgs))
		cmdArgs = append(cmdArgs, manifest.Args...)
		cmdArgs = append(cmdArgs, extraArgs...)

		cmd := exec.CommandContext(ctx, manifest.Command, cmdArgs...)
		cmd.Dir = manifest.WorkingDir
		if len(manifest.Env) > 0 {
			cmd.Env = mergeEnv(os.Environ(), manifest.Env)
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindowFlag}
		return cmd, nil
	}

	cmd := exec.CommandContext(ctx, pluginPath, extraArgs...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindowFlag}
	return cmd, nil
}

func inspectPlugin(parentCtx context.Context, pluginPath, hostDir string) PluginInfo {
	fileName := filepath.Base(pluginPath)
	ext := filepath.Ext(fileName)
	fallbackName := strings.TrimSuffix(fileName, ext)
	lowerName := strings.ToLower(fileName)
	if strings.HasPrefix(lowerName, "task.") && len(fileName) > len("task.")+len(ext) {
		fallbackName = fileName[len("task.") : len(fileName)-len(ext)]
	}

	effectiveName := fallbackName
	if strings.EqualFold(ext, ".json") {
		manifest, err := loadPluginManifest(pluginPath, hostDir)
		if err != nil {
			return PluginInfo{TaskName: fallbackName, PluginPath: pluginPath, Err: err}
		}

		if strings.TrimSpace(manifest.Name) != "" {
			if normalized, err := NormalizeTaskName(manifest.Name); err == nil {
				effectiveName = normalized
			}
		}

		if desc := strings.TrimSpace(manifest.Description); desc != "" {
			return PluginInfo{
				TaskName:    effectiveName,
				PluginPath:  pluginPath,
				Description: desc,
			}
		}
	}

	ctx, cancel := context.WithTimeout(parentCtx, 3*time.Second)
	defer cancel()

	cmd, err := buildPluginCommand(ctx, pluginPath, hostDir, trpsdk.DescribeFlag)
	if err != nil {
		return PluginInfo{TaskName: effectiveName, PluginPath: pluginPath, Err: err}
	}

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderrBuf.String())
		if detail != "" {
			return PluginInfo{TaskName: effectiveName, PluginPath: pluginPath, Err: fmt.Errorf("%w (%s)", err, detail)}
		}
		return PluginInfo{TaskName: effectiveName, PluginPath: pluginPath, Err: err}
	}

	var desc trpsdk.DescribeResponse
	if err := json.Unmarshal(bytes.TrimSpace(stdoutBuf.Bytes()), &desc); err != nil {
		return PluginInfo{
			TaskName:   effectiveName,
			PluginPath: pluginPath,
			Err:        fmt.Errorf("ungültige JSON-Antwort auf %s: %w", trpsdk.DescribeFlag, err),
		}
	}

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
