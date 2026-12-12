// Package web serves the browser UI: server-rendered pages and plain HTML forms.
package web

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"math"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"student-tracker/internal/report"
	"student-tracker/internal/store"
)

//go:embed templates/*.html static/*
var assets embed.FS

const dateFmt = "2006-01-02"

// HealthBody is what /healthz answers, so a second launch can recognise an
// already-running instance on the port.
const HealthBody = "student-tracker ok"

type Server struct {
	store   *store.Store
	pages   map[string]*template.Template
	dataDir string
	quit    func()
	now     func() time.Time
}

// New builds the server. dataDir is shown on the settings page; quit is
// called when the user presses "Quit" in the UI.
func New(st *store.Store, dataDir string, quit func()) (*Server, error) {
	s := &Server{store: st, pages: map[string]*template.Template{}, dataDir: dataDir, quit: quit, now: time.Now}
	funcs := template.FuncMap{
		"hours":    fmtHours,
		"date":     func(d string) string { return fmtDate(d, "Mon, Jan 2") },
		"longdate": func(d string) string { return fmtDate(d, "Jan 2, 2006") },
		"dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				m[kv[i].(string)] = kv[i+1]
			}
			return m
		},
	}
	names, err := fs.Glob(assets, "templates/*.html")
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if name == "templates/layout.html" {
			continue
		}
		t, err := template.New("").Funcs(funcs).ParseFS(assets, "templates/layout.html", name)
		if err != nil {
			return nil, err
		}
		s.pages[strings.TrimSuffix(strings.TrimPrefix(name, "templates/"), ".html")] = t
	}
	return s, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.dashboard)
	mux.HandleFunc("GET /tracks", s.tracks)
	mux.HandleFunc("POST /tracks", s.trackCreate)
	mux.HandleFunc("GET /tracks/{id}", s.track)
	mux.HandleFunc("POST /tracks/{id}", s.trackUpdate)
	mux.HandleFunc("POST /tracks/{id}/delete", s.trackDelete)
	mux.HandleFunc("POST /goals", s.goalCreate)
	mux.HandleFunc("GET /goals/{id}", s.goal)
	mux.HandleFunc("POST /goals/{id}", s.goalUpdate)
	mux.HandleFunc("POST /goals/{id}/status", s.goalStatus)
	mux.HandleFunc("POST /goals/{id}/delete", s.goalDelete)
	mux.HandleFunc("GET /activities/new", s.activityNew)
	mux.HandleFunc("POST /activities", s.activityCreate)
	mux.HandleFunc("GET /activities/{id}", s.activityEdit)
	mux.HandleFunc("POST /activities/{id}", s.activityUpdate)
	mux.HandleFunc("POST /activities/{id}/status", s.activityStatus)
	mux.HandleFunc("POST /activities/{id}/date", s.activityDate)
	mux.HandleFunc("POST /activities/{id}/delete", s.activityDelete)
	mux.HandleFunc("GET /calendar", s.calendar)
	mux.HandleFunc("GET /report.pdf", s.reportPDF)
	mux.HandleFunc("GET /settings", s.settings)
	mux.HandleFunc("POST /settings", s.settingsSave)
	mux.HandleFunc("POST /quit", s.quitApp)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, HealthBody) })
	static, _ := fs.Sub(assets, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))

	// The app listens on localhost with no login, so other websites open in
	// the same browser must not be able to drive it: reject cross-site form
	// posts, and reject requests addressed to any name but localhost (which
	// is how a DNS-rebinding page would reach us).
	return localOnly(http.NewCrossOriginProtection().Handler(mux))
}

func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---- dashboard ----

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	today := s.now()
	monday := weekStart(today)
	todayS := today.Format(dateFmt)

	tracks, err := s.store.Tracks()
	if s.fail(w, err) {
		return
	}
	goals, err := s.store.GoalsByStatus(store.GoalActive)
	if s.fail(w, err) {
		return
	}
	doing, err := s.store.ActivitiesByStatus(store.ActDoing)
	if s.fail(w, err) {
		return
	}
	overdue, err := s.store.ActivitiesOverdue(todayS)
	if s.fail(w, err) {
		return
	}
	week, err := s.store.ActivitiesBetween(monday.Format(dateFmt), monday.AddDate(0, 0, 6).Format(dateFmt))
	if s.fail(w, err) {
		return
	}
	// Every activity appears in exactly one list: in progress (whatever its
	// date), else today, else overdue, else later this week.
	var open []store.Activity
	for _, a := range overdue {
		if a.Status == store.ActPlanned {
			open = append(open, a)
		}
	}
	var logged, planned float64
	var todayActs, later []store.Activity
	for _, a := range week {
		logged += a.ActualHours
		planned += a.PlannedHours
		if a.Status != store.ActPlanned {
			continue
		}
		switch {
		case a.Date == todayS:
			todayActs = append(todayActs, a)
		case a.Date > todayS:
			later = append(later, a)
		}
	}
	s.render(w, r, "dashboard", "Today", "home", map[string]any{
		"HasTracks":   len(tracks) > 0,
		"Goals":       goals,
		"Doing":       doing,
		"TodayActs":   todayActs,
		"Overdue":     open,
		"Later":       later,
		"HasWork":     len(doing)+len(todayActs)+len(open)+len(later) > 0,
		"WeekLogged":  logged,
		"WeekPlanned": planned,
		"Today":       todayS,
		"TodayLong":   today.Format("Monday, January 2"),
	})
}

// ---- tracks ----

var colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func trackForm(r *http.Request) (name, color string, err error) {
	name = strings.TrimSpace(r.FormValue("name"))
	color = r.FormValue("color")
	if name == "" {
		return "", "", errors.New("a track needs a name")
	}
	if !colorRe.MatchString(color) {
		color = "#4f6bed"
	}
	return name, color, nil
}

func (s *Server) tracks(w http.ResponseWriter, r *http.Request) {
	tracks, err := s.store.Tracks()
	if s.fail(w, err) {
		return
	}
	s.render(w, r, "tracks", "Tracks", "tracks", map[string]any{"Tracks": tracks})
}

func (s *Server) trackCreate(w http.ResponseWriter, r *http.Request) {
	name, color, err := trackForm(r)
	if bad(w, err) {
		return
	}
	id, err := s.store.CreateTrack(name, color)
	if s.fail(w, err) {
		return
	}
	seeOther(w, r, fmt.Sprintf("/tracks/%d", id))
}

func (s *Server) track(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.Track(pathID(r))
	if s.fail(w, err) {
		return
	}
	goals, err := s.store.GoalsForTrack(t.ID)
	if s.fail(w, err) {
		return
	}
	var active, done []store.Goal
	for _, g := range goals {
		if g.Status == store.GoalDone {
			done = append(done, g)
		} else {
			active = append(active, g)
		}
	}
	s.render(w, r, "track", t.Name, "tracks", map[string]any{"Track": t, "Active": active, "Done": done})
}

func (s *Server) trackUpdate(w http.ResponseWriter, r *http.Request) {
	name, color, err := trackForm(r)
	if bad(w, err) {
		return
	}
	id := pathID(r)
	if s.fail(w, s.store.UpdateTrack(id, name, color)) {
		return
	}
	seeOther(w, r, fmt.Sprintf("/tracks/%d", id))
}

func (s *Server) trackDelete(w http.ResponseWriter, r *http.Request) {
	if s.fail(w, s.store.DeleteTrack(pathID(r))) {
		return
	}
	seeOther(w, r, "/tracks")
}

// ---- goals ----

func goalForm(r *http.Request) (store.GoalInput, error) {
	in := store.GoalInput{
		Title:       strings.TrimSpace(r.FormValue("title")),
		Description: strings.TrimSpace(r.FormValue("description")),
	}
	if in.Title == "" {
		return in, errors.New("a goal needs a title")
	}
	var err error
	if in.EstimateHours, err = hoursField(r, "estimate_hours"); err != nil {
		return in, err
	}
	in.TargetDate, err = dateField(r, "target_date")
	return in, err
}

func (s *Server) goalCreate(w http.ResponseWriter, r *http.Request) {
	in, err := goalForm(r)
	if bad(w, err) {
		return
	}
	trackID, _ := strconv.ParseInt(r.FormValue("track_id"), 10, 64)
	if _, err := s.store.Track(trackID); s.fail(w, err) {
		return
	}
	id, err := s.store.CreateGoal(trackID, in)
	if s.fail(w, err) {
		return
	}
	seeOther(w, r, fmt.Sprintf("/goals/%d", id))
}

func (s *Server) goal(w http.ResponseWriter, r *http.Request) {
	g, err := s.store.Goal(pathID(r))
	if s.fail(w, err) {
		return
	}
	acts, err := s.store.ActivitiesForGoal(g.ID)
	if s.fail(w, err) {
		return
	}
	s.render(w, r, "goal", g.Title, "tracks", map[string]any{
		"Goal": g, "Activities": acts,
		// Keep the add form open after adding, so several steps can be
		// entered in a row.
		"AddOpen": r.FormValue("add") != "",
	})
}

func (s *Server) goalUpdate(w http.ResponseWriter, r *http.Request) {
	in, err := goalForm(r)
	if bad(w, err) {
		return
	}
	id := pathID(r)
	if s.fail(w, s.store.UpdateGoal(id, in)) {
		return
	}
	seeOther(w, r, fmt.Sprintf("/goals/%d", id))
}

func (s *Server) goalStatus(w http.ResponseWriter, r *http.Request) {
	status := r.FormValue("status")
	if status != store.GoalActive && status != store.GoalDone {
		bad(w, errors.New("unknown goal status"))
		return
	}
	id := pathID(r)
	if s.fail(w, s.store.SetGoalStatus(id, status, s.now().Format(dateFmt))) {
		return
	}
	s.back(w, r, fmt.Sprintf("/goals/%d", id))
}

func (s *Server) goalDelete(w http.ResponseWriter, r *http.Request) {
	g, err := s.store.Goal(pathID(r))
	if s.fail(w, err) {
		return
	}
	if s.fail(w, s.store.DeleteGoal(g.ID)) {
		return
	}
	seeOther(w, r, fmt.Sprintf("/tracks/%d", g.TrackID))
}

// ---- activities ----

func validActStatus(st string) bool {
	return st == store.ActPlanned || st == store.ActDoing || st == store.ActDone
}

func (s *Server) activityForm(r *http.Request) (store.ActivityInput, error) {
	in := store.ActivityInput{
		Title:  strings.TrimSpace(r.FormValue("title")),
		Notes:  strings.TrimSpace(r.FormValue("notes")),
		Status: r.FormValue("status"),
	}
	if in.Title == "" {
		return in, errors.New("an activity needs a title")
	}
	if in.Status == "" {
		in.Status = store.ActPlanned
	}
	if !validActStatus(in.Status) {
		return in, errors.New("unknown activity status")
	}
	in.GoalID, _ = strconv.ParseInt(r.FormValue("goal_id"), 10, 64)
	if _, err := s.store.Goal(in.GoalID); err != nil {
		return in, errors.New("pick a goal for this activity")
	}
	var err error
	if in.PlannedHours, err = hoursField(r, "planned_hours"); err != nil {
		return in, err
	}
	if in.ActualHours, err = hoursField(r, "actual_hours"); err != nil {
		return in, err
	}
	in.Date, err = dateField(r, "date")
	return in, err
}

// renderActivityForm shows the add/edit form. The goal picker offers active
// goals, plus the activity's own goal even if that one is already completed.
func (s *Server) renderActivityForm(w http.ResponseWriter, r *http.Request, a store.Activity, isNew bool) {
	goals, err := s.store.GoalsByStatus(store.GoalActive)
	if s.fail(w, err) {
		return
	}
	found := false
	for _, g := range goals {
		found = found || g.ID == a.GoalID
	}
	if !found && a.GoalID != 0 {
		if g, err := s.store.Goal(a.GoalID); err == nil {
			goals = append(goals, g)
		}
	}
	title := "Edit activity"
	if isNew {
		title = "New activity"
	}
	s.render(w, r, "activity", title, "calendar", map[string]any{
		"A": a, "New": isNew, "Goals": goals, "Return": safeReturn(r.FormValue("return")),
	})
}

func (s *Server) activityNew(w http.ResponseWriter, r *http.Request) {
	a := store.Activity{Status: store.ActPlanned}
	a.Date, _ = dateField(r, "date")
	a.GoalID, _ = strconv.ParseInt(r.FormValue("goal"), 10, 64)
	s.renderActivityForm(w, r, a, true)
}

func (s *Server) activityCreate(w http.ResponseWriter, r *http.Request) {
	in, err := s.activityForm(r)
	if bad(w, err) {
		return
	}
	if _, err := s.store.CreateActivity(in); s.fail(w, err) {
		return
	}
	s.back(w, r, fmt.Sprintf("/goals/%d", in.GoalID))
}

func (s *Server) activityEdit(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.Activity(pathID(r))
	if s.fail(w, err) {
		return
	}
	s.renderActivityForm(w, r, a, false)
}

func (s *Server) activityUpdate(w http.ResponseWriter, r *http.Request) {
	in, err := s.activityForm(r)
	if bad(w, err) {
		return
	}
	if s.fail(w, s.store.UpdateActivity(pathID(r), in)) {
		return
	}
	s.back(w, r, fmt.Sprintf("/goals/%d", in.GoalID))
}

func (s *Server) activityStatus(w http.ResponseWriter, r *http.Request) {
	status := r.FormValue("status")
	if !validActStatus(status) {
		bad(w, errors.New("unknown activity status"))
		return
	}
	a, err := s.store.Activity(pathID(r))
	if s.fail(w, err) {
		return
	}
	var hrs *float64
	if status == store.ActDone && strings.TrimSpace(r.FormValue("hours")) != "" {
		h, err := hoursField(r, "hours")
		if bad(w, err) {
			return
		}
		hrs = &h
	}
	if s.fail(w, s.store.SetActivityStatus(a.ID, status, hrs)) {
		return
	}
	s.back(w, r, fmt.Sprintf("/goals/%d", a.GoalID))
}

// activityDate moves an activity to another day. A form on the calendar
// posts it with a "return" page and is sent back there; the drag and drop
// script posts it without one and gets a bare status. Either way the calendar
// is then shown with moved=<id> so it can say what happened.
func (s *Server) activityDate(w http.ResponseWriter, r *http.Request) {
	date, err := dateField(r, "date")
	if bad(w, err) {
		return
	}
	id := pathID(r)
	if s.fail(w, s.store.SetActivityDate(id, date)) {
		return
	}
	if ret := safeReturn(r.FormValue("return")); ret != "" {
		sep := "?"
		if strings.Contains(ret, "?") {
			sep = "&"
		}
		seeOther(w, r, ret+sep+"moved="+strconv.FormatInt(id, 10))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) activityDelete(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.Activity(pathID(r))
	if s.fail(w, err) {
		return
	}
	if s.fail(w, s.store.DeleteActivity(a.ID)) {
		return
	}
	s.back(w, r, fmt.Sprintf("/goals/%d", a.GoalID))
}

// ---- calendar ----

type calDay struct {
	Date       string
	Label      string
	Weekday    string // "Mon"
	InMonth    bool
	Today      bool
	Hours      float64 // planned hours that day
	Activities []calAct
}

// calAct is an activity on the calendar. Overdue is a fact about its date,
// separate from its status: work can be both started and late.
type calAct struct {
	store.Activity
	Overdue bool
}

func (s *Server) calendar(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	anchor := today
	if t, err := time.Parse(dateFmt, r.FormValue("date")); err == nil {
		anchor = t
	}
	view := r.FormValue("view")
	if view != "month" {
		view = "week"
	}

	var first, last, prev, next time.Time
	var heading string
	if view == "month" {
		monthStart := time.Date(anchor.Year(), anchor.Month(), 1, 0, 0, 0, 0, time.UTC)
		monthEnd := monthStart.AddDate(0, 1, -1)
		first = weekStart(monthStart)
		last = weekStart(monthEnd).AddDate(0, 0, 6)
		prev, next = monthStart.AddDate(0, -1, 0), monthStart.AddDate(0, 1, 0)
		heading = monthStart.Format("January 2006")
	} else {
		first = weekStart(anchor)
		last = first.AddDate(0, 0, 6)
		prev, next = first.AddDate(0, 0, -7), first.AddDate(0, 0, 7)
		heading = "Week of " + first.Format("January 2, 2006")
	}

	acts, err := s.store.ActivitiesBetween(first.Format(dateFmt), last.Format(dateFmt))
	if s.fail(w, err) {
		return
	}
	todayStr := today.Format(dateFmt)
	byDate := map[string][]calAct{}
	for _, a := range acts {
		byDate[a.Date] = append(byDate[a.Date], calAct{
			Activity: a,
			Overdue:  a.Status != store.ActDone && a.Date < todayStr,
		})
	}
	var weeks [][]calDay
	for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
		if d.Weekday() == time.Monday {
			weeks = append(weeks, nil)
		}
		ds := d.Format(dateFmt)
		day := calDay{
			Date:       ds,
			Label:      strconv.Itoa(d.Day()),
			Weekday:    d.Format("Mon"),
			InMonth:    view == "week" || d.Month() == anchor.Month(),
			Today:      d.Equal(today),
			Activities: byDate[ds],
		}
		if view == "week" || d.Day() == 1 {
			day.Label = d.Format("Jan 2")
		}
		for _, a := range day.Activities {
			day.Hours += a.PlannedHours
		}
		weeks[len(weeks)-1] = append(weeks[len(weeks)-1], day)
	}
	unscheduled, err := s.store.ActivitiesUnscheduled()
	if s.fail(w, err) {
		return
	}
	// Say what a move just did. The moved marker is left out of Path so the
	// forms on this page do not carry it forward.
	var notice string
	if id, err := strconv.ParseInt(r.FormValue("moved"), 10, 64); err == nil {
		if a, err := s.store.Activity(id); err == nil {
			if a.Date == "" {
				notice = fmt.Sprintf("“%s” is no longer on the calendar.", a.Title)
			} else {
				notice = fmt.Sprintf("“%s” is now on %s.", a.Title, fmtDate(a.Date, "Mon, Jan 2"))
			}
		}
	}
	s.render(w, r, "calendar", "Calendar", "calendar", map[string]any{
		"View": view, "Heading": heading, "Weeks": weeks, "Unscheduled": unscheduled,
		"Anchor": anchor.Format(dateFmt), "Prev": prev.Format(dateFmt), "Next": next.Format(dateFmt),
		"Notice": notice,
		"Path":   "/calendar?view=" + view + "&date=" + anchor.Format(dateFmt),
	})
}

// ---- report ----

func (s *Server) reportPDF(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.FormValue("days"))
	if days < 1 || days > 366 {
		days = 30
	}
	now := s.now()
	to := now.Format(dateFmt)
	from := now.AddDate(0, 0, -(days - 1)).Format(dateFmt)

	d := report.Data{Generated: now, Days: days, From: from, To: to}
	var err error
	if d.Student, err = s.store.Setting("student"); s.fail(w, err) {
		return
	}
	if d.TrackHours, err = s.store.HoursByTrack(from, to); s.fail(w, err) {
		return
	}
	if d.ActiveGoals, err = s.store.GoalsByStatus(store.GoalActive); s.fail(w, err) {
		return
	}
	if d.CompletedGoals, err = s.store.GoalsCompletedSince(from); s.fail(w, err) {
		return
	}
	if d.Doing, err = s.store.ActivitiesByStatus(store.ActDoing); s.fail(w, err) {
		return
	}
	period, err := s.store.ActivitiesBetween(from, to)
	if s.fail(w, err) {
		return
	}
	for _, a := range period {
		if a.Status == store.ActDone {
			d.Done = append(d.Done, a)
		}
	}
	coming, err := s.store.ActivitiesBetween(to, now.AddDate(0, 0, 7).Format(dateFmt))
	if s.fail(w, err) {
		return
	}
	for _, a := range coming {
		if a.Status == store.ActPlanned {
			d.Upcoming = append(d.Upcoming, a)
		}
	}

	var buf bytes.Buffer
	if s.fail(w, report.Write(&buf, d)) {
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="progress-report-`+to+`.pdf"`)
	w.Write(buf.Bytes())
}

// ---- settings ----

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "settings", "Settings", "settings", map[string]any{"DataDir": s.dataDir, "Saved": r.FormValue("saved") != ""})
}

func (s *Server) settingsSave(w http.ResponseWriter, r *http.Request) {
	if s.fail(w, s.store.SetSetting("student", strings.TrimSpace(r.FormValue("student")))) {
		return
	}
	seeOther(w, r, "/settings?saved=1")
}

func (s *Server) quitApp(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "quit", "Stopped", "", nil)
	go s.quit()
}

// ---- helpers ----

func (s *Server) render(w http.ResponseWriter, r *http.Request, page, title, nav string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	student, _ := s.store.Setting("student")
	data["Title"], data["Nav"], data["Student"] = title, nav, student
	if _, ok := data["Path"]; !ok {
		data["Path"] = r.URL.RequestURI()
	}
	var buf bytes.Buffer
	if err := s.pages[page].ExecuteTemplate(&buf, "layout", data); err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(buf.Bytes())
}

// fail writes an error response if err is non-nil and reports whether it did.
func (s *Server) fail(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, store.ErrNotFound):
		http.Error(w, "Not found. It may have been deleted.", http.StatusNotFound)
	default:
		log.Printf("error: %v", err)
		http.Error(w, "Something went wrong: "+err.Error(), http.StatusInternalServerError)
	}
	return true
}

// bad answers 400 for invalid form input.
func bad(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	http.Error(w, "Could not save: "+err.Error()+". Go back and try again.", http.StatusBadRequest)
	return true
}

func seeOther(w http.ResponseWriter, r *http.Request, to string) {
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// back redirects to the form's "return" page when it names a local path, so
// an action taken from the dashboard or calendar lands back there.
func (s *Server) back(w http.ResponseWriter, r *http.Request, fallback string) {
	if ret := safeReturn(r.FormValue("return")); ret != "" {
		fallback = ret
	}
	seeOther(w, r, fallback)
}

func safeReturn(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "\\\r\n") {
		return ""
	}
	return p
}

func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

func hoursField(r *http.Request, name string) (float64, error) {
	v := strings.TrimSpace(r.FormValue(name))
	if v == "" {
		return 0, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || f < 0 || f > 100000 {
		return 0, fmt.Errorf("%q is not a valid number of hours", v)
	}
	return f, nil
}

func dateField(r *http.Request, name string) (string, error) {
	v := strings.TrimSpace(r.FormValue(name))
	if v == "" {
		return "", nil
	}
	if _, err := time.Parse(dateFmt, v); err != nil {
		return "", fmt.Errorf("%q is not a valid date", v)
	}
	return v, nil
}

// weekStart returns the Monday of t's week.
func weekStart(t time.Time) time.Time {
	return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
}

func fmtHours(v float64) string {
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

func fmtDate(d, layout string) string {
	t, err := time.Parse(dateFmt, d)
	if err != nil {
		return ""
	}
	return t.Format(layout)
}
