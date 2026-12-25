# Runwhiz: Thought History and Engineering Log

This document is a reconstructed account of the reasoning, investigations, decisions, and fixes made while building Runwhiz. It is written as an engineering log so the path from the original request to the finished tool is easy to follow.

## 1. Understanding the request

The request was open-ended but had several concrete requirements:

- Build a command-line application in Go.
- Accept either a folder of GPX files or individual `.gpx` files.
- Work naturally with a folder such as `./runs`.
- Produce an interactive visualization.
- Show a command-line TUI graph of the runs across the year.
- Support multiple levels of granularity such as runs per week and per month.
- Display the amount run during the year so far, ideally as a static line.

The wording could mean that the TUI itself is the interactive visualization, or that a separate visualization should also be produced. I chose to satisfy both interpretations:

1. A full-screen interactive terminal UI built with Bubble Tea.
2. A generated standalone HTML dashboard with interactive charts and a route map.

The TUI is the default when the output is a terminal. The HTML dashboard is available through a `viz` subcommand and through the `e` key inside the TUI.

## 2. Exploring the workspace and the GPX data

The workspace already contained `./runs` with 155 GPX files. I inspected the structure before designing the parser.

Observations:

- Files are GPX version 1.0 with the standard `http://www.topografix.com/GPX/1/0` namespace.
- Each file has one or more `<trk>` elements.
- Each track has one or more `<trkseg>` segments. Files ranged from 1 to 28 segments.
- Track points contain latitude, longitude, elevation, time, and speed.
- Lap waypoints (`LAP001`, etc.) also exist, but the segment structure was more useful for calculating runs.
- All sample runs are in 2026.
- Track timestamps are UTC. Filenames are local Stockholm time (CET/CEST), which matches converting timestamps to the local time zone.
- The machine date was 2026-12-25, so the year-to-date cutoff was the end of December 25.
- The runs were all in the Stockholm area.

The most important early realization was that multiple track segments are not always continuous. Several files represented a whole session with breaks, or laps separated by pauses. Any metric calculated across segment boundaries would be wrong.

## 3. Toolchain and dependency decisions

The first build attempts exposed environment issues:

- Go was installed at `/usr/lib/go-1.22`, but `GOROOT` was pointing at a nonexistent `/home/shl.guest/go`. I used `GOROOT=/usr/lib/go-1.22` for all Go commands.
- `GOPROXY` and `GOSUMDB` were empty in the environment. I set them per command to `https://proxy.golang.org,direct` and `sum.golang.org`.
- The latest Bubble Tea required Go 1.24, while the available toolchain is Go 1.22.2. I pinned compatible versions:
  - `github.com/charmbracelet/bubbletea v1.2.4`
  - `github.com/charmbracelet/lipgloss v1.0.0`
- I used `github.com/mattn/go-isatty` to detect a non-interactive stdout and automatically print a single TUI frame instead of trying to start an interactive program.
- I used `github.com/charmbracelet/x/ansi` for ANSI-aware truncation in the TUI.

The HTML dashboard deliberately uses only generated HTML, embedded JSON, and two CDN scripts: Chart.js for charts and Leaflet for the map. That keeps the Go code and build free of frontend tooling while still producing a rich interactive page.

## 4. Package architecture

I split the implementation into small packages:

```text
main.go
internal/gpx       GPX XML parsing and tolerant timestamp parsing
internal/run       Run model, metrics, aggregation, formatting
internal/tui       Bubble Tea model and custom chart renderer
internal/htmlviz   Interactive HTML dashboard builder and template
```

The dependency direction is straightforward:

```text
main -> tui, htmlviz, run
tui -> htmlviz, run (for the in-TUI export key)
htmlviz -> run
run -> gpx
```

This keeps parsing, analysis, presentation, and CLI concerns separate.

### Run model

A `Run` stores:

- source file and display name
- start and end time
- distance in metres
- moving duration
- elapsed wall-clock duration
- smoothed elevation gain
- cleaned track points

The distinction between moving duration and elapsed duration became important after inspecting the data.

## 5. Metric decisions and data investigations

### Distance

A first quick Python calculation summed the haversine distance between every pair of points in document order. That produced about 1283.7 km. However, it included straight-line jumps between segments, which are often lap resets or pauses.

A segment-aware calculation produced about 1200.9 km. This was the correct approach:

- Accumulate distance only within a segment.
- Skip connections when the time gap is larger than 5 minutes.
- Skip connections that imply a speed greater than 30 m/s, to remove GPS teleports.

The final implementation reports 1,200.9 km for the sample data.

### Moving time versus elapsed time

Some files had a wall-clock span of over two hours but only about an hour of actual recording split across many segments. For example, a 12 km run could have a large break between segments.

Using elapsed time would have produced about 136 hours for the year. Summing time inside segments and ignoring pauses between segments produced about 111 hours. The latter is the more useful "time run" figure, so `Duration` is moving time and `Elapsed` is kept separately.

### Elevation

Raw elevation gain was clearly noisy. Summing every positive elevation difference produced about 58.6 km of climbing for the year, which is not credible for the sample routes.

The elevation values also showed long slow drifts in some files, reaching hundreds of metres in Stockholm. To reduce noise I implemented:

- A centered moving average over elevation values within each segment.
- A dynamic smoothing radius so very short segments are not completely flattened.
- A 5 metre hysteresis threshold, so small oscillations do not accumulate.

This reduced the total to about 25.7 km, which is still shaped by imperfect source data but is far more realistic. The code and documentation keep the figure as a best-effort derived metric rather than pretending the GPX altitude data is perfect.

### Formatting

I added consistent formatting helpers:

- Distances: `1,200.9 km`
- Durations: `111h 04m`
- Clock durations: `1:10:05`
- Pace: `5:33 /km`
- Elevation: `↑ 25,735 m`

Thousands separators are inserted manually because Go's standard formatting does not include them.

## 6. Aggregation design

The requested granularities translated into five modes:

- `run`: one bucket per activity
- `day`: one bucket per day
- `week`: Monday-based weeks with ISO week labels
- `month`: calendar months
- `year`: calendar years

For day, week, month, and year, the timeline is built across the entire selected year, including empty buckets. This makes gaps visible and preserves the shape of the year. The `run` granularity is built directly from the sorted run list.

The implementation supports `--all` for multiple years. When more than one year is included, labels gain a year suffix, and year buckets become meaningful.

Runs are associated with buckets using a moving cursor because both lists are sorted. This is simple and O(runs + buckets).

A `Summary` type aggregates distance, moving time, run count, elevation, and the longest run. `YearCutoff` defines "so far": the end of today for the current year, the full year for past years, and the start of the year for future years.

Metrics can be switched between distance, run count, moving duration, and elevation. This means "runs per week" can be shown literally, not only kilometre totals.

## 7. TUI design

I chose to write a custom chart renderer rather than add a charting library. This gave complete control over the terminal layout and avoided another dependency.

The TUI layout is:

1. Title and period.
2. A static year-to-date summary line: distance, run count, moving time, pace, elevation.
3. A cumulative-distance sparkline with a marker for today.
4. Granularity tabs and the current chart metric.
5. A vertical bar chart with adaptive bar widths / scrolling.
6. Selected bucket details.
7. A scrollable run list for the selected bucket.
8. A key hint footer.

Interaction:

- `left`/`right` or `h`/`l`: move one bucket.
- `[` / `]`: previous or next bucket containing runs.
- `g` / `G`: first or last active bucket.
- `up` / `down` or `j` / `k`: scroll the run list.
- `r`, `d`, `w`, `m`, `y` or `1`-`5`: switch granularity.
- `Tab` / `Shift+Tab`: cycle granularity.
- `M`: cycle chart metric.
- `e`: export the HTML dashboard.
- `?`: help.
- `q` / `esc`: quit.

The chart has to handle a wide range of bucket counts:

- 12 months.
- About 53 weeks.
- 365 days.
- 155 individual runs.

The renderer chooses bar widths based on available space, then scrolls a window when there are more buckets than columns. Selection stays visible and the window recenters around it.

The TUI also supports two non-interactive paths:

- `--print` renders one frame and exits.
- When stdout is not a TTY, it automatically chooses that path.

This was useful for smoke tests and also makes the tool usable in scripts or logs.

During implementation I fixed several layout details:

- The stats line can overflow on narrow terminals, so it becomes two lines below a width threshold.
- The run list rows available must be calculated from the actual layout, not guessed from a rough constant.
- Scrolling the run list must clamp to the last full window, not merely the last run, otherwise pressing down repeatedly shows only one run.
- Scroll indicators belong on the correct side of the chart baseline.

## 8. HTML dashboard design

The dashboard is a single generated HTML file. All run data, simplified routes, and bucket aggregations are embedded as JSON. Chart.js and Leaflet are loaded from CDNs.

The page contains:

- A header with the year and run count.
- Summary cards for distance, runs, time, elevation, longest run, and today.
- Granularity buttons: run, day, week, month, year.
- A metric selector: distance, runs, duration, elevation.
- An interactive bar chart where clicking a bar selects a bucket.
- A cumulative-distance line chart with a "today" marker.
- A dark OpenStreetMap/CARTO map.
- A filterable run table.
- A legend and map information line.

Interaction model:

- Click a bar to select a bucket.
- The run table updates to that bucket.
- The map highlights all runs in the bucket and zooms to their bounds.
- Click a run row to select a single run, highlight it in red, and zoom to its route.
- If a bucket contains exactly one run, that run is selected automatically.

Routes are simplified with Douglas-Peucker before embedding. The sample dashboard is about 526 KB, which is reasonable for a local interactive page. Simplification uses a 4.5 metre tolerance and caps each route at 300 points.

The template is embedded with `//go:embed`. The JSON is inserted as `template.JS`; JSON encoding escapes `<`, `>`, and `&`, so the data remains safe inside the script block.

I also reviewed and fixed several frontend details:

- Use the correct template name when executing the embedded file.
- Pass Leaflet polyline options as the second argument, not a third argument.
- Bring selected and bucket routes to the front in the right order so the selected run stays on top.
- Bring start/end markers to the front.
- Show run information when a single-run bucket is selected.
- Gracefully degrade when Chart.js or Leaflet is unavailable.

## 9. CLI design

The CLI is intentionally small and uses the standard library `flag` package.

Commands:

```bash
runwhiz [flags] [folder-or-gpx ...]
runwhiz viz [flags] [folder-or-gpx ...]
runwhiz stats [flags] [folder-or-gpx ...]
```

If no path is given:

1. Use `./runs` if it exists.
2. Otherwise use the current directory.

The default year is the current year. `--all` includes every year.

The TUI supports:

- `-year`
- `-all`
- `-gran`
- `-metric`
- `-print`
- `-width`
- `-height`

The `viz` command supports:

- `-o` (including `-` for stdout)
- `-year`
- `-all`
- `-title`
- `-open`

The `stats` command provides a plain-text summary for scripts.

Flags may appear before or after positional paths. The standard `flag` package stops at the first non-flag argument, so I wrote a small interspersed parser that repeatedly calls `Parse` on the remaining arguments and collects positionals in between.

## 10. Verification and tests

I added tests at the run analysis, TUI, and HTML layers.

The run package tests cover:

- Haversine distance.
- GPX loading with multiple segments.
- Moving duration versus elapsed duration.
- Elevation gain smoothing.
- Recursive folder loading and broken-file warnings.
- Year selection.
- Day, week, month, run, and leap-year bucket counts.
- Year-to-date cutoff summaries.
- Formatting helpers.
- Granularity and metric parsing.

The TUI tests cover:

- Rendering every granularity.
- Rendering every metric.
- Keyboard navigation.
- Help mode.
- Empty datasets.

The HTML tests cover:

- Dashboard building.
- Summary values.
- Bucket counts for each granularity.
- Route simplification.
- All-years mode.
- Output containing embedded data and run names.

Verification commands run successfully:

```bash
gofmt -l .
go vet ./...
go test ./...
go build ./...
```

I also:

- Checked the generated dashboard's inline JavaScript syntax with a JavaScript parser.
- Smoke-tested the interactive TUI through a pseudo-terminal and exited with `q`.
- Confirmed the non-TTY and `--print` rendering paths.
- Generated `runwhiz.html` from the sample data.

## 11. Final sample results

For the supplied `./runs` folder:

- Runs: 155
- Distance: 1,200.9 km
- Moving time: 111h 04m
- Average pace: 5:33 /km
- Elevation gain: 25,735 m
- Longest run: 21.2 km on July 29

## 12. Trade-offs and possible next steps

Trade-offs made:

- Elevation is derived from noisy GPX altitude; a DEM-based calculation would be more accurate but requires external data and a larger dependency.
- The HTML page depends on CDNs for Chart.js and Leaflet. All run data is embedded, and the page degrades if those libraries cannot load, but fully offline charts would require vendoring the libraries.
- The TUI chart is custom rather than using a chart library. This keeps dependencies small but means all layout and scrolling behavior is hand-authored.
- Run detection is file-based. If the same activity is exported twice, it will be counted twice.

Possible improvements:

- Add CSV/JSON export.
- Cache parsed runs between invocations.
- Add a configurable annual distance target and progress bar.
- Add a heatmap calendar view.
- Use a digital elevation model for elevation gain.
- Vendor the HTML dependencies for fully offline dashboards.
- Add a small `doctor`/`validate` command that reports corrupt GPX files and suspicious timestamps.

The end result is a single Go application that turns a folder of GPX files into both a terminal-first yearly running review and a polished interactive HTML dashboard.
