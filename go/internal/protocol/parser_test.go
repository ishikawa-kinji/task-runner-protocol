package protocol

import "testing"

func TestParseValidURLs(t *testing.T) {
	u, err := Parse(`TRP://play-video/?filepath=D%3A%5CVideos%5CMein+Film.mp4&fullscreen&Verbose=TRUE`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if u.Protocol != "trp" {
		t.Fatalf("Protocol = %q, want 'trp'", u.Protocol)
	}
	if u.TaskName != "play_video" {
		t.Fatalf("TaskName = %q, want 'play_video'", u.TaskName)
	}
	if got := u.Arguments["filepath"]; got != `D:\Videos\Mein Film.mp4` {
		t.Fatalf("filepath = %q", got)
	}
	if got, ok := u.Arguments["fullscreen"]; !ok || got != "" {
		t.Fatalf("fullscreen = (%q, %v), want ('', true)", got, ok)
	}
	if got := u.Arguments["Verbose"]; got != "TRUE" {
		t.Fatalf("Verbose = %q, want 'TRUE'", got)
	}

	u2, err := Parse("trp:media/play-video?id=42&&name=B%C3%BCcher")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if u2.TaskName != "media.play_video" {
		t.Fatalf("TaskName = %q, want 'media.play_video'", u2.TaskName)
	}
	if u2.Arguments["name"] != "Bücher" {
		t.Fatalf("name = %q, want 'Bücher'", u2.Arguments["name"])
	}
}

func TestParseDuplicateCaseInsensitiveKey(t *testing.T) {
	u, err := Parse("trp://example?Name=Erste&name=Zweite")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(u.Arguments) != 1 {
		t.Fatalf("len(Arguments) = %d, want 1", len(u.Arguments))
	}
	if u.Arguments["Name"] != "Zweite" {
		t.Fatalf("Arguments['Name'] = %q, want 'Zweite'", u.Arguments["Name"])
	}
}

func TestParseRejectsInvalidAndTraversalURLs(t *testing.T) {
	invalid := []string{
		"",
		"   ",
		"nur_text",
		"http://example",
		"trp://",
		"trp:///",
		"trp://../evil",
		`trp://foo\bar`,
		"trp://bad$name",
		"trp://example?a=%2",
		"trp://example?a=%ZZ",
		"trp://example?a=%FF%FE",
	}

	for _, raw := range invalid {
		if _, err := Parse(raw); err == nil {
			t.Errorf("Parse(%q) succeeded, expected error", raw)
		}
	}
}
