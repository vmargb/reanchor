package main

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	_ "modernc.org/sqlite"

	"reanchor/internal/focus"
	"reanchor/internal/stats"
)

//go:embed all:frontend/dist
var assets embed.FS

type Settings struct {
	Start    float64 `json:"start"`   // chosen by the user; only Save changes it
	Learned  float64 `json:"learned"` // uncategorised sessions' interval, 0 if none
	Min      float64 `json:"min"`
	Max      float64 `json:"max"`
	Minutes  int     `json:"minutes"`
	Volume   float64 `json:"volume"` // 0 is silent
	OnTop    bool    `json:"onTop"`
	Category int64   `json:"category"` // 0 is uncategorised
}

type Row struct {
	ID       int64   `json:"id"`
	Category string  `json:"category"`
	Task     string  `json:"task"`
	Active   float64 `json:"active"`
	Drifts   int     `json:"drifts"`
	Final    float64 `json:"final"`
}

type HistoryRow struct {
	ID           int64   `json:"id"`
	Category     string  `json:"category"`
	Task         string  `json:"task"`
	Active       float64 `json:"active"`
	Drifts       int     `json:"drifts"`
	Final        float64 `json:"final"`
	Rating       string  `json:"rating"`
	Focus        int     `json:"focus"`
	Cadence      string  `json:"cadence"`
	Accomplished string  `json:"accomplished"`
	Started      int64   `json:"started"`
}

type Category struct {
	ID    int64   `json:"id"`
	Name  string  `json:"name"`
	Start float64 `json:"start"` // 0 until a session is saved
}

type View struct {
	Categories []Category `json:"categories"`
	focus.Snapshot
	Settings      Settings `json:"settings"`
	History       []Row    `json:"history"`
	ShortcutError string   `json:"shortcutError"`
}

type App struct {
	mu            sync.Mutex
	engine        *focus.Engine
	db            *sql.DB
	win           *application.WebviewWindow
	set           Settings
	shortcutError string
}

// The App owns every interval that outlives a session

// startInterval is where the next session in a category begins
func (a *App) startInterval(category int64) float64 {
	if category <= 0 {
		if a.set.Learned > 0 {
			return a.set.Learned
		}
		return a.set.Start
	}
	var v sql.NullFloat64
	if err := a.db.QueryRow(`SELECT start_interval FROM categories WHERE id=?`, category).Scan(&v); err != nil {
		log.Print(err)
	} else if v.Valid {
		return v.Float64
	}
	return a.set.Start
}

// setLearned stores a category's learned interval; 0 forgets it
func (a *App) setLearned(category int64, v float64) error {
	if category <= 0 {
		a.set.Learned = v
		a.store()
		return nil
	}
	_, err := a.db.Exec(`UPDATE categories SET start_interval=NULLIF(?,0) WHERE id=?`, v, category)
	return err
}

func (a *App) store() {
	b, _ := json.Marshal(a.set)
	if _, err := a.db.Exec(`INSERT OR REPLACE INTO settings VALUES(1,?)`, string(b)); err != nil {
		log.Print(err)
	}
}

func (a *App) State() View {
	a.mu.Lock()
	defer a.mu.Unlock()
	v := View{Snapshot: a.engine.Snapshot(), Settings: a.set, ShortcutError: a.shortcutError, Categories: []Category{}}
	if cats, err := a.db.Query(`SELECT id,name,COALESCE(start_interval,0) FROM categories WHERE archived=0 ORDER BY name`); err != nil {
		log.Print(err)
	} else {
		for cats.Next() {
			var c Category
			if cats.Scan(&c.ID, &c.Name, &c.Start) == nil {
				v.Categories = append(v.Categories, c)
			}
		}
		cats.Close()
	}
	rows, err := a.db.Query(`SELECT s.id, COALESCE(c.name,'Uncategorised'), s.task, s.active, s.drifts, s.final
		FROM focus_sessions s LEFT JOIN categories c ON c.id=s.category ORDER BY s.id DESC LIMIT 5`)
	if err != nil {
		log.Print(err)
		return v
	}
	defer rows.Close()
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.ID, &r.Category, &r.Task, &r.Active, &r.Drifts, &r.Final); err == nil {
			v.History = append(v.History, r)
		}
	}
	return v
}

func (a *App) Start(category int64, task string, minutes int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if minutes < 1 || a.engine.Snapshot().Status != "idle" {
		return
	}
	a.set.Minutes, a.set.Category = minutes, category
	a.store()
	c := focus.Default
	c.Start, c.Min, c.Max = a.startInterval(category), a.set.Min, a.set.Max
	a.engine.Start(c, task, minutes)
}

func (a *App) Save(s Settings) error {
	if s.Min < 10 || s.Start < s.Min || s.Max < s.Start || s.Minutes < 1 {
		return errors.New("use 10 ≤ shortest ≤ first bell ≤ longest")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s.Category, s.Learned = a.set.Category, a.set.Learned
	if s.Start != a.set.Start {
		s.Learned = 0 // a newly chosen interval applies to uncategorised at once
	}
	a.set = s
	a.store()
	a.win.SetAlwaysOnTop(s.OnTop)
	return nil
}

func (a *App) TogglePause()         { a.engine.TogglePause() }
func (a *App) Drifted()             { a.engine.Drifted() }
func (a *App) End()                 { a.engine.End() }
func (a *App) NextChunk()           { a.engine.NextChunk() }
func (a *App) AddChunk(name string) { a.engine.AddChunk(name) }

// Review holds the app lock until the session is saved, so Start can't change
// the category or read the old interval in between
func (a *App) Review(r focus.ReviewInput) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s, ok := a.engine.Review(r); ok {
		a.saved(s)
	}
}

// ResetCategoryInterval forgets what was learned, so the next session starts
// from Settings.Start. 0 is uncategorised
func (a *App) ResetCategoryInterval(id int64) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.setLearned(id, 0)
}

// TestBell plays the bell, macos plays natively so a hidden window can't mute it
func (a *App) TestBell(volume float64) {
	if volume <= 0 {
		return
	}
	if runtime.GOOS != "darwin" {
		application.Get().Event.Emit("beep", volume)
		return
	}
	go func() {
		if err := exec.Command("afplay", "-v", fmt.Sprint(4*volume*volume), "/System/Library/Sounds/Glass.aiff").Run(); err != nil {
			log.Print(err)
		}
	}()
}

// saved records a reviewed session; the next one starts from its final interval
// The caller holds a.mu
func (a *App) saved(s focus.Session) {
	res, err := a.db.Exec(`INSERT INTO focus_sessions(task,started,ended,active,initial,final,bells,drifts,rating,focus_score,cadence,accomplished,category) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		s.Task, s.Started.Unix(), s.Ended.Unix(), s.Active, s.Initial, s.Final, s.Bells, s.Drifts, s.Rating, s.Focus, s.Cadence, s.Accomplished, a.set.Category)
	if err != nil {
		log.Print(err)
	} else if id, err := res.LastInsertId(); err != nil {
		log.Print(err)
	} else {
		for _, c := range s.Chunks {
			if _, err := a.db.Exec(`INSERT INTO chunks(session,name,active,done) VALUES(?,?,?,?)`, id, c.Name, c.Active, c.Done); err != nil {
				log.Print(err)
			}
		}
		for _, ev := range s.Events {
			if _, err := a.db.Exec(`INSERT INTO session_events(session,kind,at,since,"interval") VALUES(?,?,?,?,?)`,
				id, ev.Kind, ev.At, ev.Since, ev.Interval); err != nil {
				log.Print(err)
			}
		}
	}
	if err := a.setLearned(a.set.Category, s.Final); err != nil {
		log.Print(err)
	}
}

func openDB() (*sql.DB, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, "ReAnchor")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "reanchor.db"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS settings(id INTEGER PRIMARY KEY, json TEXT);
		CREATE TABLE IF NOT EXISTS categories(id INTEGER PRIMARY KEY, name TEXT NOT NULL, archived INTEGER DEFAULT 0, start_interval REAL);
		CREATE TABLE IF NOT EXISTS focus_sessions(
			id INTEGER PRIMARY KEY, task TEXT, started INTEGER, ended INTEGER,
			active REAL, initial REAL, final REAL, bells INTEGER, drifts INTEGER,
			rating TEXT, focus_score INTEGER, cadence TEXT, accomplished TEXT, category INTEGER DEFAULT 0
		);
		CREATE TABLE IF NOT EXISTS session_events(id INTEGER PRIMARY KEY, session INTEGER, kind TEXT, at REAL, since REAL, "interval" REAL);
		CREATE TABLE IF NOT EXISTS chunks(id INTEGER PRIMARY KEY, session INTEGER, name TEXT, active REAL, done INTEGER)`)
	return db, err
}

func (a *App) AddCategory(name string) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, errors.New("enter a name")
	}
	r, err := a.db.Exec(`INSERT INTO categories(name) VALUES(?)`, name)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (a *App) RenameCategory(id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("enter a name")
	}
	var taken int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM categories WHERE name=? AND id<>?`, name, id).Scan(&taken); err != nil {
		return err
	}
	if taken > 0 {
		return errors.New("that name is already used, possibly by a removed category")
	}
	_, err := a.db.Exec(`UPDATE categories SET name=? WHERE id=?`, name, id)
	return err
}

// hides it from the picker, but its hours stay on the dashboard
func (a *App) RemoveCategory(id int64) error {
	_, err := a.db.Exec(`UPDATE categories SET archived=1 WHERE id=?`, id)
	return err
}

// Chunks returns one saved session's tasks in order.
func (a *App) Chunks(id int64) ([]focus.Chunk, error) {
	rows, err := a.db.Query(`SELECT name,active,done FROM chunks WHERE session=? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []focus.Chunk{}
	for rows.Next() {
		var c focus.Chunk
		if err := rows.Scan(&c.Name, &c.Active, &c.Done); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Timeline returns one saved session's events in order.
func (a *App) Timeline(id int64) ([]focus.Event, error) {
	rows, err := a.db.Query(`SELECT kind,at,since,"interval" FROM session_events WHERE session=? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []focus.Event{}
	for rows.Next() {
		var e focus.Event
		if err := rows.Scan(&e.Kind, &e.At, &e.Since, &e.Interval); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (a *App) Sessions(filter string) ([]HistoryRow, error) {
	q := `SELECT s.id, COALESCE(c.name,'Uncategorised'), s.task, s.active, s.drifts, s.final,
		COALESCE(s.rating,''), COALESCE(s.focus_score,0), COALESCE(s.cadence,''), COALESCE(s.accomplished,''), s.started
		FROM focus_sessions s LEFT JOIN categories c ON c.id=s.category`
	var args []any
	if filter != "" {
		q += ` WHERE COALESCE(c.name,'Uncategorised')=?`
		args = append(args, filter)
	}
	q += ` ORDER BY s.id DESC`
	rows, err := a.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HistoryRow{}
	for rows.Next() {
		var r HistoryRow
		if err := rows.Scan(&r.ID, &r.Category, &r.Task, &r.Active, &r.Drifts, &r.Final, &r.Rating, &r.Focus, &r.Cadence, &r.Accomplished, &r.Started); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (a *App) Stats(filter string) (stats.Dashboard, error) {
	rows, err := a.db.Query(`SELECT s.started, s.active, COALESCE(c.name,'Uncategorised')
		FROM focus_sessions s LEFT JOIN categories c ON c.id=s.category ORDER BY s.id`)
	if err != nil {
		return stats.Dashboard{}, err
	}
	defer rows.Close()
	var entries []stats.Entry
	for rows.Next() {
		var at int64
		var e stats.Entry
		if err := rows.Scan(&at, &e.Seconds, &e.Category); err != nil {
			return stats.Dashboard{}, err
		}
		e.At = time.Unix(at, 0)
		entries = append(entries, e)
	}
	return stats.Build(entries, filter, time.Now()), rows.Err()
}

func main() {
	db, err := openDB()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	a := &App{db: db, set: Settings{Start: 60, Min: 30, Max: 300, Minutes: 30, Volume: 0.5}}
	var raw string
	if db.QueryRow(`SELECT json FROM settings WHERE id=1`).Scan(&raw) == nil {
		if err := json.Unmarshal([]byte(raw), &a.set); err != nil {
			log.Print(err)
		}
	}
	a.engine = focus.New()

	app := application.New(application.Options{
		Name:     "ReAnchor",
		Services: []application.Service{application.NewService(a)},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		// quitting mid-session still saves it
		OnShutdown: func() { a.engine.End(); a.Review(focus.ReviewInput{Rating: "skipped"}) },
	})
	a.win = app.Window.NewWithOptions(application.WebviewWindowOptions{Title: "ReAnchor", Width: 420, Height: 680, URL: "/", AlwaysOnTop: a.set.OnTop})
	a.win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		a.win.Hide()
		e.Cancel()
	})

	open := func() { a.win.Show(); a.win.Focus() }
	menu := app.NewMenu()
	item := func(label string, f func()) { menu.Add(label).OnClick(func(*application.Context) { f() }) }
	item("Open ReAnchor", open)
	item("Start session", func() { set := a.State().Settings; a.Start(set.Category, "", set.Minutes) })
	item("Pause / resume", a.TogglePause)
	item("My mind drifted", a.Drifted)
	item("Done, next task", a.NextChunk)
	item("Quit", app.Quit)
	tray := app.SystemTray.New()
	tray.SetLabel("⚓")
	tray.SetMenu(menu)

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		if err := app.GlobalShortcut.Register("Ctrl+Shift+Space", a.Drifted); err != nil {
			a.mu.Lock()
			a.shortcutError = err.Error()
			a.mu.Unlock()
		}
		if err := app.GlobalShortcut.Register("Ctrl+Shift+Enter", a.NextChunk); err != nil {
			log.Print(err)
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	label := "⚓"
	go a.engine.Run(ctx, func(bell bool) {
		v := a.State()
		app.Event.Emit("state", v)
		next := "⚓"
		if v.Chunk != "" {
			next += " " + v.Chunk
		}
		if next != label {
			label = next
			tray.SetLabel(label)
		}
		if bell {
			a.TestBell(v.Settings.Volume)
		}
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
