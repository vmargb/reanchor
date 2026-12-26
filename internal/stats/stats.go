// Package stats totals focus time in local calendar periods. Weeks start Monday.
package stats

import "time"

type Entry struct {
	At       time.Time
	Seconds  float64
	Category string
}
type Bar struct {
	Label   string  `json:"label"`
	Seconds float64 `json:"seconds"`
}
type Totals struct {
	Name  string  `json:"name"`
	Today float64 `json:"today"`
	Week  float64 `json:"week"`
	Month float64 `json:"month"`
	All   float64 `json:"all"`
}
type Dashboard struct {
	Selected   Totals   `json:"selected"`
	Categories []Totals `json:"categories"`
	Days       []Bar    `json:"days"`
	Weeks      []Bar    `json:"weeks"`
	Months     []Bar    `json:"months"`
}

// Build totals every category; filter ("" for all) narrows the headline and bars.
func Build(entries []Entry, filter string, now time.Time) Dashboard {
	y, m, d := now.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	week := day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	month := time.Date(y, m, 1, 0, 0, 0, 0, now.Location())
	add := func(t *Totals, e Entry) {
		t.All += e.Seconds
		if !e.At.Before(day) {
			t.Today += e.Seconds
		}
		if !e.At.Before(week) {
			t.Week += e.Seconds
		}
		if !e.At.Before(month) {
			t.Month += e.Seconds
		}
	}
	out := Dashboard{Selected: Totals{Name: filter}, Categories: []Totals{}}
	index := map[string]int{}
	var chosen []Entry
	for _, e := range entries {
		i, ok := index[e.Category]
		if !ok {
			i = len(out.Categories)
			index[e.Category] = i
			out.Categories = append(out.Categories, Totals{Name: e.Category})
		}
		add(&out.Categories[i], e)
		if filter == "" || e.Category == filter {
			add(&out.Selected, e)
			chosen = append(chosen, e)
		}
	}
	bars := func(n int, latest time.Time, months, days int, format string) (b []Bar) {
		for i := n - 1; i >= 0; i-- {
			from := latest.AddDate(0, -i*months, -i*days)
			to := from.AddDate(0, months, days)
			bar := Bar{Label: from.Format(format)}
			for _, e := range chosen {
				if !e.At.Before(from) && e.At.Before(to) {
					bar.Seconds += e.Seconds
				}
			}
			b = append(b, bar)
		}
		return b
	}
	out.Days = bars(14, day, 0, 1, "Mon 2")
	out.Weeks = bars(12, week, 0, 7, "2 Jan")
	out.Months = bars(12, month, 1, 0, "Jan 06")
	return out
}
