// Package trpsdk stellt das leichtgewichtige Go-SDK für TRP-Subprocess-Plugins (task.<name>.exe) bereit.
package trpsdk

import (
	"encoding/json"
	"fmt"
	"os"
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

// Context enthält den geparsten Protokoll-Aufruf, den der TRP-Host per JSON über stdin übergibt.
type Context struct {
	Protocol      string            `json:"protocol"`
	TaskName      string            `json:"taskName"`
	RawTaskPath   string            `json:"rawTaskPath"`
	RawURL        string            `json:"rawUrl"`
	Arguments     map[string]string `json:"arguments"`
	HostDirectory string            `json:"hostDirectory"`
}

// Arg liefert den Wert eines URL-Parameters (case-insensitive) und ob er gesetzt ist.
func (c Context) Arg(key string) (string, bool) {
	if strings.TrimSpace(key) == "" || len(c.Arguments) == 0 {
		return "", false
	}

	for existingKey, value := range c.Arguments {
		if strings.EqualFold(existingKey, key) {
			return value, true
		}
	}

	return "", false
}

// ArgOr liefert den Wert eines URL-Parameters oder `fallback`, falls er fehlt oder leer ist.
func (c Context) ArgOr(key, fallback string) string {
	value, ok := c.Arg(key)
	if !ok || value == "" {
		return fallback
	}
	return value
}

// BoolArg wertet Flags und boolesche Parameter aus ("", "1", "true", "yes").
func (c Context) BoolArg(key string) bool {
	value, ok := c.Arg(key)
	if !ok {
		return false
	}

	if value == "" {
		return true
	}

	return strings.EqualFold(value, "1") ||
		strings.EqualFold(value, "true") ||
		strings.EqualFold(value, "yes")
}

// Log schreibt eine Logzeile nach stderr, die vom TRP-Host live gestreamt wird.
func (c Context) Log(msg string) {
	_, _ = fmt.Fprintln(os.Stderr, msg)
}

// Logf schreibt eine formatierte Logzeile nach stderr.
func (c Context) Logf(format string, args ...any) {
	c.Log(fmt.Sprintf(format, args...))
}

// Result beschreibt das vom Plugin als JSON auf stdout gelieferte Ausführungsergebnis.
type Result struct {
	Status  int    `json:"status"`
	Message string `json:"message,omitempty"`
}

// Ok erzeugt ein erfolgreiches Ergebnis mit optionaler Abschlussmeldung.
func Ok(messages ...string) Result {
	var msg string
	if len(messages) > 0 {
		msg = strings.Join(messages, " ")
	}
	return Result{
		Status:  0,
		Message: msg,
	}
}

// Fail erzeugt ein Fehlerergebnis mit einem Exit-Code ungleich 0.
func Fail(status int, message string) Result {
	if status == 0 {
		status = 1
	}
	return Result{
		Status:  status,
		Message: message,
	}
}

// Run bildet den standardisierten Einstiegspunkt für Subprocess-Task-Plugins.
func Run(name, description string, handler func(ctx Context) Result) {
	if len(os.Args) > 1 && os.Args[1] == DescribeFlag {
		writeJSONAndExit(0, DescribeResponse{
			Name:        name,
			Description: description,
		})
	}

	var ctx Context
	decoder := json.NewDecoder(os.Stdin)
	if err := decoder.Decode(&ctx); err != nil {
		writeJSONAndExit(1, Fail(1, fmt.Sprintf("Ungültiger TaskContext auf stdin: %v", err)))
	}

	res := handler(ctx)
	writeJSONAndExit(res.Status, res)
}

func writeJSONAndExit(exitCode int, payload any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
	os.Exit(exitCode)
}
