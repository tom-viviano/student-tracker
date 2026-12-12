package store

import (
	"errors"
	"path/filepath"
	"testing"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "with space", "..", "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestProgressAndCascade(t *testing.T) {
	s := open(t)
	id := must[int64](t)
	tr := id(s.CreateTrack("Math", "#112233"))
	g := id(s.CreateGoal(tr, GoalInput{Title: "Algebra", EstimateHours: 10}))
	a1 := id(s.CreateActivity(ActivityInput{GoalID: g, Title: "Ch 1", Date: "2026-12-07", PlannedHours: 2}))
	id(s.CreateActivity(ActivityInput{GoalID: g, Title: "Ch 2", PlannedHours: 3}))

	h := 2.5
	if err := s.SetActivityStatus(a1, ActDone, &h); err != nil {
		t.Fatal(err)
	}
	goal := must[Goal](t)(s.Goal(g))
	if goal.LoggedHours != 2.5 || goal.PlannedHours != 5 || goal.ActivityCount != 2 || goal.DoneCount != 1 {
		t.Fatalf("aggregates wrong: %+v", goal)
	}
	if goal.Percent() != 25 {
		t.Fatalf("percent = %d, want 25", goal.Percent())
	}
	if goal.RemainingHours() != 7.5 {
		t.Fatalf("remaining = %v", goal.RemainingHours())
	}

	hours := must[[]TrackHours](t)(s.HoursByTrack("2026-12-01", "2026-12-31"))
	if len(hours) != 1 || hours[0].Hours != 2.5 {
		t.Fatalf("hours by track: %+v", hours)
	}
	if err := s.SetActivityDate(a1, "2026-12-09"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetActivityDate(a1, "2026-12-09"); err != nil {
		t.Fatalf("moving to the same day: %v", err)
	}
	if a := must[Activity](t)(s.Activity(a1)); a.Date != "2026-12-09" || a.ActualHours != 2.5 || a.Status != ActDone {
		t.Fatalf("move changed more than the date: %+v", a)
	}
	if err := s.SetActivityDate(999, "2026-12-09"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if un := must[[]Activity](t)(s.ActivitiesUnscheduled()); len(un) != 1 || un[0].Title != "Ch 2" {
		t.Fatalf("unscheduled: %+v", un)
	}

	if err := s.SetGoalStatus(g, GoalDone, "2026-12-11"); err != nil {
		t.Fatal(err)
	}
	if done := must[[]Goal](t)(s.GoalsCompletedSince("2026-12-01")); len(done) != 1 || done[0].Percent() != 100 {
		t.Fatalf("completed: %+v", done)
	}

	// Deleting the track must take its goals and activities with it.
	if err := s.DeleteTrack(tr); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Goal(g); !errors.Is(err, ErrNotFound) {
		t.Fatalf("goal survived track delete: %v", err)
	}
	if _, err := s.Activity(a1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("activity survived track delete: %v", err)
	}
}

func TestPercentFallbacks(t *testing.T) {
	cases := []struct {
		g    Goal
		want int
	}{
		{Goal{}, 0},
		{Goal{ActivityCount: 4, DoneCount: 1}, 25},
		{Goal{EstimateHours: 2, LoggedHours: 5}, 100},
		{Goal{Status: GoalDone}, 100},
	}
	for _, c := range cases {
		if got := c.g.Percent(); got != c.want {
			t.Errorf("%+v: got %d want %d", c.g, got, c.want)
		}
	}
}

func TestSettingsAndNotFound(t *testing.T) {
	s := open(t)
	if v, err := s.Setting("student"); err != nil || v != "" {
		t.Fatalf("empty setting: %q %v", v, err)
	}
	if err := s.SetSetting("student", "A"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting("student", "B"); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Setting("student"); v != "B" {
		t.Fatalf("setting = %q", v)
	}
	if err := s.UpdateTrack(99, "x", "#000000"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}
