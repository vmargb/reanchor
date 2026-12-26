package focus

import "math"

// Experimental values; tune here.
type Config struct{ Start, Min, Max, Ease, MinEase, MaxEase, EaseUp, EaseDown, Shrink, Early float64 }

var Default = Config{60, 30, 300, 1.15, 1.05, 1.30, .03, .08, .80, .85}

type State struct{ Interval, Ease float64 }

func (c Config) clamp(v float64) float64 { return math.Max(c.Min, math.Min(c.Max, math.Round(v))) }

func (c Config) Apply(s State, event string, elapsed float64) State {
	switch event {
	case "focused":
		s.Ease = math.Min(c.MaxEase, s.Ease+c.EaseUp)
		s.Interval = c.clamp(s.Interval * s.Ease)
	case "distracted":
		s.Ease = math.Max(c.MinEase, s.Ease-c.EaseDown)
		s.Interval = c.clamp(s.Interval * c.Shrink)
	case "early": // ease unchanged, as specified
		s.Interval = c.clamp(math.Min(elapsed*c.Early, s.Interval*c.Shrink))
	}
	return s
}
