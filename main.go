package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"

	"runwhiz/internal/htmlviz"
	"runwhiz/internal/run"
	"runwhiz/internal/tui"
)

const version = "0.1.0"

func main() {
	if err := runApp(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "runwhiz:", err)
		os.Exit(1)
	}
}

func runApp(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "viz", "html":
			return runViz(args[1:])
		case "stats", "summary":
			return runStats(args[1:])
		case "version", "-version", "--version":
			fmt.Printf("runwhiz %s\n", version)
			return nil
		case "help", "-help", "--help", "-h":
			printUsage(os.Stdout)
			return nil
		}
	}
	return runTUI(args)
}

func runTUI(args []string) error {
	fs := flag.NewFlagSet("runwhiz", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	now := time.Now()
	year := fs.Int("year", now.Year(), "year to visualize")
	all := fs.Bool("all", false, "include runs from every year")
	gran := fs.String("gran", "month", "initial granularity: run, day, week, month or year")
	metric := fs.String("metric", "distance", "initial chart metric: distance, runs, duration or elevation")
	print := fs.Bool("print", false, "render one frame to stdout and exit")
	width := fs.Int("width", 120, "width used by -print")
	height := fs.Int("height", 38, "height used by -print")
	help := fs.Bool("help", false, "show help")

	paths, err := parseInterspersed(fs, args)
	if err != nil {
		if err == flag.ErrHelp {
			printUsage(os.Stdout)
			return nil
		}
		return err
	}
	if *help {
		printUsage(os.Stdout)
		return nil
	}
	if *year == 0 {
		*year = now.Year()
	}
	g, err := run.ParseGranularity(*gran)
	if err != nil {
		return err
	}
	m, err := run.ParseMetric(*metric)
	if err != nil {
		return err
	}

	runs, err := load(resolvePaths(paths))
	if err != nil {
		return err
	}

	model := tui.New(runs, tui.Options{
		Year:        *year,
		AllYears:    *all,
		Granularity: g,
		Metric:      m,
		Now:         now,
	})

	if *print || !isatty.IsTerminal(os.Stdout.Fd()) {
		w, h := *width, *height
		if w < 40 {
			w = 40
		}
		if h < 16 {
			h = 16
		}
		fmt.Println(model.Render(w, h))
		return nil
	}

	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		return err
	}
	return nil
}

func runViz(args []string) error {
	fs := flag.NewFlagSet("runwhiz viz", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	now := time.Now()
	year := fs.Int("year", now.Year(), "year to visualize")
	all := fs.Bool("all", false, "include runs from every year")
	out := fs.String("o", "runwhiz.html", "output HTML file (use - for stdout)")
	title := fs.String("title", "", "dashboard title")
	open := fs.Bool("open", false, "open the dashboard in a browser after writing")
	help := fs.Bool("help", false, "show help")

	paths, err := parseInterspersed(fs, args)
	if err != nil {
		if err == flag.ErrHelp {
			printVizUsage(os.Stdout)
			return nil
		}
		return err
	}
	if *help {
		printVizUsage(os.Stdout)
		return nil
	}
	if *year == 0 {
		*year = now.Year()
	}

	runs, err := load(resolvePaths(paths))
	if err != nil {
		return err
	}
	opts := htmlviz.Options{
		Year:     *year,
		AllYears: *all,
		Now:      now,
		Title:    *title,
	}
	if *out == "-" {
		return htmlviz.Write(os.Stdout, runs, opts)
	}
	if err := htmlviz.WriteFile(*out, runs, opts); err != nil {
		return err
	}
	fmt.Printf("wrote %s\n", *out)
	if *open {
		if err := openBrowser(*out); err != nil {
			return fmt.Errorf("dashboard written, but could not open browser: %w", err)
		}
	}
	return nil
}

func runStats(args []string) error {
	fs := flag.NewFlagSet("runwhiz stats", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	now := time.Now()
	year := fs.Int("year", now.Year(), "year to summarize")
	all := fs.Bool("all", false, "include runs from every year")
	help := fs.Bool("help", false, "show help")

	paths, err := parseInterspersed(fs, args)
	if err != nil {
		if err == flag.ErrHelp {
			printStatsUsage(os.Stdout)
			return nil
		}
		return err
	}
	if *help {
		printStatsUsage(os.Stdout)
		return nil
	}
	if *year == 0 {
		*year = now.Year()
	}

	runs, err := load(resolvePaths(paths))
	if err != nil {
		return err
	}
	selected := run.SelectRuns(runs, *year, *all)
	cutoff := run.YearCutoff(*year, now)
	if *all {
		cutoff = time.Time{}
	}
	s := run.Summarize(selected, cutoff)

	period := fmt.Sprintf("%d", *year)
	if *all {
		period = "All years"
	}
	note := "full year"
	if *all {
		note = "all recorded runs"
	} else if *year == now.Year() {
		note = "through " + now.Format("Jan 02")
	}
	fmt.Printf("%s in running · %s\n\n", period, note)
	fmt.Printf("  Distance   %s\n", run.FormatKm(s.DistanceM))
	fmt.Printf("  Runs       %d\n", s.Runs)
	fmt.Printf("  Moving     %s\n", run.FormatDuration(s.Duration))
	fmt.Printf("  Avg pace   %s\n", run.FormatPace(s.Pace()))
	fmt.Printf("  Elevation  %s\n", run.FormatElevation(s.ElevationGain))
	if s.Longest != nil {
		fmt.Printf("  Longest    %s on %s · %s\n", run.FormatKm(s.Longest.DistanceM),
			s.Longest.Start.Format("Jan 02"), s.Longest.Name)
	}
	return nil
}

func load(paths []string) ([]run.Run, error) {
	runs, issues, err := run.LoadPaths(paths)
	if err != nil {
		return nil, err
	}
	for _, issue := range issues {
		fmt.Fprintf(os.Stderr, "runwhiz: warning: %v\n", issue)
	}
	if len(runs) == 0 {
		return nil, fmt.Errorf("no usable runs found")
	}
	return runs, nil
}

func resolvePaths(paths []string) []string {
	if len(paths) > 0 {
		return paths
	}
	if info, err := os.Stat("runs"); err == nil && info.IsDir() {
		return []string{"runs"}
	}
	return []string{"."}
}

// parseInterspersed parses flags that may appear before or after positional
// arguments. The standard flag package stops at the first non-flag argument;
// calling Parse again with the remaining arguments lets us keep both styles.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
	return positional, nil
}

func openBrowser(path string) error {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `Runwhiz %s — a year of running, in your terminal.

Usage:
  runwhiz [flags] [folder-or-gpx ...]
  runwhiz viz [flags] [folder-or-gpx ...]
  runwhiz stats [flags] [folder-or-gpx ...]

With no path, Runwhiz looks for ./runs and falls back to the current folder.

TUI flags:
  -year YEAR      year to visualize (default: current year)
  -all            include runs from every year
  -gran NAME      initial granularity: run, day, week, month, year (default month)
  -metric NAME    initial metric: distance, runs, duration, elevation
  -print          print one frame and exit (also used automatically when piped)
  -width N        width for -print (default 120)
  -height N       height for -print (default 38)

Examples:
  runwhiz ./runs
  runwhiz -gran week ./runs/2026-*.gpx
  runwhiz -year 2026 -gran month -print > runs.txt
  runwhiz viz -o dashboard.html ./runs
  runwhiz stats ./runs

Keys:
  ←/→ move  [/] active  d/w/m/y granularity  M metric  e export  ? help  q quit
`, version)
}

func printVizUsage(w io.Writer) {
	fmt.Fprintf(w, `Usage: runwhiz viz [flags] [folder-or-gpx ...]

Writes an interactive HTML dashboard with a bar chart, cumulative distance
line, route map, and filterable run table.

Flags:
  -o FILE         output file, or - for stdout (default runwhiz.html)
  -year YEAR      year to visualize (default: current year)
  -all            include runs from every year
  -title TEXT     dashboard title
  -open           open the result in a browser
`)
}

func printStatsUsage(w io.Writer) {
	fmt.Fprintf(w, `Usage: runwhiz stats [flags] [folder-or-gpx ...]

Prints a plain-text summary suitable for scripts.

Flags:
  -year YEAR      year to summarize (default: current year)
  -all            include runs from every year
`)
}
