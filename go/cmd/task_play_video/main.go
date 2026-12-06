package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"trp/internal/winapi"
	"trp/pkg/trpsdk"
)

const defaultMovieMetaPath = `E:\Videos\Filme\_meta.json`

func main() {
	trpsdk.Run(
		"play_video",
		"Spielt ein Video in VLC ab (Parameter: filepath oder type+id, optional fullscreen=1).",
		handlePlayVideo,
	)
}

func handlePlayVideo(ctx trpsdk.Context) trpsdk.Result {
	vlcPath := findVlcExecutable()
	if vlcPath == "" {
		return trpsdk.Fail(
			1,
			`VLC wurde nicht gefunden (geprüft: HKLM\SOFTWARE\VideoLAN\VLC sowie Standard-Installationspfade).`,
		)
	}

	mediaPath, err := resolveMediaPath(ctx)
	if err != nil {
		return trpsdk.Fail(1, err.Error())
	}

	fullscreen := ctx.BoolArg("fullscreen")
	args := buildVlcArgs(mediaPath, fullscreen)

	suffix := ""
	if fullscreen {
		suffix = " --fullscreen"
	}
	ctx.Logf(`Starte VLC: "%s" "%s"%s`, vlcPath, mediaPath, suffix)

	cmd := exec.Command(vlcPath, args...)
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return trpsdk.Result{Status: exitErr.ExitCode()}
		}
		return trpsdk.Fail(1, fmt.Sprintf("VLC-Prozess konnte nicht gestartet werden: %v", err))
	}

	return trpsdk.Ok()
}

func buildVlcArgs(mediaPath string, fullscreen bool) []string {
	if fullscreen {
		return []string{mediaPath, "--fullscreen"}
	}
	return []string{mediaPath}
}

func findVlcExecutable() string {
	for _, view := range []uint32{winapi.KEY_WOW64_64KEY, winapi.KEY_WOW64_32KEY} {
		for _, valueName := range []string{"", "InstallDir"} {
			raw, err := winapi.ReadString(syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\VideoLAN\VLC`, valueName, view)
			if err != nil || strings.TrimSpace(raw) == "" {
				continue
			}

			if valueName == "" && isRegularFile(raw) {
				return raw
			}

			candidate := filepath.Join(raw, "vlc.exe")
			if isRegularFile(candidate) {
				return candidate
			}
		}
	}

	for _, envName := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		root := os.Getenv(envName)
		if root == "" {
			continue
		}
		candidate := filepath.Join(root, "VideoLAN", "VLC", "vlc.exe")
		if isRegularFile(candidate) {
			return candidate
		}
	}

	return ""
}

func resolveMediaPath(ctx trpsdk.Context) (string, error) {
	if direct, ok := ctx.Arg("filepath"); ok && strings.TrimSpace(direct) != "" {
		return direct, nil
	}

	mediaType, hasType := ctx.Arg("type")
	mediaID, hasID := ctx.Arg("id")
	if !hasType || strings.TrimSpace(mediaType) == "" || !hasID || strings.TrimSpace(mediaID) == "" {
		return "", errors.New("Bitte entweder 'filepath' oder beide Parameter 'type' und 'id' angeben.")
	}

	metaPath, hasMeta := ctx.Arg("meta")
	if !hasMeta || strings.TrimSpace(metaPath) == "" {
		if strings.EqualFold(mediaType, "movie") {
			metaPath = defaultMovieMetaPath
		} else {
			return "", fmt.Errorf("Unbekannter Medientyp '%s' ohne 'meta'-Pfad.", mediaType)
		}
	}

	if !isRegularFile(metaPath) {
		return "", fmt.Errorf("Metadaten-Datei nicht gefunden: %s", metaPath)
	}

	rawBytes, err := os.ReadFile(metaPath)
	if err != nil {
		return "", fmt.Errorf("Fehler beim Lesen von '%s': %w", metaPath, err)
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal(rawBytes, &root); err != nil || root == nil {
		return "", fmt.Errorf("Ungültiges JSON-Format in '%s' (erwartet Objekt).", metaPath)
	}

	entryRaw, exists := root[mediaID]
	if !exists {
		return "", fmt.Errorf("Media-ID '%s' nicht in '%s' gefunden.", mediaID, metaPath)
	}

	var entryMap map[string]any
	if err := json.Unmarshal(entryRaw, &entryMap); err != nil || entryMap == nil {
		return "", fmt.Errorf("Eintrag '%s' in '%s' enthält kein gültiges 'file'-Feld.", mediaID, metaPath)
	}

	if fileVal, ok := entryMap["file"].(string); ok && strings.TrimSpace(fileVal) != "" {
		return fileVal, nil
	}

	return "", fmt.Errorf("Eintrag '%s' in '%s' enthält kein gültiges 'file'-Feld.", mediaID, metaPath)
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
