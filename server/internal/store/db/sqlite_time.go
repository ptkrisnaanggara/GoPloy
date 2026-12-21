package db

import (
	"fmt"
	"time"
)

// sqliteTimeLayouts are the text forms SQLite and the driver use for DATETIME values.
var sqliteTimeLayouts = []string{
	"2006-01-02 15:04:05",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04:05Z07:00",
	"2006-01-02T15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999-07:00",
	"2006-01-02 15:04:05.999999999 -0700 MST",
}

// parseSQLiteTime parses a DATETIME that came back as text, which happens for
// aggregate expressions such as MIN(recorded_at). Values without a zone are UTC.
func parseSQLiteTime(s string) (time.Time, error) {
	for _, layout := range sqliteTimeLayouts {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("parse sqlite time %q", s)
}
