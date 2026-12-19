package handler

import "testing"

func TestItemIDFromStreamPath(t *testing.T) {
	cases := map[string]string{
		"/Audio/46176/stream":          "46176",
		"/emby/Audio/46176/stream":     "46176",
		"/Videos/5762/stream":          "5762",
		"/Audio/abc-123/original.flac": "abc-123",
		"/Items/46176/PlaybackInfo":    "",
		"/Audio/46176/stream/extra":    "",
	}
	for path, want := range cases {
		if got := itemIDFromStreamPath(path); got != want {
			t.Errorf("itemIDFromStreamPath(%q) = %q, want %q", path, got, want)
		}
	}
}
