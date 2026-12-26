package stats

import (
	"testing"
	"time"
)

func TestBuild(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC) // a Friday
	d := Build([]Entry{
		{now, 60, "maths"},
		{now.AddDate(0, 0, -4), 120, "maths"}, // Monday, last month
		{now.AddDate(0, 0, -5), 300, "video"}, // last week
	}, "maths", now)
	s := d.Selected
	if s.Today != 60 || s.Week != 180 || s.Month != 60 || s.All != 180 || len(d.Categories) != 2 {
		t.Fatal(s)
	}
	if d.Days[13].Seconds != 60 || d.Weeks[11].Seconds != 180 || d.Months[10].Seconds != 120 {
		t.Fatal(d)
	}
}
