package notify

import "time"

const digestHour = 18 // local time of the daily summary

// minutes reads "HH:MM" as minutes since midnight.
func minutes(s string) (int, bool) {
	t, err := time.Parse("15:04", s)
	return t.Hour()*60 + t.Minute(), err == nil && len(s) == 5
}

func zone(name string) *time.Location {
	if loc, err := time.LoadLocation(name); err == nil {
		return loc
	}
	return time.UTC
}

// afterQuiet returns t, or the end of the quiet hours t falls in. Quiet hours are
// wall-clock times in the member's zone, so they hold across clock changes.
func (p Preferences) afterQuiet(t time.Time, loc *time.Location) time.Time {
	if p.QuietStart == nil || p.QuietEnd == nil {
		return t
	}
	start, ok1 := minutes(*p.QuietStart)
	end, ok2 := minutes(*p.QuietEnd)
	quiet := func(t time.Time) bool {
		m := t.In(loc).Hour()*60 + t.In(loc).Minute()
		if start < end {
			return m >= start && m < end
		}
		return m >= start || m < end
	}
	if !ok1 || !ok2 || start == end || !quiet(t) {
		return t
	}
	local := t.In(loc)
	day := local.Day()
	if start > end && local.Hour()*60+local.Minute() >= start {
		day++ // the end is tomorrow
	}
	out := time.Date(local.Year(), local.Month(), day, end/60, end%60, 0, 0, loc)
	// When clocks go forward the end may not exist, and when they go back it may
	// come twice. Either way, move on until quiet is really over.
	for !out.After(t) || quiet(out) {
		out = out.Add(15 * time.Minute)
	}
	return out.UTC()
}

// nextDigest is the next daily summary strictly after t.
func (p Preferences) nextDigest(t time.Time, loc *time.Location) time.Time {
	local := t.In(loc)
	for day := local.Day(); ; day++ {
		at := time.Date(local.Year(), local.Month(), day, digestHour, 0, 0, 0, loc)
		if at = p.afterQuiet(at, loc); at.After(t) {
			return at.UTC()
		}
	}
}
