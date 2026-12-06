package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"trp-idiomatic/pkg/trpsdk"
)

func TestResolveMediaPathAndBuildArgs(t *testing.T) {
	tmpDir := t.TempDir()
	metaPath := filepath.Join(tmpDir, "meta.json")
	if err := os.WriteFile(metaPath, []byte(`{"42":{"file":"E:\\Videos\\Filme\\Demo.mkv"},"bad":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	directReq := trpsdk.Request{Values: map[string][]string{"filepath": {`C:\Media\Direct.mp4`}}}
	gotDirect, err := resolveMediaPath(directReq)
	if err != nil || gotDirect != `C:\Media\Direct.mp4` {
		t.Fatalf("direct filepath = (%q, %v)", gotDirect, err)
	}

	metaReq := trpsdk.Request{Values: map[string][]string{"type": {"movie"}, "id": {"42"}, "meta": {metaPath}}}
	gotMeta, err := resolveMediaPath(metaReq)
	if err != nil || gotMeta != `E:\Videos\Filme\Demo.mkv` {
		t.Fatalf("meta filepath = (%q, %v)", gotMeta, err)
	}

	missingIDReq := trpsdk.Request{Values: map[string][]string{"type": {"movie"}, "id": {"99"}, "meta": {metaPath}}}
	if _, err := resolveMediaPath(missingIDReq); err == nil || !strings.Contains(err.Error(), "99") {
		t.Fatalf("expected missing ID error, got %v", err)
	}

	badEntryReq := trpsdk.Request{Values: map[string][]string{"type": {"movie"}, "id": {"bad"}, "meta": {metaPath}}}
	if _, err := resolveMediaPath(badEntryReq); err == nil || !strings.Contains(err.Error(), "file") {
		t.Fatalf("expected missing file field error, got %v", err)
	}

	if got := buildVlcArgs(`C:\Video.mkv`, false); !reflect.DeepEqual(got, []string{`C:\Video.mkv`}) {
		t.Fatalf("buildVlcArgs(false) = %v", got)
	}
	if got := buildVlcArgs(`C:\Video.mkv`, true); !reflect.DeepEqual(got, []string{`C:\Video.mkv`, "--fullscreen"}) {
		t.Fatalf("buildVlcArgs(true) = %v", got)
	}
}
