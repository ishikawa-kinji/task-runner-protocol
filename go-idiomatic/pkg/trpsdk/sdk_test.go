package trpsdk

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestRequestLookupsAndMultiValues(t *testing.T) {
	req := Request{
		Protocol:      "trp",
		TaskName:      "example",
		RawTaskPath:   "example",
		RawURL:        "trp://example?name=Steve&tag=go&tag=idiomatic&flag&one=1&no=false",
		HostDirectory: `C:\Tools`,
		Values: map[string][]string{
			"name": {"Steve"},
			"tag":  {"go", "idiomatic"},
			"flag": {""},
			"one":  {"1"},
			"no":   {"false"},
		},
	}

	if got, ok := req.Arg("NAME"); !ok || got != "Steve" {
		t.Fatalf("Arg('NAME') = (%q, %v)", got, ok)
	}
	if got, ok := req.Arg("tag"); !ok || got != "idiomatic" {
		t.Fatalf("Arg('tag') = (%q, %v), want last value 'idiomatic'", got, ok)
	}
	if got := req.Args("TAG"); !reflect.DeepEqual(got, []string{"go", "idiomatic"}) {
		t.Fatalf("Args('TAG') = %v", got)
	}
	if got := req.ArgOr("missing", "Welt"); got != "Welt" {
		t.Fatalf("ArgOr('missing') = %q", got)
	}
	if !req.BoolArg("flag") || !req.BoolArg("one") || req.BoolArg("no") || req.BoolArg("missing") {
		t.Fatal("unexpected BoolArg result")
	}
}

func TestExitErrorAndJSONRoundtrip(t *testing.T) {
	err := Exit(0, "abgebrochen")
	var exitErr *ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 1 || exitErr.Error() != "abgebrochen" {
		t.Fatalf("unexpected ExitError: %v", err)
	}

	req := Request{
		Protocol: "trp",
		TaskName: "demo",
		Values:   map[string][]string{"k": {"v1", "v2"}},
	}
	raw, marshalErr := json.Marshal(req)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	var decoded Request
	if unmarshalErr := json.Unmarshal(raw, &decoded); unmarshalErr != nil {
		t.Fatal(unmarshalErr)
	}
	if !reflect.DeepEqual(decoded.Args("k"), []string{"v1", "v2"}) {
		t.Fatalf("roundtrip mismatch: %+v", decoded)
	}
}
