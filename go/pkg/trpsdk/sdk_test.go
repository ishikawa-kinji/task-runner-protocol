package trpsdk

import (
	"encoding/json"
	"testing"
)

func TestContextArgsAndBools(t *testing.T) {
	ctx := Context{
		Protocol:      "trp",
		TaskName:      "demo",
		RawTaskPath:   "demo",
		RawURL:        "trp://demo?Name=Steve&Flag&One=1&TrueVal=True&YesVal=yes&FalseVal=false&EmptyVal=",
		HostDirectory: `C:\Tools`,
		Arguments: map[string]string{
			"Name":     "Steve",
			"Flag":     "",
			"One":      "1",
			"TrueVal":  "True",
			"YesVal":   "yes",
			"FalseVal": "false",
		},
	}

	if val, ok := ctx.Arg("name"); !ok || val != "Steve" {
		t.Fatalf("Arg('name') = (%q, %v), want ('Steve', true)", val, ok)
	}
	if _, ok := ctx.Arg("   "); ok {
		t.Fatal("expected blank key lookup to return false")
	}
	if got := ctx.ArgOr("missing", "Welt"); got != "Welt" {
		t.Fatalf("ArgOr('missing') = %q, want 'Welt'", got)
	}
	if got := ctx.ArgOr("Flag", "Fallback"); got != "Fallback" {
		t.Fatalf("ArgOr('Flag') = %q, want 'Fallback'", got)
	}

	for _, key := range []string{"flag", "ONE", "trueval", "yesval"} {
		if !ctx.BoolArg(key) {
			t.Errorf("BoolArg(%q) = false, want true", key)
		}
	}
	for _, key := range []string{"falseval", "missing"} {
		if ctx.BoolArg(key) {
			t.Errorf("BoolArg(%q) = true, want false", key)
		}
	}
}

func TestResultFactoriesAndJSONRoundtrip(t *testing.T) {
	okRes := Ok("Hallo, Welt!")
	if okRes.Status != 0 || okRes.Message != "Hallo, Welt!" {
		t.Fatalf("unexpected Ok result: %+v", okRes)
	}

	failZero := Fail(0, "Fehler")
	if failZero.Status != 1 || failZero.Message != "Fehler" {
		t.Fatalf("unexpected Fail(0) result: %+v", failZero)
	}

	ctx := Context{
		Protocol:      "trp",
		TaskName:      "example",
		RawTaskPath:   "example",
		RawURL:        "trp://example?name=Steve",
		Arguments:     map[string]string{"name": "Steve"},
		HostDirectory: `D:\TRP`,
	}

	raw, err := json.Marshal(ctx)
	if err != nil {
		t.Fatalf("Marshal Context failed: %v", err)
	}

	var decoded Context
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("Unmarshal Context failed: %v", err)
	}
	if decoded.ArgOr("name", "") != "Steve" || decoded.HostDirectory != `D:\TRP` {
		t.Fatalf("roundtrip mismatch: %+v", decoded)
	}

	desc := DescribeResponse{Name: "example", Description: "Demo"}
	rawDesc, err := json.Marshal(desc)
	if err != nil {
		t.Fatalf("Marshal DescribeResponse failed: %v", err)
	}
	var decodedDesc DescribeResponse
	if err := json.Unmarshal(rawDesc, &decodedDesc); err != nil {
		t.Fatalf("Unmarshal DescribeResponse failed: %v", err)
	}
	if decodedDesc != desc {
		t.Fatalf("DescribeResponse mismatch: %+v != %+v", decodedDesc, desc)
	}
}
