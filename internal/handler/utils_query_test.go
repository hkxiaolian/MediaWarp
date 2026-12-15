package handler

import (
	"net/url"
	"testing"
)

func TestGetQueryValueCaseInsensitive(t *testing.T) {
	cases := map[string]string{
		"mediasourceid=31": "31",
		"MediaSourceId=32": "32",
		"mediaSourceId=33": "33",
		"MEDIASOURCEID=34": "34",
		"static=true":      "",
		"MediaSourceId=":   "",
	}
	for raw, want := range cases {
		values, err := url.ParseQuery(raw)
		if err != nil {
			t.Fatalf("ParseQuery(%q): %v", raw, err)
		}
		if got := getQueryValueCaseInsensitive(values, "mediasourceid"); got != want {
			t.Errorf("getQueryValueCaseInsensitive(%q) = %q, want %q", raw, got, want)
		}
	}
}
