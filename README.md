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
- **Mac**: download `student-tracker-mac-arm64` (Apple silicon) or
  `student-tracker-mac-intel`, then right-click it and choose **Open**.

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

produces, in `dist/`, one file each for Apple-silicon Mac, Intel Mac and
Windows. Copy the right one to the computer and double-click it. The builds
are not code-signed, so the first launch needs approval: on a Mac, right-click
the file and choose Open; on Windows, choose "More info" then "Run anyway".

## Where the data lives

One SQLite file, `tracker.db`, in the per-user config folder (the exact path
is shown on the Settings page):

- Mac: `~/Library/Application Support/student-tracker/`
- Windows: `%AppData%\student-tracker\`

Back up by quitting the app and copying that folder.

## Layout

```
main.go              flags, startup, browser launch, shutdown
internal/store       SQLite schema and queries
internal/web         HTTP handlers, HTML templates, CSS (embedded in the binary)
internal/report      PDF report
```

Requires Go 1.25 or newer. `make test` runs vet and the tests.

## Known limitation

The PDF uses the built-in Helvetica font, which covers Western European
characters only. Japanese (or other non-Latin) text in titles shows correctly
in the app but prints as dots in the PDF.
