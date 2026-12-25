package htmlviz

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"runwhiz/internal/run"
)

func testRuns() []run.Run {
	start := time.Date(2026, time.January, 2, 8, 0, 0, 0, time.Local)
	return []run.Run{
		{
			Source:        "a.gpx",
			Name:          "morning loop",
			Start:         start,
			End:           start.Add(55 * time.Minute),
			DistanceM:     10000,
			Duration:      55 * time.Minute,
			Elapsed:       55 * time.Minute,
			ElevationGain: 120,
			Points: []run.Point{
				{Lat: 59.25, Lon: 18.0, Ele: 10, HasEle: true, Time: start},
				{Lat: 59.26, Lon: 18.01, Ele: 20, HasEle: true, Time: start.Add(10 * time.Minute)},
				{Lat: 59.27, Lon: 18.02, Ele: 15, HasEle: true, Time: start.Add(20 * time.Minute)},
			},
		},
		{
			Source:        "b.gpx",
			Name:          "long run",
			Start:         start.AddDate(0, 6, 0),
			End:           start.AddDate(0, 6, 0).Add(2 * time.Hour),
			DistanceM:     21000,
			Duration:      2 * time.Hour,
			Elapsed:       2 * time.Hour,
			ElevationGain: 400,
			Points: []run.Point{
				{Lat: 59.25, Lon: 18.0, Time: start.AddDate(0, 6, 0)},
				{Lat: 59.30, Lon: 18.05, Time: start.AddDate(0, 6, 0).Add(time.Hour)},
			},
		},
	}
}

func TestBuildAndWrite(t *testing.T) {
	now := time.Date(2026, time.December, 25, 12, 0, 0, 0, time.Local)
	opts := Options{Year: 2026, Now: now}
	page, dash, err := Build(testRuns(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if page.Summary.Runs != 2 {
		t.Fatalf("summary runs = %d, want 2", page.Summary.Runs)
	}
	if page.Summary.Distance != 31 {
		t.Fatalf("summary distance = %v, want 31", page.Summary.Distance)
	}
	if len(dash.Runs) != 2 {
		t.Fatalf("dashboard has %d runs, want 2", len(dash.Runs))
	}
	if got := len(dash.Buckets["month"]); got != 12 {
		t.Fatalf("month buckets = %d, want 12", got)
	}
	if got := len(dash.Buckets["week"]); got != 53 {
		t.Fatalf("week buckets = %d, want 53", got)
	}
	if got := len(dash.Buckets["run"]); got != 2 {
		t.Fatalf("run buckets = %d, want 2", got)
	}
	if len(dash.Runs[1].Points) != 2 {
		t.Fatalf("route simplification dropped an endpoint: %d points", len(dash.Runs[1].Points))
	}

	var buf bytes.Buffer
	if err := Write(&buf, testRuns(), opts); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if !strings.Contains(html, "const DATA =") {
		t.Fatal("output is missing embedded dashboard data")
	}
	if !strings.Contains(html, "Runwhiz") {
		t.Fatal("output is missing the page heading")
	}
	if !strings.Contains(html, "morning loop") {
		t.Fatal("output is missing run names")
	}
}

func TestBuildAllYears(t *testing.T) {
	now := time.Date(2026, time.December, 25, 12, 0, 0, 0, time.Local)
	page, dash, err := Build(testRuns(), Options{AllYears: true, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if page.YearLabel != "All years" {
		t.Fatalf("year label = %q", page.YearLabel)
	}
	if len(dash.Buckets["year"]) != 1 {
		t.Fatalf("year buckets = %d, want 1", len(dash.Buckets["year"]))
	}
}

func TestSimplify(t *testing.T) {
	pts := []run.Point{
		{Lat: 0, Lon: 0},
		{Lat: 0, Lon: 0.001},
		{Lat: 0, Lon: 0.002},
		{Lat: 0, Lon: 0.003},
	}
	got := simplify(pts, 1, 100)
	if len(got) != 2 {
		t.Fatalf("straight line simplified to %d points, want 2", len(got))
	}
	if got[0] != [2]float64{0, 0} || got[len(got)-1] != [2]float64{0, 0.003} {
		t.Fatalf("simplified endpoints = %v", got)
	}
}
