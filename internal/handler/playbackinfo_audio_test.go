package handler

import "testing"

func TestStreamPathSegment(t *testing.T) {
	cases := map[string]string{
		"/Audio/88697/stream?MediaSourceId=31&Static=true":  "Audio",
		"/emby/audio/88697/stream?mediasourceid=31":         "Audio",
		"/Videos/88697/stream?MediaSourceId=31&Static=true": "Videos",
		"/emby/Videos/88697/stream.strm?mediasourceid=31":   "Videos",
		"": "Videos",
	}
	for input, want := range cases {
		if got := streamPathSegment(input); got != want {
			t.Errorf("streamPathSegment(%q) = %q, want %q", input, got, want)
		}
	}
}
