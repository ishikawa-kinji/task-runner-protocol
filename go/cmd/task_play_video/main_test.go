package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"trp/pkg/trpsdk"
)

func TestResolveMediaPathAndBuildArgs(t *testing.T) {
	tmpDir := t.TempDir()
	metaPath := filepath.Join(tmpDir, "meta.json")
	if err := os.WriteFile(metaPath, []byte(`{"42":{"file":"E:\\Videos\\Filme\\Demo.mkv"},"bad":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	directCtx := trpsdk.Context{
		Arguments: map[string]string{"filepath": `C:\Media\Direct.mp4`},
	}
	gotDirect, err := resolveMediaPath(directCtx)
	if err != nil || gotDirect != `C:\Media\Direct.mp4` {
		t.Fatalf("direct filepath = (%q, %v)", gotDirect, err)
	}

	metaCtx := trpsdk.Context{
		Arguments: map[string]string{"type": "movie", "id": "42", "meta": metaPath},
	}
	gotMeta, err := resolveMediaPath(metaCtx)
	if err != nil || gotMeta != `E:\Videos\Filme\Demo.mkv` {
		t.Fatalf("meta filepath = (%q, %v)", gotMeta, err)
	}

	missingIDCtx := trpsdk.Context{
		Arguments: map[string]string{"type": "movie", "id": "99", "meta": metaPath},
	}
	if _, err := resolveMediaPath(missingIDCtx); err == nil || !strings.Contains(err.Error(), "99") {
		t.Fatalf("expected missing ID error, got %v", err)
	}

	badEntryCtx := trpsdk.Context{
		Arguments: map[string]string{"type": "movie", "id": "bad", "meta": metaPath},
	}
	if _, err := resolveMediaPath(badEntryCtx); err == nil || !strings.Contains(err.Error(), "file") {
		t.Fatalf("expected missing file field error, got %v", err)
	}

	unknownTypeCtx := trpsdk.Context{
		Arguments: map[string]string{"type": "series", "id": "1"},
	}
	if _, err := resolveMediaPath(unknownTypeCtx); err == nil || !strings.Contains(err.Error(), "series") {
		t.Fatalf("expected unknown type error, got %v", err)
	}

	invalidJSONPath := filepath.Join(tmpDir, "array.json")
	if err := os.WriteFile(invalidJSONPath, []byte(`[1,2,3]`), 0o644); err != nil {
		t.Fatal(err)
	}
	invalidJSONCtx := trpsdk.Context{
		Arguments: map[string]string{"type": "movie", "id": "1", "meta": invalidJSONPath},
	}
	if _, err := resolveMediaPath(invalidJSONCtx); err == nil {
		t.Fatal("expected invalid JSON object error")
	}

	if got := buildVlcArgs(`C:\Video.mkv`, false); !reflect.DeepEqual(got, []string{`C:\Video.mkv`}) {
		t.Fatalf("buildVlcArgs(false) = %v", got)
	}
	if got := buildVlcArgs(`C:\Video.mkv`, true); !reflect.DeepEqual(got, []string{`C:\Video.mkv`, "--fullscreen"}) {
		t.Fatalf("buildVlcArgs(true) = %v", got)
	}
}
