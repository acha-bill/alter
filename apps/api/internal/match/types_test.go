package match

import "testing"

func TestSlotLabelsAreBrief(t *testing.T) {
	for _, tt := range []struct {
		want  string
		slots []string
	}{
		{"", nil},
		{"Saturday mornings", []string{"sat_morning"}},
		{"weekend mornings", []string{"sun_morning", "sat_morning"}},
		{"weekends", []string{"sat_morning", "sat_afternoon", "sat_evening", "sun_morning", "sun_afternoon", "sun_evening"}},
		{"weekday evenings and Saturdays", []string{"weekday_evening", "sat_morning", "sat_afternoon", "sat_evening"}},
		{"Saturday mornings, Saturday afternoons and Sunday mornings", []string{"sat_morning", "sat_afternoon", "sun_morning"}},
		{"weekdays and weekends", slots},
	} {
		if got := SlotLabels(tt.slots); got != tt.want {
			t.Errorf("SlotLabels(%v) = %q, want %q", tt.slots, got, tt.want)
		}
	}
}
