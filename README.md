# Student Tracker

A study planner for one self-directed student. It runs on the student's own
Mac or PC as a single program: start it and it opens in the browser. Nothing
leaves the computer.

## What it does

- **Tracks**: the subjects being studied (Math, Computer science, Japanese).
- **Goals**: what to achieve in a track, with an optional effort estimate in
  hours and a target date.
- **Activities**: the steps towards a goal. Each can have a date, planned
  hours, and the hours actually spent. Press **Start** when beginning one and
  **Done** (with the hours spent) when finished.
- **Calendar**: week and month views of the scheduled activities.
- **Dashboard**: what is in progress, what is overdue, what is left this week,
  and a progress bar for each current goal.
- **PDF report**: a status summary for a parent, covering the last 7, 30 or
  90 days.

Goal progress is hours logged against the estimate. A goal with no estimate
uses the share of its activities that are finished instead.

## Download

Get the latest version from the
[Releases page](https://github.com/tom-viviano/student-tracker/releases/latest).
No GitHub account is needed.

- **Windows**: download `student-tracker.exe`, put it somewhere handy (the
  Desktop is fine) and double-click it. The first time, Windows shows
  "Windows protected your PC": click **More info**, then **Run anyway**.
- **Mac**: download `Student-Tracker.dmg`, open it, and drag **Student
  Tracker** onto the **Applications** folder next to it. Then open it from
  Applications. The app is not signed with an Apple developer certificate, so
  the first time macOS refuses to open it: go to **System Settings > Privacy &
  Security**, scroll down, and click **Open Anyway**. After that it opens
  normally. It has no Dock icon; it just opens the browser page.

The app opens in your browser. To stop it, go to **Settings > Quit**.

## Running it from source

```
make run            # or: go run .
```

It listens on `http://127.0.0.1:8787` and opens the browser. Starting it a
second time just reopens the browser. To stop it, use **Settings > Quit**.

Flags: `-addr` (listen address), `-data` (data folder), `-no-browser`.

## Building for the student's computer

```
make dist
```

produces, in `dist/`:

- `student-tracker.exe` for Windows.
- `Student-Tracker.dmg` for Mac: a universal app (Apple silicon and Intel).
  This part needs to be built on a Mac. Set the version with
  `make dist VERSION=0.2.0`.

Neither is signed with a paid developer certificate, so both need the
first-launch approval described under Download.

## Where the data lives

One SQLite file, `tracker.db`, in the per-user config folder (the exact path
is shown on the Settings page):

- Mac: `~/Library/Application Support/student-tracker/`
- Windows: `%AppData%\student-tracker\`

Back up by quitting the app and copying that folder.

## Layout

```
main.go              flags, startup, browser launch, shutdown
detach_darwin.go     lets the Mac app be double-clicked again to reopen the page
packaging/mac        Info.plist and the script that builds the .dmg
internal/store       SQLite schema and queries
internal/web         HTTP handlers, HTML templates, CSS (embedded in the binary)
internal/report      PDF report
```

Requires Go 1.26 or newer. `make test` runs vet and the tests.

## Known limitation

The PDF uses the built-in Helvetica font, which covers Western European
characters only. Japanese (or other non-Latin) text in titles shows correctly
in the app but prints as dots in the PDF.
