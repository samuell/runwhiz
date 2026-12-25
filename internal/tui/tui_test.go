package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"runwhiz/internal/run"
)

func testRun(month time.Month, day int, km float64, minutes int) run.Run {
	start := time.Date(2026, month, day, 8, 0, 0, 0, time.Local)
	dur := time.Duration(minutes) * time.Minute
	return run.Run{
		Source:        "test.gpx",
		Name:          "test run",
		Start:         start,
		End:           start.Add(dur),
		DistanceM:     km * 1000,
		Duration:      dur,
		Elapsed:       dur,
		ElevationGain: 100,
	}
}

func testRuns() []run.Run {
	return []run.Run{
		testRun(time.January, 2, 10, 55),
		testRun(time.March, 10, 6, 35),
		testRun(time.June, 18, 12, 70),
		testRun(time.August, 3, 8, 45),
		testRun(time.December, 24, 12.2, 71),
	}
}

func TestRenderAllGranularities(t *testing.T) {
	now := time.Date(2026, time.December, 25, 12, 0, 0, 0, time.Local)
	for _, g := range run.AllGranularities() {
		m := New(testRuns(), Options{
			Year:        2026,
			Granularity: g,
			Metric:      run.MetricDistance,
			Now:         now,
		})
		out := m.Render(120, 40)
		if !strings.Contains(out, "RUNWHIZ") {
			t.Errorf("%s: frame is missing the title", g)
		}
		if !strings.Contains(out, "Year to date") {
			t.Errorf("%s: frame is missing the year summary", g)
		}
		if strings.Contains(out, "\x00") {
			t.Errorf("%s: frame contains a NUL byte", g)
		}
	}
}

func TestRenderMetrics(t *testing.T) {
	now := time.Date(2026, time.December, 25, 12, 0, 0, 0, time.Local)
	for _, metric := range run.AllMetrics() {
		m := New(testRuns(), Options{
			Year:        2026,
			Granularity: run.ByMonth,
			Metric:      metric,
			Now:         now,
		})
		out := m.Render(100, 32)
		if !strings.Contains(out, metric.Title()) {
			t.Errorf("%s: frame is missing the metric name", metric)
		}
	}
}

func TestKeyNavigation(t *testing.T) {
	now := time.Date(2026, time.December, 25, 12, 0, 0, 0, time.Local)
	m := New(testRuns(), Options{
		Year:        2026,
		Granularity: run.ByMonth,
		Metric:      run.MetricDistance,
		Now:         now,
	})

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	m = updated.(Model)
	if m.gran != run.ByDay {
		t.Fatalf("granularity = %v, want day", m.gran)
	}
	if m.sel < 0 || m.sel >= len(m.buckets) {
		t.Fatalf("selection out of range: %d / %d", m.sel, len(m.buckets))
	}

	before := m.sel
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = updated.(Model)
	if m.sel >= before {
		t.Fatalf("left did not move selection: %d -> %d", before, m.sel)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("M")})
	m = updated.(Model)
	if m.metric != run.MetricRuns {
		t.Fatalf("metric = %v, want runs", m.metric)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	m = updated.(Model)
	if !m.help {
		t.Fatal("help should be open")
	}
	if out := m.Render(100, 32); !strings.Contains(out, "keyboard help") {
		t.Fatal("help frame is missing its heading")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.help {
		t.Fatal("help should close on escape")
	}
}

func TestEmptyRuns(t *testing.T) {
	now := time.Date(2026, time.December, 25, 12, 0, 0, 0, time.Local)
	for _, g := range run.AllGranularities() {
		m := New(nil, Options{Year: 2026, Granularity: g, Now: now})
		out := m.Render(90, 30)
		if out == "" {
			t.Fatalf("%s: empty frame", g)
		}
		if !strings.Contains(out, "RUNWHIZ") {
			t.Fatalf("%s: missing title", g)
		}
	}
}
