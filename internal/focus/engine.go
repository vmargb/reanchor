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

// Event is one timeline entry. At is active seconds into the session, Since is
// seconds since the previous checkpoint, Interval is the one in force afterwards.
type Event struct {
	Kind     string  `json:"kind"`
	At       float64 `json:"at"`
	Since    float64 `json:"since"`
	Interval float64 `json:"interval"`
}

type Session struct {
	Events                 []Event
	Task, Rating           string
	Focus                  int
	Cadence, Accomplished  string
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
	e.record("start", 0)
}

func (e *Engine) record(kind string, since time.Duration) {
	e.ses.Events = append(e.ses.Events, Event{kind, e.active.Seconds(), since.Seconds(), e.s.Interval})
}

// advance counts running time and reports whether a bell is due.
func (e *Engine) advance() (bell bool) {
	now := e.Now()
	if e.snap.Status == "running" {
		d := now.Sub(e.last)
		e.active, e.sinceBell = e.active+d, e.sinceBell+d
		e.active = min(e.active, e.target)
		if e.sinceBell.Seconds() >= e.s.Interval {
			e.record("bell", e.sinceBell)
			e.sinceBell, bell = 0, true // at most one after sleep
			e.snap.Bells++
		}
		if e.active >= e.target {
			e.snap.Status, bell = "review", true
			e.record("completed", e.sinceBell)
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
		e.record("paused", e.sinceBell)
	case "paused":
		e.snap.Status = "running"
		e.record("resumed", e.sinceBell)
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
	e.record("drift", e.sinceBell)
	e.sinceBell = 0
	e.snap.Drifts++
}

// End stops early and asks for the review.
func (e *Engine) End() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.advance()
	if e.snap.Status == "running" || e.snap.Status == "paused" {
		e.record("ended", e.sinceBell)
		e.snap.Status = "review"
	}
}

// Review rates the session once and sets the next starting interval.
func (e *Engine) Review(r ReviewInput) {
	e.mu.Lock()
	if e.snap.Status != "review" {
		e.mu.Unlock()
		return
	}
	e.s = e.cfg.ApplyReview(e.s, r)
	e.cfg.Start = e.s.Interval
	kind := r.Rating
	if kind == "" {
		kind = "reviewed"
	}
	e.record(kind, e.sinceBell)
	s := e.ses
	s.Rating = r.Rating
	s.Focus = r.Focus
	s.Cadence = r.Cadence
	s.Accomplished = r.Accomplished
	s.Ended, s.Active, s.Final = e.Now(), e.active.Seconds(), e.s.Interval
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
