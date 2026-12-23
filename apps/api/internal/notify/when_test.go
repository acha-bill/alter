package notify

import (
	"testing"
	"time"
)

func TestQuietHoursAcrossClockChanges(t *testing.T) {
	t.Parallel()
	hours := func(a, b string) Preferences { return Preferences{QuietStart: &a, QuietEnd: &b} }
	for name, tc := range map[string]struct {
		zone       string
		p          Preferences
		now, until string
	}{
		"day":                          {"America/Toronto", hours("22:00", "07:30"), "2026-06-10T18:00:00Z", "2026-06-10T18:00:00Z"},
		"before midnight":              {"America/Toronto", hours("22:00", "07:30"), "2026-06-11T03:00:00Z", "2026-06-11T11:30:00Z"},
		"after midnight":               {"America/Toronto", hours("22:00", "07:30"), "2026-06-11T06:00:00Z", "2026-06-11T11:30:00Z"},
		"exactly at the end":           {"America/Toronto", hours("22:00", "07:30"), "2026-06-11T11:30:00Z", "2026-06-11T11:30:00Z"},
		"same day":                     {"UTC", hours("09:00", "17:00"), "2026-06-11T10:00:00Z", "2026-06-11T17:00:00Z"},
		"other side of the world":      {"Asia/Tokyo", hours("22:00", "07:00"), "2026-06-11T14:00:00Z", "2026-06-11T22:00:00Z"},
		"half-hour zone":               {"Asia/Kolkata", hours("22:00", "07:00"), "2026-06-11T17:00:00Z", "2026-06-12T01:30:00Z"},
		"night the clocks go forward":  {"America/Toronto", hours("22:00", "07:00"), "2026-03-08T04:00:00Z", "2026-03-08T11:00:00Z"},
		"night the clocks go back":     {"America/Toronto", hours("22:00", "07:00"), "2026-11-01T03:00:00Z", "2026-11-01T12:00:00Z"},
		"the end does not exist":       {"America/Toronto", hours("22:00", "02:30"), "2026-03-08T04:00:00Z", "2026-03-08T07:00:00Z"},
		"the end comes twice":          {"America/Toronto", hours("22:00", "01:30"), "2026-11-01T03:00:00Z", "2026-11-01T05:30:00Z"},
		"last day of the year":         {"UTC", hours("22:00", "07:00"), "2026-12-31T23:00:00Z", "2027-01-01T07:00:00Z"},
		"unknown zone counts as UTC":   {"Mars/Base", hours("22:00", "07:00"), "2026-06-11T23:00:00Z", "2026-06-12T07:00:00Z"},
		"no quiet hours":               {"UTC", Preferences{}, "2026-06-11T23:00:00Z", "2026-06-11T23:00:00Z"},
		"second pass of the same hour": {"America/Toronto", hours("01:00", "01:45"), "2026-11-01T06:30:00Z", "2026-11-01T06:45:00Z"},
	} {
		now, _ := time.Parse(time.RFC3339, tc.now)
		if got := tc.p.afterQuiet(now, zone(tc.zone)).UTC().Format(time.RFC3339); got != tc.until {
			t.Errorf("%s: %s, want %s", name, got, tc.until)
		}
	}
}

func TestDigestStaysAtSixLocalTime(t *testing.T) {
	t.Parallel()
	for _, tc := range [][2]string{
		{"2026-03-07T20:00:00Z", "2026-03-07T23:00:00Z"}, // winter time
		{"2026-03-07T23:00:00Z", "2026-03-08T22:00:00Z"}, // strictly after, and now summer time
		{"2026-11-01T01:00:00Z", "2026-11-01T23:00:00Z"},
	} {
		now, _ := time.Parse(time.RFC3339, tc[0])
		if got := (Preferences{}).nextDigest(now, zone("America/Toronto")).Format(time.RFC3339); got != tc[1] {
			t.Errorf("after %s: %s, want %s", tc[0], got, tc[1])
		}
	}
	start, end := "17:00", "20:00"
	now, _ := time.Parse(time.RFC3339, "2026-06-11T10:00:00Z")
	if got := (Preferences{QuietStart: &start, QuietEnd: &end}).nextDigest(now, time.UTC); got.Hour() != 20 {
		t.Errorf("a summary inside quiet hours goes out at %v", got)
	}
}
