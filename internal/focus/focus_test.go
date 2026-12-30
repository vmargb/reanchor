package focus

import (
	"testing"
	"time"
)

func TestAlgorithm(t *testing.T) {
	c, s := Default, State{100, 1.15}
	for event, want := range map[string]float64{"focused": 118, "distracted": 80, "early": 43, "mixed": 100, "skipped": 100} {
		if g := c.Apply(s, event, 50); g.Interval != want {
			t.Fatal(event, g)
		}
	}
	up, down := s, s
	for range 30 {
		up, down = c.Apply(up, "focused", 0), c.Apply(down, "distracted", 0)
	}
	if up != (State{300, 1.30}) || down != (State{30, 1.05}) {
		t.Fatal("bounds", up, down)
	}
}

func TestSession(t *testing.T) {
	now := time.Unix(0, 0)
	e := New(Default)
	e.Now = func() time.Time { return now }
	e.Rand = func() float64 { return 0.5 }
	var saved []Session
	e.OnDone = func(s Session) { saved = append(saved, s) }
	pass := func(sec int) bool { now = now.Add(time.Duration(sec) * time.Second); return e.Tick() }

	e.Start("x", 5)
	if pass(59) || !pass(1) || !pass(60) {
		t.Fatal("bells should repeat without feedback")
	}
	e.TogglePause()
	if pass(900) {
		t.Fatal("bell while paused")
	}
	e.TogglePause()
	if !pass(3600) || e.Snapshot().Status != "review" || pass(60) {
		t.Fatal("should finish once after sleep")
	}
	e.Review(ReviewInput{Rating: "focused"})
	e.Review(ReviewInput{Rating: "focused"})
	if len(saved) != 1 || saved[0].Final != 78 || saved[0].Active != 300 {
		t.Fatal(saved)
	}
	e.Start("y", 5)
	if e.Snapshot().Interval != 78 {
		t.Fatal("next session should use the learned interval")
	}
}

func TestChunksAndCatch(t *testing.T) {
	now := time.Unix(0, 0)
	e := New(Default)
	e.Now = func() time.Time { return now }
	e.Rand = func() float64 { return 0.5 }
	var got Session
	e.OnDone = func(s Session) { got = s }
	pass := func(sec int) { now = now.Add(time.Duration(sec) * time.Second); e.Tick() }

	e.Start("q3\nq4", 10)
	pass(60)
	pass(5)
	e.Drifted()
	if e.Snapshot().Interval != 51 {
		t.Fatal("bell catch should be gentle", e.Snapshot())
	}
	e.NextChunk()
	pass(20)
	e.End()
	e.Review(ReviewInput{Rating: "skipped"})
	if len(got.Chunks) != 2 || got.Chunks[0] != (Chunk{"q3", 65, true}) || got.Chunks[1] != (Chunk{"q4", 20, false}) {
		t.Fatal(got.Chunks)
	}
}
