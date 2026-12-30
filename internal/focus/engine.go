package focus

import (
	"context"
	"math/rand/v2"
	"strings"
	"sync"
	"time"
)

type Snapshot struct {
	Status    string   `json:"status"` // idle, running, paused, review
	Task      string   `json:"task"`
	Interval  float64  `json:"interval"`
	Remaining float64  `json:"remaining"` // whole session
	Bells     int      `json:"bells"`
	Drifts    int      `json:"drifts"`
	Chunk     string   `json:"chunk"` // task being timed
	Queue     []string `json:"queue"`
}

// Chunk is one small task, timed in active seconds.
type Chunk struct {
	Name   string  `json:"name"`
	Active float64 `json:"active"`
	Done   bool    `json:"done"`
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
	Chunks                 []Chunk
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
	Rand                      func() float64 // [0,1), varies each gap
	gap                       float64        // seconds until the next bell
	chunkStart                time.Duration
	afterBell, quiet          bool // last checkpoint was a bell; no drift since
	OnDone                    func(Session)
}

func New(c Config) *Engine {
	return &Engine{cfg: c, s: State{c.Start, c.Ease}, snap: Snapshot{Status: "idle"},
		// Round(0) drops the monotonic clock so time asleep counts.
		Now: func() time.Time { return time.Now().Round(0) }, OnDone: func(Session) {}, Rand: rand.Float64}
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
	var names []string
	for _, n := range strings.Split(task, "\n") {
		if n = strings.TrimSpace(n); n != "" {
			names = append(names, n)
		}
	}
	task = strings.Join(names, ", ")
	e.afterBell, e.quiet, e.chunkStart = false, false, 0
	e.nextGap()
	e.ses = Session{Task: task, Started: e.last, Initial: e.s.Interval}
	e.snap = Snapshot{Status: "running", Task: task}
	if len(names) > 0 {
		e.snap.Chunk, e.snap.Queue = names[0], names[1:]
	}
	e.record("start", 0)
}

func (e *Engine) record(kind string, since time.Duration) {
	e.ses.Events = append(e.ses.Events, Event{kind, e.active.Seconds(), since.Seconds(), e.s.Interval})
}

// nextGap picks 80% to 120% of the current interval.
func (e *Engine) nextGap() { e.gap = e.s.Interval * (0.8 + 0.4*e.Rand()) }

func (e *Engine) closeChunk(done bool) {
	if e.snap.Chunk != "" {
		e.ses.Chunks = append(e.ses.Chunks, Chunk{e.snap.Chunk, (e.active - e.chunkStart).Seconds(), done})
		e.snap.Chunk = ""
	}
	e.chunkStart = e.active
}

// NextChunk finishes the current task and starts timing the next queued one.
func (e *Engine) NextChunk() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.advance()
	if (e.snap.Status != "running" && e.snap.Status != "paused") || e.snap.Chunk == "" {
		return
	}
	e.closeChunk(true)
	if len(e.snap.Queue) > 0 {
		e.snap.Chunk, e.snap.Queue = e.snap.Queue[0], e.snap.Queue[1:]
	}
}

// AddChunk queues a task, or starts it if none is being timed.
func (e *Engine) AddChunk(name string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.advance()
	name = strings.TrimSpace(name)
	if (e.snap.Status != "running" && e.snap.Status != "paused") || name == "" {
		return
	}
	if e.snap.Chunk == "" {
		e.chunkStart, e.snap.Chunk = e.active, name
	} else {
		e.snap.Queue = append(e.snap.Queue, name)
	}
}

// advance counts running time and reports whether a bell is due.
func (e *Engine) advance() (bell bool) {
	now := e.Now()
	if e.snap.Status == "running" {
		d := now.Sub(e.last)
		e.active, e.sinceBell = e.active+d, e.sinceBell+d
		e.active = min(e.active, e.target)
		if e.sinceBell.Seconds() >= e.gap {
			e.record("bell", e.sinceBell)
			e.sinceBell, bell = 0, true // at most one after sleep
			e.snap.Bells++
			if e.quiet { // the whole gap after the last bell had no drift
				e.s.Interval = e.cfg.clamp(e.s.Interval * 1.05)
			}
			e.afterBell, e.quiet = true, true
			e.nextGap()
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
	kind, event := "drift", "early"
	if e.afterBell && e.sinceBell <= 15*time.Second {
		kind, event = "caught", "caught"
	}
	e.s = e.cfg.Apply(e.s, event, e.sinceBell.Seconds())
	e.record(kind, e.sinceBell)
	e.afterBell, e.quiet = false, false
	e.nextGap()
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
	e.closeChunk(false)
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
