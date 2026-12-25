package run

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const sampleGPX = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.0" xmlns="http://www.topografix.com/GPX/1/0">
  <trk><trkseg>
    <trkpt lat="0" lon="0"><ele>10</ele><time>2026-01-01T12:00:00Z</time></trkpt>
    <trkpt lat="0" lon="0.001"><ele>10.2</ele><time>2026-01-01T12:01:00Z</time></trkpt>
    <trkpt lat="0" lon="0.002"><ele>9.9</ele><time>2026-01-01T12:02:00Z</time></trkpt>
  </trkseg></trk>
  <trk><trkseg>
    <trkpt lat="0.01" lon="0.01"><ele>50</ele><time>2026-01-01T12:12:00Z</time></trkpt>
    <trkpt lat="0.01" lon="0.011"><ele>60</ele><time>2026-01-01T12:13:00Z</time></trkpt>
  </trkseg></trk>
</gpx>`

func TestHaversine(t *testing.T) {
	d := Haversine(0, 0, 0, 1)
	if d < 111000 || d > 111400 {
		t.Fatalf("one degree at the equator = %.1f m, want ~111,195", d)
	}
}

func TestLoadFileMetrics(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.gpx")
	if err := os.WriteFile(path, []byte(sampleGPX), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := loadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	wantDistance := Haversine(0, 0, 0, 0.001) +
		Haversine(0, 0.001, 0, 0.002) +
		Haversine(0.01, 0.01, 0.01, 0.011)
	if diff := r.DistanceM - wantDistance; diff > 0.01 || diff < -0.01 {
		t.Fatalf("distance = %.3f m, want %.3f", r.DistanceM, wantDistance)
	}
	if r.Duration != 180*time.Second {
		t.Fatalf("moving duration = %v, want 3m (gaps between segments excluded)", r.Duration)
	}
	if r.Elapsed != 13*time.Minute {
		t.Fatalf("elapsed = %v, want 13m", r.Elapsed)
	}
	if r.ElevationGain < 9.9 || r.ElevationGain > 10.1 {
		t.Fatalf("elevation gain = %.2f, want ~10", r.ElevationGain)
	}
	if r.Name != "sample" {
		t.Fatalf("name = %q, want sample", r.Name)
	}
}

func TestLoadPaths(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.gpx"), []byte(sampleGPX), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.gpx"), []byte(strings.ReplaceAll(sampleGPX, "2026-01-01", "2026-02-01")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.gpx"), []byte("<gpx><trk>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("ignore me"), 0o644); err != nil {
		t.Fatal(err)
	}

	runs, issues, err := LoadPaths([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("loaded %d runs, want 2", len(runs))
	}
	if len(issues) != 1 {
		t.Fatalf("got %d issues, want 1", len(issues))
	}
	if !runs[0].Start.Before(runs[1].Start) {
		t.Fatal("runs are not sorted by start time")
	}
}

func makeRun(t *testing.T, year int, month time.Month, day int, km float64, dur time.Duration) Run {
	t.Helper()
	start := time.Date(year, month, day, 8, 0, 0, 0, time.Local)
	return Run{
		Source:    "test.gpx",
		Name:      "test run",
		Start:     start,
		End:       start.Add(dur),
		Duration:  dur,
		Elapsed:   dur,
		DistanceM: km * 1000,
	}
}

func TestSelectAndBucket(t *testing.T) {
	runs := []Run{
		makeRun(t, 2026, time.January, 5, 10, time.Hour),
		makeRun(t, 2026, time.January, 20, 5, 30*time.Minute),
		makeRun(t, 2026, time.March, 10, 8, 45*time.Minute),
		makeRun(t, 2025, time.December, 31, 7, 40*time.Minute),
	}
	selected := SelectRuns(runs, 2026, false)
	if len(selected) != 3 {
		t.Fatalf("selected %d runs, want 3", len(selected))
	}

	months := BuildBuckets(selected, ByMonth, 2026, false)
	if len(months) != 12 {
		t.Fatalf("got %d month buckets, want 12", len(months))
	}
	if months[0].Count() != 2 || months[0].DistanceKm() != 15 {
		t.Fatalf("January bucket = %d runs / %.1f km, want 2 / 15", months[0].Count(), months[0].DistanceKm())
	}
	if months[2].Count() != 1 || months[2].DistanceKm() != 8 {
		t.Fatalf("March bucket = %d runs / %.1f km, want 1 / 8", months[2].Count(), months[2].DistanceKm())
	}
	if months[1].Count() != 0 {
		t.Fatal("February should be empty")
	}

	weeks := BuildBuckets(selected, ByWeek, 2026, false)
	if len(weeks) != 53 {
		t.Fatalf("got %d week buckets, want 53", len(weeks))
	}
	days := BuildBuckets(selected, ByDay, 2026, false)
	if len(days) != 365 {
		t.Fatalf("got %d day buckets, want 365", len(days))
	}
	byRun := BuildBuckets(selected, ByRun, 2026, false)
	if len(byRun) != 3 {
		t.Fatalf("got %d run buckets, want 3", len(byRun))
	}

	// A leap year should produce 366 daily buckets.
	leap := []Run{makeRun(t, 2028, time.February, 1, 5, 30*time.Minute)}
	if got := len(BuildBuckets(leap, ByDay, 2028, false)); got != 366 {
		t.Fatalf("2028 has %d day buckets, want 366", got)
	}
}

func TestSummaryCutoff(t *testing.T) {
	runs := []Run{
		makeRun(t, 2026, time.January, 5, 10, time.Hour),
		makeRun(t, 2026, time.January, 20, 5, 30*time.Minute),
		makeRun(t, 2026, time.March, 10, 8, 45*time.Minute),
	}
	now := time.Date(2026, time.January, 9, 12, 0, 0, 0, time.Local)
	s := Summarize(runs, YearCutoff(2026, now))
	if s.Runs != 1 || s.DistanceKm() != 10 {
		t.Fatalf("summary before Jan 20 = %d runs / %.1f km, want 1 / 10", s.Runs, s.DistanceKm())
	}

	s = Summarize(runs, YearCutoff(2026, time.Date(2026, time.December, 1, 0, 0, 0, 0, time.Local)))
	if s.Runs != 3 {
		t.Fatalf("full-year summary = %d runs, want 3", s.Runs)
	}
	// 135 minutes over 23 km, rounded to the nearest second.
	if got := s.Pace().Round(time.Second); got != 352*time.Second {
		t.Fatalf("pace = %v, want 5:52 /km", got)
	}
}

func TestFormatting(t *testing.T) {
	cases := map[string]string{
		FormatKm(1200900): "1,200.9 km",
		FormatDuration(111*time.Hour + 4*time.Minute): "111h 04m",
		FormatPace(333 * time.Second):                 "5:33 /km",
		FormatElevation(25735):                        "↑ 25,735 m",
	}
	for got, want := range cases {
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if got := FormatClock(70*time.Minute + 5*time.Second); got != "1:10:05" {
		t.Fatalf("clock = %q, want 1:10:05", got)
	}
}

func TestParseGranularityAndMetric(t *testing.T) {
	for _, s := range []string{"run", "day", "week", "month", "year"} {
		if _, err := ParseGranularity(s); err != nil {
			t.Errorf("ParseGranularity(%q): %v", s, err)
		}
	}
	if _, err := ParseGranularity("fortnight"); err == nil {
		t.Error("expected an error for an unknown granularity")
	}
	for _, s := range []string{"distance", "runs", "duration", "elevation"} {
		if _, err := ParseMetric(s); err != nil {
			t.Errorf("ParseMetric(%q): %v", s, err)
		}
	}
	if _, err := ParseMetric("vibes"); err == nil {
		t.Error("expected an error for an unknown metric")
	}
}
