// Package run turns GPX tracks into runs and aggregates them into the
// buckets (day, week, month, ...) used by the TUI and the HTML dashboard.
package run

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"runwhiz/internal/gpx"
)

const (
	// Points further apart in time than this are treated as a pause or a new
	// activity rather than part of the same movement.
	maxPointGap = 5 * time.Minute
	// Reject coordinates that would imply an impossible running speed. This
	// removes the occasional GPS teleport without dropping real points.
	maxSpeedMS = 30.0 // 108 km/h
)

// Point is one cleaned track point.
type Point struct {
	Lat    float64   `json:"lat"`
	Lon    float64   `json:"lon"`
	Ele    float64   `json:"ele,omitempty"`
	HasEle bool      `json:"-"`
	Time   time.Time `json:"-"`
}

// Run is a single activity extracted from a GPX file.
type Run struct {
	Source        string
	Name          string
	Start         time.Time
	End           time.Time
	DistanceM     float64
	Duration      time.Duration // moving time (pauses between track segments excluded)
	Elapsed       time.Duration // wall-clock span from first to last point
	ElevationGain float64
	Points        []Point
}

// DistanceKm returns the run distance in kilometres.
func (r Run) DistanceKm() float64 { return r.DistanceM / 1000 }

// Pace returns the elapsed time per kilometre.
func (r Run) Pace() time.Duration {
	if r.DistanceM <= 0 {
		return 0
	}
	return time.Duration(float64(r.Duration) / r.DistanceKm())
}

// LoadIssue describes a file that could not be read. Loading continues even
// when an individual file is broken.
type LoadIssue struct {
	Path string
	Err  error
}

func (i LoadIssue) Error() string { return fmt.Sprintf("%s: %v", i.Path, i.Err) }

// LoadPaths loads every .gpx file found in the supplied files and
// directories. Directories are walked recursively. Files are parsed in
// parallel; issues are returned rather than aborting the whole load.
func LoadPaths(paths []string) ([]Run, []LoadIssue, error) {
	files, err := collectFiles(paths)
	if err != nil {
		return nil, nil, err
	}
	if len(files) == 0 {
		return nil, nil, fmt.Errorf("no .gpx files found in %s", strings.Join(paths, ", "))
	}

	type result struct {
		run  Run
		path string
		err  error
	}

	jobs := make(chan string)
	results := make(chan result)
	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for path := range jobs {
				r, err := loadFile(path)
				results <- result{run: r, path: path, err: err}
			}
		}()
	}

	go func() {
		for _, f := range files {
			jobs <- f
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()

	var runs []Run
	var issues []LoadIssue
	for res := range results {
		if res.err != nil {
			issues = append(issues, LoadIssue{Path: res.path, Err: res.err})
			continue
		}
		runs = append(runs, res.run)
	}

	sort.Slice(runs, func(i, j int) bool {
		if runs[i].Start.Equal(runs[j].Start) {
			return runs[i].Source < runs[j].Source
		}
		return runs[i].Start.Before(runs[j].Start)
	})
	sort.Slice(issues, func(i, j int) bool { return issues[i].Path < issues[j].Path })

	return runs, issues, nil
}

func collectFiles(paths []string) ([]string, error) {
	seen := make(map[string]bool)
	var files []string
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			abs, err := filepath.Abs(p)
			if err != nil {
				abs = p
			}
			if !seen[abs] {
				seen[abs] = true
				files = append(files, p)
			}
			continue
		}
		err = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if !strings.EqualFold(filepath.Ext(path), ".gpx") {
				return nil
			}
			abs, err := filepath.Abs(path)
			if err != nil {
				abs = path
			}
			if !seen[abs] {
				seen[abs] = true
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(files)
	return files, nil
}

func loadFile(path string) (Run, error) {
	doc, err := gpx.ParseFile(path)
	if err != nil {
		return Run{}, err
	}

	var points []Point
	minTime := time.Time{}
	maxTime := time.Time{}
	for _, trk := range doc.Tracks {
		for _, seg := range trk.Segments {
			for _, tp := range seg.Points {
				t, err := gpx.ParseTime(tp.Time)
				if err != nil {
					continue
				}
				t = t.Local()
				p := Point{Lat: tp.Lat, Lon: tp.Lon, Time: t}
				if tp.Ele != nil {
					p.Ele = *tp.Ele
					p.HasEle = true
				}
				points = append(points, p)
				if minTime.IsZero() || t.Before(minTime) {
					minTime = t
				}
				if maxTime.IsZero() || t.After(maxTime) {
					maxTime = t
				}
			}
		}
	}

	if len(points) < 2 || maxTime.Before(minTime) {
		return Run{}, fmt.Errorf("no usable timed track points")
	}

	run := Run{
		Source:  path,
		Name:    displayName(doc, path),
		Start:   minTime,
		End:     maxTime,
		Elapsed: maxTime.Sub(minTime),
		Points:  points,
	}

	// Distance and moving time are accumulated per segment so that pauses
	// between laps do not create a straight line across the map or inflate
	// the run time.
	for _, trk := range doc.Tracks {
		for _, seg := range trk.Segments {
			var prev *Point
			var elevations []float64
			for i := range seg.Points {
				tp := seg.Points[i]
				if tp.Time == "" {
					prev = nil
					continue
				}
				t, err := gpx.ParseTime(tp.Time)
				if err != nil {
					prev = nil
					continue
				}
				p := Point{Lat: tp.Lat, Lon: tp.Lon, Time: t.Local()}
				if tp.Ele != nil {
					p.Ele = *tp.Ele
					p.HasEle = true
					elevations = append(elevations, *tp.Ele)
				}
				if prev != nil {
					dt := p.Time.Sub(prev.Time)
					if dt > 0 && dt <= maxPointGap {
						d := Haversine(prev.Lat, prev.Lon, p.Lat, p.Lon)
						if d/dt.Seconds() <= maxSpeedMS {
							run.DistanceM += d
							run.Duration += dt
						}
					}
				}
				prev = &p
			}
			run.ElevationGain += elevationGain(elevations)
		}
	}

	return run, nil
}

// elevationGain smooths barometric altitude readings and only counts climbs
// that clear a small threshold. Without this, per-point sensor noise creates
// tens of metres of fictitious climbing on a flat run.
func elevationGain(values []float64) float64 {
	const threshold = 5.0
	n := len(values)
	if n < 2 {
		return 0
	}
	radius := 4
	if n < 2*radius+1 {
		radius = (n - 1) / 2
	}
	prefix := make([]float64, n+1)
	for i, v := range values {
		prefix[i+1] = prefix[i] + v
	}
	smoothed := func(i int) float64 {
		a := i - radius
		if a < 0 {
			a = 0
		}
		b := i + radius + 1
		if b > n {
			b = n
		}
		return (prefix[b] - prefix[a]) / float64(b-a)
	}

	ref := smoothed(0)
	var gain float64
	for i := 1; i < n; i++ {
		v := smoothed(i)
		if v > ref+threshold {
			gain += v - ref
			ref = v
		} else if v < ref-threshold {
			ref = v
		}
	}
	return gain
}

func displayName(doc *gpx.Document, path string) string {
	for _, trk := range doc.Tracks {
		if name := strings.TrimSpace(trk.Name); name != "" {
			return name
		}
	}
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// Haversine returns the great-circle distance in metres between two points.
func Haversine(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadius = 6371000.0
	phi1 := lat1 * math.Pi / 180
	phi2 := lat2 * math.Pi / 180
	dPhi := (lat2 - lat1) * math.Pi / 180
	dLambda := (lon2 - lon1) * math.Pi / 180
	a := math.Sin(dPhi/2)*math.Sin(dPhi/2) +
		math.Cos(phi1)*math.Cos(phi2)*math.Sin(dLambda/2)*math.Sin(dLambda/2)
	if a > 1 {
		a = 1
	}
	return 2 * earthRadius * math.Asin(math.Sqrt(a))
}
