package db

import (
	"testing"
	"time"
)

func TestParseSQLiteTime(t *testing.T) {
	want := time.Date(2026, 12, 21, 16, 53, 24, 0, time.UTC)
	for _, in := range []string{
		"2026-12-21 16:53:24",
		"2026-12-21T16:53:24Z",
		"2026-12-21 16:53:24+00:00",
		"2026-12-21 16:53:24 +0000 UTC",
	} {
		got, err := parseSQLiteTime(in)
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if !got.Equal(want) {
			t.Fatalf("%q: got %v, want %v", in, got, want)
		}
	}
	if _, err := parseSQLiteTime("yesterday"); err == nil {
		t.Fatal("expected an error for text that is not a time")
	}
}
