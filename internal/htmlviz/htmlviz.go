// Package htmlviz renders a self-contained interactive dashboard. Charts and
// the map use two small libraries loaded from a CDN; all run data is embedded
// in the generated file.
package htmlviz

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"math"
	"os"
	"time"

	"runwhiz/internal/run"
)

//go:embed dashboard.html.tmpl
var templateFS embed.FS

var dashboardTemplate = template.Must(template.ParseFS(templateFS, "dashboard.html.tmpl"))

const dashboardName = "dashboard.html.tmpl"

// Options controls which runs are included and how the page is labelled.
type Options struct {
	Year     int
	AllYears bool
	Now      time.Time
	Title    string
}

// Page is the data passed to the HTML template.
type Page struct {
	Title     string
	YearLabel string
	Generated string
	Today     string
	Summary   SummaryJSON
	RunCount  int
	Data      template.JS
}

// Dashboard is the data consumed by the page's JavaScript.
type Dashboard struct {
	Title      string                  `json:"title"`
	YearLabel  string                  `json:"yearLabel"`
	Today      string                  `json:"today"`
	Runs       []RunJSON               `json:"runs"`
	Buckets    map[string][]BucketJSON `json:"buckets"`
	Cumulative []CumPoint              `json:"cumulative"`
	TodayIndex int                     `json:"todayIndex"`
}

// SummaryJSON holds preformatted summary values for the cards.
type SummaryJSON struct {
	Distance       float64 `json:"distance"`
	DistanceLabel  string  `json:"distanceLabel"`
	Runs           int     `json:"runs"`
	RunsLabel      string  `json:"runsLabel"`
	DurationLabel  string  `json:"durationLabel"`
	PaceLabel      string  `json:"paceLabel"`
	ElevationLabel string  `json:"elevationLabel"`
	LongestLabel   string  `json:"longestLabel"`
	LongestName    string  `json:"longestName"`
	AverageLabel   string  `json:"averageLabel"`
	Note           string  `json:"note"`
}

// RunJSON is a run with its route simplified for the map.
type RunJSON struct {
	ID            int          `json:"id"`
	Name          string       `json:"name"`
	Source        string       `json:"source"`
	Date          string       `json:"date"`
	DateLabel     string       `json:"dateLabel"`
	Weekday       string       `json:"weekday"`
	TimeLabel     string       `json:"timeLabel"`
	Distance      float64      `json:"distance"`
	Duration      int          `json:"duration"`
	DurationLabel string       `json:"durationLabel"`
	Pace          string       `json:"pace"`
	Elevation     float64      `json:"elevation"`
	Points        [][2]float64 `json:"points"`
}

// BucketJSON is one bar in the interactive chart.
type BucketJSON struct {
	Label         string  `json:"label"`
	Full          string  `json:"full"`
	Start         string  `json:"start"`
	Distance      float64 `json:"distance"`
	Count         int     `json:"count"`
	Duration      int     `json:"duration"`
	DurationLabel string  `json:"durationLabel"`
	Elevation     float64 `json:"elevation"`
	Runs          []int   `json:"runs"`
}

// CumPoint is one point on the cumulative distance line.
type CumPoint struct {
	Date string  `json:"date"`
	Km   float64 `json:"km"`
}

// Build creates the dashboard model.
func Build(allRuns []run.Run, opts Options) (Page, Dashboard, error) {
	if opts.Now.IsZero() {
		opts.Now = time.Now()
	}
	if opts.Year == 0 {
		opts.Year = opts.Now.Year()
	}
	if opts.Title == "" {
		if opts.AllYears {
			opts.Title = "All years in running"
		} else {
			opts.Title = fmt.Sprintf("%d in running", opts.Year)
		}
	}

	runs := run.SelectRuns(allRuns, opts.Year, opts.AllYears)
	cutoff := run.YearCutoff(opts.Year, opts.Now)
	if opts.AllYears {
		cutoff = time.Time{}
	}
	summary := run.Summarize(runs, cutoff)

	yearLabel := fmt.Sprintf("%d", opts.Year)
	if opts.AllYears {
		yearLabel = "All years"
	}

	summaryJSON := SummaryJSON{
		Distance:       round(summary.DistanceKm(), 1),
		DistanceLabel:  run.FormatKm(summary.DistanceM),
		Runs:           summary.Runs,
		RunsLabel:      fmt.Sprintf("%d", summary.Runs),
		DurationLabel:  run.FormatDuration(summary.Duration),
		PaceLabel:      run.FormatPace(summary.Pace()),
		ElevationLabel: run.FormatElevation(summary.ElevationGain),
		Note:           summaryNote(opts, cutoff, summary),
		AverageLabel:   "–",
		LongestLabel:   "–",
		LongestName:    "no runs yet",
	}
	if summary.Runs > 0 {
		summaryJSON.AverageLabel = run.FormatKmValue(summary.DistanceKm()/float64(summary.Runs)) + " km"
	}
	if summary.Longest != nil {
		summaryJSON.LongestLabel = run.FormatKm(summary.Longest.DistanceM)
		summaryJSON.LongestName = summary.Longest.Start.Format("Jan 02") + " · " + summary.Longest.Name
	}

	runJSON := make([]RunJSON, 0, len(runs))
	for i, r := range runs {
		runJSON = append(runJSON, RunJSON{
			ID:            i,
			Name:          r.Name,
			Source:        r.Source,
			Date:          r.Start.Format(time.RFC3339),
			DateLabel:     r.Start.Format("Jan 02"),
			Weekday:       r.Start.Format("Mon"),
			TimeLabel:     r.Start.Format("15:04"),
			Distance:      round(r.DistanceKm(), 2),
			Duration:      int(r.Duration / time.Second),
			DurationLabel: run.FormatClock(r.Duration),
			Pace:          run.FormatPace(r.Pace()),
			Elevation:     round(r.ElevationGain, 0),
			Points:        simplify(r.Points, 4.5, 300),
		})
	}

	buckets := make(map[string][]BucketJSON, len(run.AllGranularities()))
	for _, g := range run.AllGranularities() {
		bs := run.BuildBuckets(runs, g, opts.Year, opts.AllYears)
		out := make([]BucketJSON, 0, len(bs))
		for _, b := range bs {
			ids := append([]int(nil), b.Runs...)
			out = append(out, BucketJSON{
				Label:         b.Label,
				Full:          b.FullLabel,
				Start:         b.Start.Format(time.RFC3339),
				Distance:      round(b.DistanceKm(), 2),
				Count:         b.Count(),
				Duration:      int(b.Duration / time.Second),
				DurationLabel: run.FormatDuration(b.Duration),
				Elevation:     round(b.ElevationGain, 0),
				Runs:          ids,
			})
		}
		buckets[g.String()] = out
	}

	cumulative, todayIndex := cumulativePoints(runs, opts, cutoff)

	dash := Dashboard{
		Title:      opts.Title,
		YearLabel:  yearLabel,
		Today:      opts.Now.Format("Jan 02, 2006"),
		Runs:       runJSON,
		Buckets:    buckets,
		Cumulative: cumulative,
		TodayIndex: todayIndex,
	}

	data, err := json.Marshal(dash)
	if err != nil {
		return Page{}, Dashboard{}, err
	}

	page := Page{
		Title:     "Runwhiz · " + opts.Title,
		YearLabel: yearLabel,
		Generated: opts.Now.Format("Jan 02, 2006 15:04"),
		Today:     opts.Now.Format("Jan 02, 2006"),
		Summary:   summaryJSON,
		RunCount:  len(runJSON),
		Data:      template.JS(data),
	}
	return page, dash, nil
}

// Write builds the dashboard and writes it to w.
func Write(w io.Writer, allRuns []run.Run, opts Options) error {
	page, _, err := Build(allRuns, opts)
	if err != nil {
		return err
	}
	return dashboardTemplate.ExecuteTemplate(w, dashboardName, page)
}

// WriteFile builds and writes the dashboard to path.
func WriteFile(path string, allRuns []run.Run, opts Options) error {
	page, _, err := Build(allRuns, opts)
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return dashboardTemplate.ExecuteTemplate(f, dashboardName, page)
}

func summaryNote(opts Options, cutoff time.Time, s run.Summary) string {
	if opts.AllYears {
		return "all recorded runs"
	}
	if opts.Year == opts.Now.Year() {
		return "through " + opts.Now.Format("Jan 02")
	}
	if opts.Year < opts.Now.Year() {
		return "full year"
	}
	return "no runs yet"
}

func cumulativePoints(runs []run.Run, opts Options, cutoff time.Time) ([]CumPoint, int) {
	days := run.BuildBuckets(runs, run.ByDay, opts.Year, opts.AllYears)
	var pts []CumPoint
	var total float64
	todayIndex := -1
	for _, b := range days {
		if !cutoff.IsZero() && !b.Start.Before(cutoff) {
			break
		}
		total += b.DistanceKm()
		pts = append(pts, CumPoint{Date: b.Start.Format("2006-01-02"), Km: round(total, 2)})
		if b.Start.Year() == opts.Now.Year() && b.Start.YearDay() == opts.Now.YearDay() {
			todayIndex = len(pts) - 1
		}
	}
	// A year long daily series is fine, but a multi-year series can be
	// thinned for a smaller page and a smoother line.
	if len(pts) > 730 {
		step := int(math.Ceil(float64(len(pts)) / 600.0))
		oldLen := len(pts)
		thinned := make([]CumPoint, 0, oldLen/step+1)
		for i := 0; i < oldLen; i += step {
			thinned = append(thinned, pts[i])
		}
		if last := pts[oldLen-1]; len(thinned) == 0 || thinned[len(thinned)-1].Date != last.Date {
			thinned = append(thinned, last)
		}
		pts = thinned
		if todayIndex >= 0 {
			todayIndex = int(math.Round(float64(todayIndex) / float64(step)))
			if todayIndex >= len(pts) {
				todayIndex = len(pts) - 1
			}
		}
	}
	return pts, todayIndex
}

type xy struct{ x, y float64 }

func simplify(points []run.Point, tolerance float64, maxPoints int) [][2]float64 {
	if len(points) == 0 {
		return nil
	}
	if len(points) <= 2 {
		out := make([][2]float64, len(points))
		for i, p := range points {
			out[i] = [2]float64{round(p.Lat, 5), round(p.Lon, 5)}
		}
		return out
	}
	lat0 := points[0].Lat * math.Pi / 180
	projected := make([]xy, len(points))
	for i, p := range points {
		projected[i] = xy{
			x: p.Lon * math.Cos(lat0) * 111320,
			y: p.Lat * 110540,
		}
	}
	keep := rdp(projected, tolerance)
	if len(keep) > maxPoints {
		stride := int(math.Ceil(float64(len(keep)) / float64(maxPoints)))
		ds := make([]int, 0, maxPoints+1)
		for i := 0; i < len(keep); i += stride {
			ds = append(ds, keep[i])
		}
		if ds[len(ds)-1] != keep[len(keep)-1] {
			ds = append(ds, keep[len(keep)-1])
		}
		keep = ds
	}
	out := make([][2]float64, 0, len(keep))
	for _, idx := range keep {
		p := points[idx]
		out = append(out, [2]float64{round(p.Lat, 5), round(p.Lon, 5)})
	}
	return out
}

func rdp(points []xy, epsilon float64) []int {
	n := len(points)
	keep := make([]bool, n)
	keep[0] = true
	keep[n-1] = true
	stack := [][2]int{{0, n - 1}}
	eps2 := epsilon * epsilon
	for len(stack) > 0 {
		seg := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		first, last := seg[0], seg[1]
		maxDist := 0.0
		index := -1
		for i := first + 1; i < last; i++ {
			d := pointSegmentDistanceSq(points[i], points[first], points[last])
			if d > maxDist {
				maxDist = d
				index = i
			}
		}
		if index >= 0 && maxDist > eps2 {
			keep[index] = true
			stack = append(stack, [2]int{first, index}, [2]int{index, last})
		}
	}
	var out []int
	for i, k := range keep {
		if k {
			out = append(out, i)
		}
	}
	return out
}

func pointSegmentDistanceSq(p, a, b xy) float64 {
	dx := b.x - a.x
	dy := b.y - a.y
	if dx == 0 && dy == 0 {
		return (p.x-a.x)*(p.x-a.x) + (p.y-a.y)*(p.y-a.y)
	}
	t := ((p.x-a.x)*dx + (p.y-a.y)*dy) / (dx*dx + dy*dy)
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	px := a.x + t*dx
	py := a.y + t*dy
	return (p.x-px)*(p.x-px) + (p.y-py)*(p.y-py)
}

func round(v float64, decimals int) float64 {
	pow := math.Pow(10, float64(decimals))
	return math.Round(v*pow) / pow
}
