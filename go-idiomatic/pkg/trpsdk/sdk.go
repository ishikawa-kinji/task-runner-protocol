// Package trpsdk stellt das idiomatische Go-SDK für TRP-Subprocess-Plugins (task.<name>.exe) bereit.
package trpsdk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
)

// DescribeFlag signalisiert dem Plugin beim Discovery-Lauf (trp info),
// ausschließlich seine Metadaten als JSON auf stdout auszugeben.
const DescribeFlag = "--trp-describe"

// DescribeResponse beschreibt die Metadaten eines Plugins für `trp info`.
type DescribeResponse struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// Request enthält den geparsten Protokoll-Aufruf inklusive Mehrfach-Werten pro URL-Parameter.
type Request struct {
	Protocol      string              `json:"protocol"`
	TaskName      string              `json:"taskName"`
	RawTaskPath   string              `json:"rawTaskPath"`
	RawURL        string              `json:"rawUrl"`
	HostDirectory string              `json:"hostDirectory"`
	Values        map[string][]string `json:"values"`
}

// Arg liefert den letzten Wert eines URL-Parameters (case-insensitive) und ob er gesetzt ist.
func (r Request) Arg(key string) (string, bool) {
	vals := r.Args(key)
	if len(vals) == 0 {
		return "", false
	}
	return vals[len(vals)-1], true
}

// Args liefert alle Werte eines URL-Parameters (z. B. ?tag=a&tag=b).
func (r Request) Args(key string) []string {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" || len(r.Values) == 0 {
		return nil
	}

	lower := strings.ToLower(trimmed)
	if vals, ok := r.Values[lower]; ok {
		return append([]string(nil), vals...)
	}

	for existingKey, vals := range r.Values {
		if strings.EqualFold(existingKey, trimmed) {
			return append([]string(nil), vals...)
		}
	}

	return nil
}

// ArgOr liefert den Parameterwert oder `fallback`, falls er fehlt oder leer ist.
func (r Request) ArgOr(key, fallback string) string {
	val, ok := r.Arg(key)
	if !ok || val == "" {
		return fallback
	}
	return val
}

// BoolArg wertet Flags und boolesche Parameter aus ("", "1", "true", "yes").
func (r Request) BoolArg(key string) bool {
	val, ok := r.Arg(key)
	if !ok {
		return false
	}
	if val == "" {
		return true
	}
	return strings.EqualFold(val, "1") ||
		strings.EqualFold(val, "true") ||
		strings.EqualFold(val, "yes")
}

// Log schreibt eine Logzeile nach stderr (wird vom Host gestreamt).
func (r Request) Log(msg string) {
	_, _ = fmt.Fprintln(os.Stderr, msg)
}

// Logf schreibt eine formatierte Logzeile nach stderr.
func (r Request) Logf(format string, args ...any) {
	r.Log(fmt.Sprintf(format, args...))
}

// ExitError transportiert einen expliziten Plugin-Exit-Code über das Go-typische error-Interface.
type ExitError struct {
	Code    int
	Message string
}

func (e *ExitError) Error() string {
	return e.Message
}

// Exit erzeugt einen ExitError (Status 0 wird auf 1 normalisiert).
func Exit(code int, message string) error {
	if code == 0 {
		code = 1
	}
	return &ExitError{Code: code, Message: message}
}

// WireResult ist der JSON-Rückgabeumschlag zwischen Plugin und Host.
type WireResult struct {
	Status  int    `json:"status"`
	Message string `json:"message,omitempty"`
}

// Run bildet den standardisierten Einstiegspunkt für Subprocess-Task-Plugins.
func Run(name, description string, handler func(ctx context.Context, req Request) (string, error)) {
	if len(os.Args) > 1 && os.Args[1] == DescribeFlag {
		writeJSONAndExit(0, DescribeResponse{
			Name:        name,
			Description: description,
		})
	}

	var req Request
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		writeJSONAndExit(1, WireResult{
			Status:  1,
			Message: fmt.Sprintf("Ungültiger Request auf stdin: %v", err),
		})
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	msg, err := handler(ctx, req)
	stop()

	if err == nil {
		writeJSONAndExit(0, WireResult{Status: 0, Message: msg})
	}

	code := 1
	var exitErr *ExitError
	if errors.As(err, &exitErr) && exitErr.Code != 0 {
		code = exitErr.Code
	}
	writeJSONAndExit(code, WireResult{Status: code, Message: err.Error()})
}

func writeJSONAndExit(exitCode int, payload any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
	os.Exit(exitCode)
}
