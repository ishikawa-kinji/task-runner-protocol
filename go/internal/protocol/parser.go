// Package protocol parst und validiert trp://-URLs inklusive Normalisierung und Path-Traversal-Schutz.
package protocol

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// DefaultProtocol ist das Standard-URL-Schema.
const DefaultProtocol = "trp"

var validTaskNameRe = regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)*$`)

// TrpUrl repräsentiert eine geparste und validierte trp://-URL.
type TrpUrl struct {
	Protocol    string
	RawTaskPath string
	TaskName    string
	Arguments   map[string]string
	RawURL      string
}

// IsValidTaskName prüft, ob ein normalisierter Task-Name gültig ist.
func IsValidTaskName(taskName string) bool {
	return taskName != "" && validTaskNameRe.MatchString(taskName)
}

// NormalizeTaskName wandelt den Task-Pfad aus der URL um ('/' -> '.', '-' -> '_') und blockiert Path Traversal.
func NormalizeTaskName(rawTaskPath string) (string, error) {
	if strings.TrimSpace(rawTaskPath) == "" {
		return "", errors.New("Kein Task-Name in der URL angegeben.")
	}

	if strings.Contains(rawTaskPath, `\`) || strings.Contains(rawTaskPath, "..") {
		return "", fmt.Errorf("Ungültiger Task-Pfad '%s': Path Traversal ist nicht erlaubt.", rawTaskPath)
	}

	trimmed := strings.TrimRight(rawTaskPath, "/")
	if trimmed == "" {
		return "", errors.New("Kein Task-Name in der URL angegeben.")
	}

	normalized := strings.ReplaceAll(strings.ReplaceAll(trimmed, "/", "."), "-", "_")
	if !IsValidTaskName(normalized) {
		return "", fmt.Errorf(
			"Ungültiger Task-Name '%s' (normalisiert: '%s'). Erlaubt sind Buchstaben, Ziffern, '_', '-' und '/'.",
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
				return "", fmt.Errorf("Ungültige Escape-Sequenz an Position %d.", i)
			}
			hi, ok1 := unhex(encoded[i+1])
			lo, ok2 := unhex(encoded[i+2])
			if !ok1 || !ok2 {
				return "", fmt.Errorf("Ungültige Escape-Sequenz an Position %d.", i)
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
		return "", errors.New("Ungültige UTF-8-Bytefolge nach URL-Dekodierung.")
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

// Parse parst eine trp://-URL mit dem Standard-Schema "trp".
func Parse(rawURL string) (TrpUrl, error) {
	return ParseWithProtocol(rawURL, DefaultProtocol)
}

// ParseWithProtocol parst eine URL und prüft sie gegen das erwartete Protokoll.
func ParseWithProtocol(rawURL, expectedProtocol string) (TrpUrl, error) {
	if strings.TrimSpace(rawURL) == "" {
		return TrpUrl{}, errors.New("Keine URL angegeben.")
	}

	colonIndex := strings.IndexByte(rawURL, ':')
	if colonIndex <= 0 {
		return TrpUrl{}, fmt.Errorf("Ungültige URL '%s': Protokoll-Trennzeichen ':' fehlt.", rawURL)
	}

	scheme := rawURL[:colonIndex]
	if !strings.EqualFold(scheme, expectedProtocol) {
		return TrpUrl{}, fmt.Errorf("Nicht unterstütztes Protokoll '%s' (erwartet: '%s').", scheme, expectedProtocol)
	}

	remainder := rawURL[colonIndex+1:]
	remainder = strings.TrimPrefix(remainder, "//")

	rawTaskPath := remainder
	rawQuery := ""
	if queryIndex := strings.IndexByte(remainder, '?'); queryIndex >= 0 {
		rawTaskPath = remainder[:queryIndex]
		rawQuery = remainder[queryIndex+1:]
	}

	taskName, err := NormalizeTaskName(rawTaskPath)
	if err != nil {
		return TrpUrl{}, err
	}

	args, err := parseArguments(rawQuery)
	if err != nil {
		return TrpUrl{}, err
	}

	return TrpUrl{
		Protocol:    strings.ToLower(scheme),
		RawTaskPath: rawTaskPath,
		TaskName:    taskName,
		Arguments:   args,
		RawURL:      rawURL,
	}, nil
}

func parseArguments(rawQuery string) (map[string]string, error) {
	arguments := make(map[string]string)
	if rawQuery == "" {
		return arguments, nil
	}

	canonicalKeys := make(map[string]string)
	for _, pair := range strings.Split(rawQuery, "&") {
		if pair == "" {
			continue
		}

		rawKey := pair
		rawValue := ""
		if eqIndex := strings.IndexByte(pair, '='); eqIndex >= 0 {
			rawKey = pair[:eqIndex]
			rawValue = pair[eqIndex+1:]
		}

		key, err := DecodeStrict(rawKey)
		if err != nil {
			return nil, fmt.Errorf("Ungültige URL-Kodierung im Parameterschlüssel '%s': %w", rawKey, err)
		}
		if key == "" {
			continue
		}

		value, err := DecodeStrict(rawValue)
		if err != nil {
			return nil, fmt.Errorf("Ungültige URL-Kodierung im Parameter '%s': %w", key, err)
		}

		lowerKey := strings.ToLower(key)
		storedKey, exists := canonicalKeys[lowerKey]
		if !exists {
			canonicalKeys[lowerKey] = key
			storedKey = key
		}
		arguments[storedKey] = value
	}

	return arguments, nil
}
