package run

import (
	"fmt"
	"sort"
	"time"
)

// Granularity controls how runs are grouped on the timeline.
type Granularity int

const (
	ByRun Granularity = iota
	ByDay
	ByWeek
	ByMonth
	ByYear
)

var granularities = []Granularity{ByRun, ByDay, ByWeek, ByMonth, ByYear}

// AllGranularities returns the supported granularities in display order.
func AllGranularities() []Granularity { return granularities }

func (g Granularity) String() string {
	switch g {
	case ByRun:
		return "run"
	case ByDay:
		return "day"
	case ByWeek:
		return "week"
	case ByMonth:
		return "month"
	case ByYear:
		return "year"
	default:
		return "unknown"
	}
}

// Title returns a capitalized name for the granularity.
func (g Granularity) Title() string {
	switch g {
	case ByRun:
		return "Run"
	case ByDay:
		return "Day"
	case ByWeek:
		return "Week"
	case ByMonth:
		return "Month"
	case ByYear:
		return "Year"
	default:
		return "Unknown"
	}
}

// Key returns the single-letter shortcut for a granularity.
func (g Granularity) Key() string {
	switch g {
	case ByRun:
		return "r"
	case ByDay:
		return "d"
	case ByWeek:
		return "w"
	case ByMonth:
		return "m"
	case ByYear:
		return "y"
	default:
		return ""
	}
}

// ParseGranularity parses a granularity name.
func ParseGranularity(s string) (Granularity, error) {
	switch s {
	case "run", "runs", "r":
		return ByRun, nil
	case "day", "daily", "d":
		return ByDay, nil
	case "week", "weekly", "w":
		return ByWeek, nil
	case "month", "monthly", "m":
		return ByMonth, nil
	case "year", "yearly", "y":
		return ByYear, nil
	default:
		return ByMonth, fmt.Errorf("unknown granularity %q (use run, day, week, month or year)", s)
	}
}

// Metric selects which value the chart displays.
type Metric int

const (
	MetricDistance Metric = iota
	MetricRuns
	MetricDuration
	MetricElevation
)

var metrics = []Metric{MetricDistance, MetricRuns, MetricDuration, MetricElevation}

// AllMetrics returns the supported chart metrics.
func AllMetrics() []Metric { return metrics }

func (m Metric) String() string {
	switch m {
	case MetricDistance:
		return "distance"
	case MetricRuns:
		return "runs"
	case MetricDuration:
		return "duration"
	case MetricElevation:
		return "elevation"
	default:
		return "unknown"
	}
}

// Title returns a capitalized metric name.
func (m Metric) Title() string {
	switch m {
	case MetricDistance:
		return "Distance"
	case MetricRuns:
		return "Runs"
	case MetricDuration:
		return "Duration"
	case MetricElevation:
		return "Elevation"
	default:
		return "Unknown"
	}
}

// Unit returns the unit used by the chart axis.
func (m Metric) Unit() string {
	switch m {
	case MetricDistance:
		return "km"
	case MetricRuns:
		return "runs"
	case MetricDuration:
		return "min"
	case MetricElevation:
		return "m"
	default:
		return ""
	}
}

// ParseMetric parses a metric name.
func ParseMetric(s string) (Metric, error) {
	switch s {
	case "distance", "dist", "km", "d":
		return MetricDistance, nil
	case "runs", "count", "n":
		return MetricRuns, nil
	case "duration", "time", "t":
		return MetricDuration, nil
	case "elevation", "elev", "gain", "e":
		return MetricElevation, nil
	default:
		return MetricDistance, fmt.Errorf("unknown metric %q (use distance, runs, duration or elevation)", s)
	}
}

// Next returns the next metric in the cycle.
func (m Metric) Next() Metric { return Metric((int(m) + 1) % len(metrics)) }

// Bucket is one bar on the timeline. Runs holds indexes into the selected
// run slice used to build the bucket.
type Bucket struct {
	Start         time.Time
	End           time.Time
	Label         string
	FullLabel     string
	Runs          []int
	DistanceM     float64
	Duration      time.Duration
	ElevationGain float64
}

// Count returns the number of runs in the bucket.
func (b Bucket) Count() int { return len(b.Runs) }

// DistanceKm returns the bucket distance in kilometres.
func (b Bucket) DistanceKm() float64 { return b.DistanceM / 1000 }

// Value returns the bucket value in the units of m.
func (b Bucket) Value(m Metric) float64 {
	switch m {
	case MetricDistance:
		return b.DistanceM / 1000
	case MetricRuns:
		return float64(b.Count())
	case MetricDuration:
		return b.Duration.Minutes()
	case MetricElevation:
		return b.ElevationGain
	default:
		return 0
	}
}

// SelectRuns filters runs to a single year. When all is true every run is
// returned. The result is sorted by start time.
func SelectRuns(runs []Run, year int, all bool) []Run {
	if all {
		out := append([]Run(nil), runs...)
		sort.Slice(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
		return out
	}
	out := make([]Run, 0, len(runs))
	for _, r := range runs {
		if r.Start.Year() == year {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out
}

// BuildBuckets groups runs into timeline buckets for the requested year (or
// every year when all is true). Empty buckets are included so the timeline
// keeps its calendar shape.
func BuildBuckets(runs []Run, g Granularity, year int, all bool) []Bucket {
	if len(runs) == 0 {
		if all {
			year = time.Now().Year()
		}
		return buildRange(nil, g, year, year)
	}
	startYear, endYear := year, year
	if all {
		startYear = runs[0].Start.Year()
		endYear = runs[len(runs)-1].Start.Year()
	}
	return buildRange(runs, g, startYear, endYear)
}

func buildRange(runs []Run, g Granularity, startYear, endYear int) []Bucket {
	if g == ByRun {
		return buildRunBuckets(runs)
	}

	loc := time.Local
	start := time.Date(startYear, 1, 1, 0, 0, 0, 0, loc)
	end := time.Date(endYear+1, 1, 1, 0, 0, 0, 0, loc)

	var buckets []Bucket
	switch g {
	case ByYear:
		for y := startYear; y <= endYear; y++ {
			s := time.Date(y, 1, 1, 0, 0, 0, 0, loc)
			e := time.Date(y+1, 1, 1, 0, 0, 0, 0, loc)
			buckets = append(buckets, Bucket{
				Start:     s,
				End:       e,
				Label:     fmt.Sprintf("%d", y),
				FullLabel: fmt.Sprintf("%d", y),
			})
		}
	case ByMonth:
		for y := startYear; y <= endYear; y++ {
			for m := time.January; m <= time.December; m++ {
				s := time.Date(y, m, 1, 0, 0, 0, 0, loc)
				e := s.AddDate(0, 1, 0)
				label := s.Format("Jan")
				full := s.Format("January 2006")
				if startYear != endYear {
					label = s.Format("Jan 06")
				}
				buckets = append(buckets, Bucket{Start: s, End: e, Label: label, FullLabel: full})
			}
		}
	case ByWeek:
		// Start on the Monday of the ISO week containing New Year's Day.
		s := start
		for s.Weekday() != time.Monday {
			s = s.AddDate(0, 0, -1)
		}
		for s.Before(end) {
			e := s.AddDate(0, 0, 7)
			isoYear, isoWeek := s.AddDate(0, 0, 3).ISOWeek()
			buckets = append(buckets, Bucket{
				Start:     s,
				End:       e,
				Label:     fmt.Sprintf("W%02d", isoWeek),
				FullLabel: fmt.Sprintf("Week %d %d · %s – %s", isoWeek, isoYear, s.Format("Jan 02"), e.AddDate(0, 0, -1).Format("Jan 02, 2006")),
			})
			s = e
		}
	case ByDay:
		for d := start; d.Before(end); d = d.AddDate(0, 0, 1) {
			label := d.Format("Jan 02")
			if startYear != endYear {
				label = d.Format("Jan 02 06")
			}
			buckets = append(buckets, Bucket{
				Start:     d,
				End:       d.AddDate(0, 0, 1),
				Label:     label,
				FullLabel: d.Format("Mon, Jan 02, 2006"),
			})
		}
	}

	// Runs are sorted, as are buckets, so a single moving cursor assigns each
	// run to its bucket in O(runs + buckets).
	bi := 0
	for ri := range runs {
		t := runs[ri].Start
		for bi < len(buckets) && !t.Before(buckets[bi].End) {
			bi++
		}
		if bi >= len(buckets) {
			break
		}
		if t.Before(buckets[bi].Start) {
			continue
		}
		b := &buckets[bi]
		b.Runs = append(b.Runs, ri)
		b.DistanceM += runs[ri].DistanceM
		b.Duration += runs[ri].Duration
		b.ElevationGain += runs[ri].ElevationGain
	}

	return buckets
}

func buildRunBuckets(runs []Run) []Bucket {
	buckets := make([]Bucket, 0, len(runs))
	for i := range runs {
		r := runs[i]
		buckets = append(buckets, Bucket{
			Start:         r.Start,
			End:           r.End,
			Label:         r.Start.Format("Jan 02"),
			FullLabel:     fmt.Sprintf("%s · %s", r.Start.Format("Mon, Jan 02, 2006 15:04"), r.Name),
			Runs:          []int{i},
			DistanceM:     r.DistanceM,
			Duration:      r.Duration,
			ElevationGain: r.ElevationGain,
		})
	}
	return buckets
}

// Summary aggregates a set of runs, optionally only those that started before
// cutoff.
type Summary struct {
	Runs          int
	DistanceM     float64
	Duration      time.Duration
	ElevationGain float64
	Longest       *Run
	Cutoff        time.Time
}

// Summarize totals runs, ignoring anything at or after cutoff when cutoff is
// non-zero.
func Summarize(runs []Run, cutoff time.Time) Summary {
	var s Summary
	s.Cutoff = cutoff
	for i := range runs {
		r := runs[i]
		if !cutoff.IsZero() && !r.Start.Before(cutoff) {
			continue
		}
		s.Runs++
		s.DistanceM += r.DistanceM
		s.Duration += r.Duration
		s.ElevationGain += r.ElevationGain
		if s.Longest == nil || r.DistanceM > s.Longest.DistanceM {
			rr := r
			s.Longest = &rr
		}
	}
	return s
}

// DistanceKm returns the summary distance in kilometres.
func (s Summary) DistanceKm() float64 { return s.DistanceM / 1000 }

// Pace returns the average elapsed time per kilometre.
func (s Summary) Pace() time.Duration {
	if s.DistanceM <= 0 {
		return 0
	}
	return time.Duration(float64(s.Duration) / s.DistanceKm())
}

// YearCutoff returns the end-of-day boundary for "so far" in the given year.
// Past years receive the whole year; future years receive their start.
func YearCutoff(year int, now time.Time) time.Time {
	loc := now.Location()
	switch {
	case year < now.Year():
		return time.Date(year+1, 1, 1, 0, 0, 0, 0, loc)
	case year > now.Year():
		return time.Date(year, 1, 1, 0, 0, 0, 0, loc)
	default:
		y, m, d := now.Date()
		return time.Date(y, m, d, 0, 0, 0, 0, loc).AddDate(0, 0, 1)
	}
}
