// Package trp bündelt den Host-Kern der idiomatischen Go-Variante (URL-Parsing, Runner, Registry, Presenter und CLI).
package trp

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"trp-idiomatic/pkg/trpsdk"
)

// DefaultProtocol ist das Standard-URL-Schema.
const DefaultProtocol = "trp"

// ErrInvalidURL markiert fehlerhafte oder unsichere trp://-URLs für errors.Is.
var ErrInvalidURL = errors.New("ungültige URL")

var validTaskNameRe = regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)*$`)

// IsValidTaskName prüft, ob ein normalisierter Task-Name gültig ist.
func IsValidTaskName(taskName string) bool {
	return taskName != "" && validTaskNameRe.MatchString(taskName)
}

// NormalizeTaskName normalisiert '/' -> '.' sowie '-' -> '_' und blockiert Path Traversal.
func NormalizeTaskName(rawTaskPath string) (string, error) {
	if strings.TrimSpace(rawTaskPath) == "" {
		return "", fmt.Errorf("%w: kein Task-Name in der URL angegeben", ErrInvalidURL)
	}

	if strings.Contains(rawTaskPath, `\`) || strings.Contains(rawTaskPath, "..") {
		return "", fmt.Errorf("%w: ungültiger Task-Pfad '%s' (Path Traversal ist nicht erlaubt)", ErrInvalidURL, rawTaskPath)
	}

	trimmed := strings.TrimRight(rawTaskPath, "/")
	if trimmed == "" {
		return "", fmt.Errorf("%w: kein Task-Name in der URL angegeben", ErrInvalidURL)
	}

	normalized := strings.ReplaceAll(strings.ReplaceAll(trimmed, "/", "."), "-", "_")
	if !IsValidTaskName(normalized) {
		return "", fmt.Errorf(
			"%w: ungültiger Task-Name '%s' (normalisiert: '%s'); erlaubt sind Buchstaben, Ziffern, '_', '-' und '/'",
			ErrInvalidURL,
			rawTaskPath,
			normalized,
		)
	}

	return normalized, nil
}

// DecodeStrict dekodiert '+' als Leerzeichen sowie '%XX'-Sequenzen als striktes UTF-8.
func DecodeStrict(encoded string) (string, error) {
	buf := make([]byte, 0, len(encoded))
	for i := 0; i < len(encoded); i++ {
		ch := encoded[i]
		switch ch {
		case '%':
			if i+2 >= len(encoded) {
				return "", fmt.Errorf("%w: ungültige Escape-Sequenz an Position %d", ErrInvalidURL, i)
			}
			hi, ok1 := unhex(encoded[i+1])
			lo, ok2 := unhex(encoded[i+2])
			if !ok1 || !ok2 {
				return "", fmt.Errorf("%w: ungültige Escape-Sequenz an Position %d", ErrInvalidURL, i)
			}
			buf = append(buf, (hi<<4)|lo)
			i += 2
		case '+':
			buf = append(buf, ' ')
		default:
			buf = append(buf, ch)
		}
	}

	if !utf8.Valid(buf) {
		return "", fmt.Errorf("%w: ungültige UTF-8-Bytefolge nach Dekodierung", ErrInvalidURL)
	}

	return string(buf), nil
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

// ParseURL parst eine trp://-URL direkt in ein trpsdk.Request ohne doppeltes Zwischen-DTO.
func ParseURL(rawURL, hostDir string) (trpsdk.Request, error) {
	return ParseURLWithProtocol(rawURL, DefaultProtocol, hostDir)
}

// ParseURLWithProtocol parst eine URL gegen das angegebene Protokollschema.
func ParseURLWithProtocol(rawURL, expectedProtocol, hostDir string) (trpsdk.Request, error) {
	if strings.TrimSpace(rawURL) == "" {
		return trpsdk.Request{}, fmt.Errorf("%w: keine URL angegeben", ErrInvalidURL)
	}

	colonIndex := strings.IndexByte(rawURL, ':')
	if colonIndex <= 0 {
		return trpsdk.Request{}, fmt.Errorf("%w: Protokoll-Trennzeichen ':' fehlt in '%s'", ErrInvalidURL, rawURL)
	}

	scheme := rawURL[:colonIndex]
	if !strings.EqualFold(scheme, expectedProtocol) {
		return trpsdk.Request{}, fmt.Errorf("%w: nicht unterstütztes Protokoll '%s' (erwartet: '%s')", ErrInvalidURL, scheme, expectedProtocol)
	}

	remainder := strings.TrimPrefix(rawURL[colonIndex+1:], "//")
	rawTaskPath := remainder
	rawQuery := ""
	if queryIndex := strings.IndexByte(remainder, '?'); queryIndex >= 0 {
		rawTaskPath = remainder[:queryIndex]
		rawQuery = remainder[queryIndex+1:]
	}

	taskName, err := NormalizeTaskName(rawTaskPath)
	if err != nil {
		return trpsdk.Request{}, err
	}

	values, err := parseQueryValues(rawQuery)
	if err != nil {
		return trpsdk.Request{}, err
	}

	return trpsdk.Request{
		Protocol:      strings.ToLower(scheme),
		TaskName:      taskName,
		RawTaskPath:   rawTaskPath,
		RawURL:        rawURL,
		HostDirectory: hostDir,
		Values:        values,
	}, nil
}

func parseQueryValues(rawQuery string) (map[string][]string, error) {
	values := make(map[string][]string)
	if rawQuery == "" {
		return values, nil
	}

	for _, pair := range strings.Split(rawQuery, "&") {
		if pair == "" {
			continue
		}

		rawKey := pair
		rawVal := ""
		if eqIndex := strings.IndexByte(pair, '='); eqIndex >= 0 {
			rawKey = pair[:eqIndex]
			rawVal = pair[eqIndex+1:]
		}

		key, err := DecodeStrict(rawKey)
		if err != nil {
			return nil, fmt.Errorf("Parameterschlüssel '%s': %w", rawKey, err)
		}
		if key == "" {
			continue
		}

		val, err := DecodeStrict(rawVal)
		if err != nil {
			return nil, fmt.Errorf("Parameter '%s': %w", key, err)
		}

		normKey := strings.ToLower(key)
		values[normKey] = append(values[normKey], val)
	}

	return values, nil
}
