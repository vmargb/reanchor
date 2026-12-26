package focus

import (
	"context"
	"sync"
	"time"
)

type Snapshot struct {
	Status    string  `json:"status"` // idle, running, paused, review
	Task      string  `json:"task"`
	Interval  float64 `json:"interval"`
	Remaining float64 `json:"remaining"` // whole session
	Bells     int     `json:"bells"`
	Drifts    int     `json:"drifts"`
}

type Session struct {
	Task, Rating           string
	Started, Ended         time.Time
	Active, Initial, Final float64
	Bells, Drifts          int
}

// Engine owns all timing.
type Engine struct {
	mu                        sync.Mutex
	cfg                       Config
	s                         State
	snap                      Snapshot
	ses                       Session
	target, active, sinceBell time.Duration
	last                      time.Time
	Now                       func() time.Time
	OnDone                    func(Session)
}

func New(c Config) *Engine {
	return &Engine{cfg: c, s: State{c.Start, c.Ease}, snap: Snapshot{Status: "idle"},
		// Round(0) drops the monotonic clock so time asleep counts.
		Now: func() time.Time { return time.Now().Round(0) }, OnDone: func(Session) {}}
}

// Configure applies new limits. It is ignored during a session.
func (e *Engine) Configure(c Config) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.snap.Status == "idle" {
		e.cfg, e.s = c, State{c.Start, c.Ease}
	}
}

func (e *Engine) Start(task string, minutes int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.snap.Status != "idle" || minutes < 1 {
		return
	}
	e.s = State{e.cfg.Start, e.cfg.Ease}
	e.target, e.active, e.sinceBell, e.last = time.Duration(minutes)*time.Minute, 0, 0, e.Now()
	e.ses = Session{Task: task, Started: e.last, Initial: e.s.Interval}
	e.snap = Snapshot{Status: "running", Task: task}
}

// advance counts running time and reports whether a bell is due.
func (e *Engine) advance() (bell bool) {
	now := e.Now()
	if e.snap.Status == "running" {
		d := now.Sub(e.last)
		e.active, e.sinceBell = e.active+d, e.sinceBell+d
		if e.sinceBell.Seconds() >= e.s.Interval {
			e.sinceBell, bell = 0, true // at most one after sleep
			e.snap.Bells++
		}
		if e.active >= e.target {
			e.active, e.snap.Status, bell = e.target, "review", true
		}
	}
	e.last = now
	return bell
}

func (e *Engine) Tick() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.advance()
}

func (e *Engine) TogglePause() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.advance()
	switch e.snap.Status {
	case "running":
		e.snap.Status = "paused"
	case "paused":
		e.snap.Status = "running"
	}
}

// Drifted shortens the interval straight away.
func (e *Engine) Drifted() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.advance()
	if e.snap.Status != "running" || e.sinceBell < 2*time.Second {
		return
	}
	e.s = e.cfg.Apply(e.s, "early", e.sinceBell.Seconds())
	e.sinceBell = 0
	e.snap.Drifts++
}

// End stops early and asks for the review.
func (e *Engine) End() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.advance()
	if e.snap.Status != "idle" {
		e.snap.Status = "review"
	}
}

// Review rates the session once and sets the next starting interval.
// rating: focused, mixed, distracted or skipped.
func (e *Engine) Review(rating string) {
	e.mu.Lock()
	if e.snap.Status != "review" {
		e.mu.Unlock()
		return
	}
	e.s = e.cfg.Apply(e.s, rating, 0)
	e.cfg.Start = e.s.Interval
	s := e.ses
	s.Rating, s.Ended, s.Active, s.Final = rating, e.Now(), e.active.Seconds(), e.s.Interval
	s.Bells, s.Drifts = e.snap.Bells, e.snap.Drifts
	e.snap = Snapshot{Status: "idle"}
	e.mu.Unlock() // OnDone takes the app lock
	e.OnDone(s)
}

func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.snap
	s.Interval = e.s.Interval
	if s.Status != "idle" {
		s.Remaining = (e.target - e.active).Seconds()
	}
	return s
}

// Run is the single timer loop.
func (e *Engine) Run(ctx context.Context, update func(bell bool)) {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			update(e.Tick())
		}
	}
}
