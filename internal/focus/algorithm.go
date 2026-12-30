package focus

import "math"

// Experimental values; tune here.
type Config struct{ Start, Min, Max, Ease, MinEase, MaxEase, EaseUp, EaseDown, Shrink, Early float64 }

var Default = Config{60, 30, 300, 1.15, 1.05, 1.30, .03, .08, .80, .85}

type State struct{ Interval, Ease float64 }

type ReviewInput struct {
	Rating       string // focused, mixed, distracted, skipped
	Focus        int    // 1..5, 0 if unset
	Cadence      string // too_frequent, about_right, too_infrequent, ""
	Accomplished string // nothing, little, half, most, everything, ""
}

func (c Config) clamp(v float64) float64 { return math.Max(c.Min, math.Min(c.Max, math.Round(v))) }

func (c Config) Apply(s State, event string, elapsed float64) State {
	switch event {
	case "focused":
		s.Ease = math.Min(c.MaxEase, s.Ease+c.EaseUp)
		s.Interval = c.clamp(s.Interval * s.Ease)
	case "distracted":
		s.Ease = math.Max(c.MinEase, s.Ease-c.EaseDown)
		s.Interval = c.clamp(s.Interval * c.Shrink)
	case "caught": // the bell did its job, so shorten gently
		s.Interval = c.clamp(s.Interval * 0.85)
	case "early": // ease unchanged, as specified
		s.Interval = c.clamp(math.Min(elapsed*c.Early, s.Interval*c.Shrink))
	}
	return s
}

func (c Config) ApplyReview(s State, r ReviewInput) State {
	rating := r.Rating
	if rating == "" && r.Focus > 0 {
		switch {
		case r.Focus >= 4:
			rating = "focused"
		case r.Focus == 3:
			rating = "mixed"
		default:
			rating = "distracted"
		}
	}
	if rating == "focused" || rating == "distracted" {
		s = c.Apply(s, rating, 0)
	}
	switch r.Cadence {
	case "too_frequent":
		s.Interval = c.clamp(s.Interval * 1.15)
	case "too_infrequent":
		s.Interval = c.clamp(s.Interval * 0.85)
	}
	return s
}
