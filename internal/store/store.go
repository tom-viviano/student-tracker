// Package store persists tracks, goals and activities in a local SQLite file.
package store

import (
	"database/sql"
	"errors"
	"math"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a row with the requested id does not exist.
var ErrNotFound = errors.New("not found")

// Activity and goal statuses.
const (
	GoalActive = "active"
	GoalDone   = "done"

	ActPlanned = "planned"
	ActDoing   = "doing"
	ActDone    = "done"
)

const schema = `
CREATE TABLE IF NOT EXISTS tracks (
	id         INTEGER PRIMARY KEY,
	name       TEXT NOT NULL,
	color      TEXT NOT NULL DEFAULT '#4f6bed',
	created_at TEXT NOT NULL DEFAULT (date('now','localtime'))
);
CREATE TABLE IF NOT EXISTS goals (
	id             INTEGER PRIMARY KEY,
	track_id       INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
	title          TEXT NOT NULL,
	description    TEXT NOT NULL DEFAULT '',
	estimate_hours REAL NOT NULL DEFAULT 0,
	target_date    TEXT NOT NULL DEFAULT '',
	status         TEXT NOT NULL DEFAULT 'active',
	completed_at   TEXT NOT NULL DEFAULT '',
	created_at     TEXT NOT NULL DEFAULT (date('now','localtime'))
);
CREATE TABLE IF NOT EXISTS activities (
	id            INTEGER PRIMARY KEY,
	goal_id       INTEGER NOT NULL REFERENCES goals(id) ON DELETE CASCADE,
	title         TEXT NOT NULL,
	notes         TEXT NOT NULL DEFAULT '',
	date          TEXT NOT NULL DEFAULT '',
	planned_hours REAL NOT NULL DEFAULT 0,
	actual_hours  REAL NOT NULL DEFAULT 0,
	status        TEXT NOT NULL DEFAULT 'planned',
	created_at    TEXT NOT NULL DEFAULT (date('now','localtime'))
);
CREATE INDEX IF NOT EXISTS goals_track ON goals(track_id);
CREATE INDEX IF NOT EXISTS activities_goal ON activities(goal_id);
CREATE INDEX IF NOT EXISTS activities_date ON activities(date);
CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
`

// Store is the database handle. All dates are "YYYY-MM-DD" strings; an empty
// string means "no date".
type Store struct{ db *sql.DB }

// Open opens (creating if needed) the database file at path.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	// One connection keeps the per-connection pragmas (foreign_keys) reliable
	// and is plenty for a single-user app.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// ---- settings ----

func (s *Store) Setting(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key,value) VALUES(?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// ---- tracks ----

type Track struct {
	ID          int64
	Name        string
	Color       string
	ActiveGoals int
	DoneGoals   int
	LoggedHours float64
}

const trackSelect = `SELECT t.id, t.name, t.color,
	(SELECT COUNT(*) FROM goals WHERE track_id=t.id AND status='active'),
	(SELECT COUNT(*) FROM goals WHERE track_id=t.id AND status='done'),
	COALESCE((SELECT SUM(a.actual_hours) FROM activities a JOIN goals g ON g.id=a.goal_id WHERE g.track_id=t.id),0)
	FROM tracks t `

func scanTrack(r interface{ Scan(...any) error }) (Track, error) {
	var t Track
	err := r.Scan(&t.ID, &t.Name, &t.Color, &t.ActiveGoals, &t.DoneGoals, &t.LoggedHours)
	return t, err
}

func (s *Store) Tracks() ([]Track, error) {
	rows, err := s.db.Query(trackSelect + `ORDER BY t.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Track
	for rows.Next() {
		t, err := scanTrack(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) Track(id int64) (Track, error) {
	t, err := scanTrack(s.db.QueryRow(trackSelect+`WHERE t.id=?`, id))
	return t, notFound(err)
}

func (s *Store) CreateTrack(name, color string) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO tracks(name,color) VALUES(?,?)`, name, color)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateTrack(id int64, name, color string) error {
	return affected(s.db.Exec(`UPDATE tracks SET name=?, color=? WHERE id=?`, name, color, id))
}

// DeleteTrack removes the track with all of its goals and activities.
func (s *Store) DeleteTrack(id int64) error {
	return affected(s.db.Exec(`DELETE FROM tracks WHERE id=?`, id))
}

// ---- goals ----

type Goal struct {
	ID            int64
	TrackID       int64
	TrackName     string
	TrackColor    string
	Title         string
	Description   string
	EstimateHours float64
	TargetDate    string
	Status        string
	CompletedAt   string
	LoggedHours   float64 // sum of actual hours over the goal's activities
	PlannedHours  float64 // sum of planned hours over the goal's activities
	ActivityCount int
	DoneCount     int
}

// Percent is the goal's progress, 0-100. With an hour estimate it is hours
// logged against the estimate; without one it falls back to the share of
// activities finished. A completed goal is always 100.
func (g Goal) Percent() int {
	if g.Status == GoalDone {
		return 100
	}
	var p float64
	switch {
	case g.EstimateHours > 0:
		p = g.LoggedHours / g.EstimateHours
	case g.ActivityCount > 0:
		p = float64(g.DoneCount) / float64(g.ActivityCount)
	}
	return int(math.Round(math.Min(p, 1) * 100))
}

// HasProgress reports whether there is anything to show for the goal yet: an
// estimate to measure against, activities, or time logged.
func (g Goal) HasProgress() bool {
	return g.Status == GoalDone || g.EstimateHours > 0 || g.ActivityCount > 0 || g.LoggedHours > 0
}

// RemainingHours is the estimate not yet covered by logged hours.
func (g Goal) RemainingHours() float64 {
	return math.Max(g.EstimateHours-g.LoggedHours, 0)
}

const goalSelect = `SELECT g.id, g.track_id, t.name, t.color, g.title, g.description,
	g.estimate_hours, g.target_date, g.status, g.completed_at,
	COALESCE(a.logged,0), COALESCE(a.planned,0), COALESCE(a.cnt,0), COALESCE(a.done,0)
	FROM goals g JOIN tracks t ON t.id=g.track_id
	LEFT JOIN (SELECT goal_id, SUM(actual_hours) logged, SUM(planned_hours) planned,
		COUNT(*) cnt, SUM(status='done') done FROM activities GROUP BY goal_id) a ON a.goal_id=g.id `

const goalOrder = ` ORDER BY g.target_date='', g.target_date, t.name COLLATE NOCASE, g.id`

func scanGoal(r interface{ Scan(...any) error }) (Goal, error) {
	var g Goal
	err := r.Scan(&g.ID, &g.TrackID, &g.TrackName, &g.TrackColor, &g.Title, &g.Description,
		&g.EstimateHours, &g.TargetDate, &g.Status, &g.CompletedAt,
		&g.LoggedHours, &g.PlannedHours, &g.ActivityCount, &g.DoneCount)
	return g, err
}

func (s *Store) goals(where string, args ...any) ([]Goal, error) {
	rows, err := s.db.Query(goalSelect+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Goal
	for rows.Next() {
		g, err := scanGoal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// GoalsByStatus lists goals across all tracks with the given status.
func (s *Store) GoalsByStatus(status string) ([]Goal, error) {
	return s.goals(`WHERE g.status=?`+goalOrder, status)
}

// GoalsForTrack lists every goal of one track.
func (s *Store) GoalsForTrack(trackID int64) ([]Goal, error) {
	return s.goals(`WHERE g.track_id=?`+goalOrder, trackID)
}

// GoalsCompletedSince lists goals completed on or after the given date.
func (s *Store) GoalsCompletedSince(from string) ([]Goal, error) {
	return s.goals(`WHERE g.status='done' AND g.completed_at>=? ORDER BY g.completed_at DESC, g.id`, from)
}

func (s *Store) Goal(id int64) (Goal, error) {
	g, err := scanGoal(s.db.QueryRow(goalSelect+`WHERE g.id=?`, id))
	return g, notFound(err)
}

type GoalInput struct {
	Title         string
	Description   string
	EstimateHours float64
	TargetDate    string
}

func (s *Store) CreateGoal(trackID int64, in GoalInput) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO goals(track_id,title,description,estimate_hours,target_date) VALUES(?,?,?,?,?)`,
		trackID, in.Title, in.Description, in.EstimateHours, in.TargetDate)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateGoal(id int64, in GoalInput) error {
	return affected(s.db.Exec(`UPDATE goals SET title=?, description=?, estimate_hours=?, target_date=? WHERE id=?`,
		in.Title, in.Description, in.EstimateHours, in.TargetDate, id))
}

// SetGoalStatus marks a goal done (stamping today as its completion date) or
// active again (clearing it).
func (s *Store) SetGoalStatus(id int64, status, today string) error {
	completed := ""
	if status == GoalDone {
		completed = today
	}
	return affected(s.db.Exec(`UPDATE goals SET status=?, completed_at=? WHERE id=?`, status, completed, id))
}

func (s *Store) DeleteGoal(id int64) error {
	return affected(s.db.Exec(`DELETE FROM goals WHERE id=?`, id))
}

// ---- activities ----

type Activity struct {
	ID           int64
	GoalID       int64
	GoalTitle    string
	TrackName    string
	TrackColor   string
	Title        string
	Notes        string
	Date         string
	PlannedHours float64
	ActualHours  float64
	Status       string
}

// DoneDefault is the hours value to offer when finishing the activity: what
// was already logged, or else what was planned.
func (a Activity) DoneDefault() float64 {
	if a.ActualHours > 0 {
		return a.ActualHours
	}
	return a.PlannedHours
}

const activitySelect = `SELECT a.id, a.goal_id, g.title, t.name, t.color, a.title, a.notes,
	a.date, a.planned_hours, a.actual_hours, a.status
	FROM activities a JOIN goals g ON g.id=a.goal_id JOIN tracks t ON t.id=g.track_id `

const activityOrder = ` ORDER BY a.date='', a.date, a.id`

func scanActivity(r interface{ Scan(...any) error }) (Activity, error) {
	var a Activity
	err := r.Scan(&a.ID, &a.GoalID, &a.GoalTitle, &a.TrackName, &a.TrackColor, &a.Title, &a.Notes,
		&a.Date, &a.PlannedHours, &a.ActualHours, &a.Status)
	return a, err
}

func (s *Store) activities(where string, args ...any) ([]Activity, error) {
	rows, err := s.db.Query(activitySelect+where+activityOrder, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Activity
	for rows.Next() {
		a, err := scanActivity(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) ActivitiesForGoal(goalID int64) ([]Activity, error) {
	return s.activities(`WHERE a.goal_id=?`, goalID)
}

// ActivitiesBetween lists activities scheduled from..to inclusive.
func (s *Store) ActivitiesBetween(from, to string) ([]Activity, error) {
	return s.activities(`WHERE a.date>=? AND a.date<=?`, from, to)
}

// ActivitiesByStatus lists activities with the given status on active goals.
func (s *Store) ActivitiesByStatus(status string) ([]Activity, error) {
	return s.activities(`WHERE a.status=? AND g.status='active'`, status)
}

// ActivitiesOverdue lists unfinished activities scheduled before the given date.
func (s *Store) ActivitiesOverdue(before string) ([]Activity, error) {
	return s.activities(`WHERE a.date<>'' AND a.date<? AND a.status<>'done' AND g.status='active'`, before)
}

// ActivitiesUnscheduled lists unfinished activities that have no date yet.
func (s *Store) ActivitiesUnscheduled() ([]Activity, error) {
	return s.activities(`WHERE a.date='' AND a.status<>'done' AND g.status='active'`)
}

func (s *Store) Activity(id int64) (Activity, error) {
	a, err := scanActivity(s.db.QueryRow(activitySelect+`WHERE a.id=?`, id))
	return a, notFound(err)
}

type ActivityInput struct {
	GoalID       int64
	Title        string
	Notes        string
	Date         string
	PlannedHours float64
	ActualHours  float64
	Status       string
}

func (s *Store) CreateActivity(in ActivityInput) (int64, error) {
	if in.Status == "" {
		in.Status = ActPlanned
	}
	res, err := s.db.Exec(`INSERT INTO activities(goal_id,title,notes,date,planned_hours,actual_hours,status) VALUES(?,?,?,?,?,?,?)`,
		in.GoalID, in.Title, in.Notes, in.Date, in.PlannedHours, in.ActualHours, in.Status)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateActivity(id int64, in ActivityInput) error {
	return affected(s.db.Exec(`UPDATE activities SET goal_id=?, title=?, notes=?, date=?, planned_hours=?, actual_hours=?, status=? WHERE id=?`,
		in.GoalID, in.Title, in.Notes, in.Date, in.PlannedHours, in.ActualHours, in.Status, id))
}

// SetActivityStatus changes only the status. When hours is non-nil the actual
// hours are recorded too (used when finishing an activity).
func (s *Store) SetActivityStatus(id int64, status string, hours *float64) error {
	if hours != nil {
		return affected(s.db.Exec(`UPDATE activities SET status=?, actual_hours=? WHERE id=?`, status, *hours, id))
	}
	return affected(s.db.Exec(`UPDATE activities SET status=? WHERE id=?`, status, id))
}

// SetActivityDate moves an activity to another day ("" unschedules it).
func (s *Store) SetActivityDate(id int64, date string) error {
	// Check existence first: an UPDATE to the same date changes no rows on
	// some drivers' accounting, and must not read as "not found".
	if _, err := s.Activity(id); err != nil {
		return err
	}
	_, err := s.db.Exec(`UPDATE activities SET date=? WHERE id=?`, date, id)
	return err
}

func (s *Store) DeleteActivity(id int64) error {
	return affected(s.db.Exec(`DELETE FROM activities WHERE id=?`, id))
}

// ---- reporting ----

type TrackHours struct {
	Name  string
	Color string
	Hours float64
}

// HoursByTrack sums the hours logged per track on activities dated from..to
// inclusive. Tracks with nothing logged are included with zero hours.
func (s *Store) HoursByTrack(from, to string) ([]TrackHours, error) {
	rows, err := s.db.Query(`SELECT t.name, t.color, COALESCE(SUM(a.actual_hours),0)
		FROM tracks t
		LEFT JOIN goals g ON g.track_id=t.id
		LEFT JOIN activities a ON a.goal_id=g.id AND a.date>=? AND a.date<=?
		GROUP BY t.id ORDER BY t.name COLLATE NOCASE`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TrackHours
	for rows.Next() {
		var th TrackHours
		if err := rows.Scan(&th.Name, &th.Color, &th.Hours); err != nil {
			return nil, err
		}
		out = append(out, th)
	}
	return out, rows.Err()
}

// ---- helpers ----

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
