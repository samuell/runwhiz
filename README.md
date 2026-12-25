# Runwhiz

Runwhiz is a small command-line tool in Go that turns a folder of running
track files into a yearly review. It reads GPX files, then shows your running
in the terminal or as an interactive HTML dashboard.

It gives you:

- An interactive terminal UI (TUI) with a bar chart over runs by day, week,
  month or year.
- A static year-to-date summary: distance, run count, moving time, average
  pace, elevation gain and longest run.
- A cumulative-distance sparkline with a marker for today.
- A standalone HTML dashboard with interactive charts, a route map and a
  filterable run table.

## Installation

Runwhiz requires Go 1.22 or newer.

Build directly with Go:

```bash
go build -o runwhiz .
```

This produces a single `runwhiz` binary. You can also use `go install .` if
your `GOBIN` is on your `PATH`.

### Building with Make

A `Makefile` is included with common targets:

```bash
make            # build for the host platform (same as `make build`)
make build      # build the host binary as ./runwhiz
make test       # run the tests
make vet        # run go vet
make fmt        # check formatting
make clean      # remove build artifacts
make help       # list targets and supported platforms
```

To cross-compile release binaries for Linux, macOS and Windows, run:

```bash
make dist
```

This builds statically linked binaries into `dist/`, one file per platform,
named like `runwhiz-<version>-<os>-<arch>` (with a `.exe` suffix on Windows):

| OS      | Architectures |
| ------- | ------------- |
| Linux   | `amd64`, `arm64` |
| macOS   | `amd64`, `arm64` (Apple Silicon) |
| Windows | `amd64`, `arm64` |

Individual platforms can be built on their own, for example:

```bash
make linux/arm64
make darwin/arm64
make windows/amd64
```

## Usage

```bash
runwhiz [flags] [folder-or-gpx ...]
runwhiz viz [flags] [folder-or-gpx ...]
runwhiz stats [flags] [folder-or-gpx ...]
```

With no path given, Runwhiz looks for a `./runs` folder and falls back to the
current directory. Both folders and individual files are accepted.

### Interactive terminal UI (default)

![Runwhiz TUI showing runs per day](screenshot.png)

```bash
runwhiz ./runs
runwhiz -year 2026 -gran week ./runs
runwhiz -all -metric elevation ./runs
```

TUI flags:

| Flag | Description |
| --- | --- |
| `-year YEAR` | Year to visualize (default: current year). |
| `-all` | Include runs from every year. |
| `-gran NAME` | Initial granularity: `run`, `day`, `week`, `month`, `year`. |
| `-metric NAME` | Initial metric: `distance`, `runs`, `duration`, `elevation`. |
| `-print` | Print one frame and exit (also used automatically when piped). |
| `-width N` | Width for `-print` (default 120). |
| `-height N` | Height for `-print` (default 38). |

Keys: `←`/`→` move, `[`/`]` jump to active buckets, `d`/`w`/`m`/`y`
granularity, `M` metric, `e` export dashboard, `?` help, `q` quit.

### HTML dashboard

```bash
runwhiz viz -o dashboard.html ./runs
runwhiz viz -open ./runs
```

`viz` flags:

| Flag | Description |
| --- | --- |
| `-o FILE` | Output file, or `-` for stdout (default `runwhiz.html`). |
| `-year YEAR` | Year to visualize (default: current year). |
| `-all` | Include runs from every year. |
| `-title TEXT` | Dashboard title. |
| `-open` | Open the result in a browser. |

### Plain-text summary

```bash
runwhiz stats ./runs
```

`stats` flags: `-year YEAR` and `-all`. Output is suitable for scripts.

## Development

```bash
gofmt -l .
go vet ./...
go test ./...
go build ./...
```

The same checks are available through `make fmt`, `make vet`, `make test` and
`make build`.

## License

MIT. See [LICENSE](LICENSE).
