// Package gpx implements a small, dependency-free GPX reader tuned for
// running tracks. It intentionally understands only the elements that are
// useful for calculating distance, time and elevation.
package gpx

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// Document is the subset of a GPX file that Runwhiz cares about.
type Document struct {
	XMLName   xml.Name   `xml:"gpx"`
	Time      string     `xml:"time"`
	Tracks    []Track    `xml:"trk"`
	Waypoints []Waypoint `xml:"wpt"`
}

// Track is a single <trk> element. A track usually holds one or more
// segments; a segment is an uninterrupted stretch of recorded points.
type Track struct {
	Name     string    `xml:"name"`
	Segments []Segment `xml:"trkseg"`
}

// Segment is an uninterrupted series of track points.
type Segment struct {
	Points []TrackPoint `xml:"trkpt"`
}

// TrackPoint is one recorded location.
type TrackPoint struct {
	Lat   float64  `xml:"lat,attr"`
	Lon   float64  `xml:"lon,attr"`
	Ele   *float64 `xml:"ele"`
	Time  string   `xml:"time"`
	Speed *float64 `xml:"speed"`
}

// Waypoint is a named point, in these files typically a lap marker.
type Waypoint struct {
	Lat  float64 `xml:"lat,attr"`
	Lon  float64 `xml:"lon,attr"`
	Name string  `xml:"name"`
}

// ParseFile reads and parses a single GPX file.
func ParseFile(path string) (*Document, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(f)
}

// Parse reads a GPX document from r.
func Parse(r io.Reader) (*Document, error) {
	var doc Document
	dec := xml.NewDecoder(r)
	dec.Strict = false
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode gpx: %w", err)
	}
	return &doc, nil
}

// ParseTime parses the timestamp formats commonly found in GPX files.
func ParseTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty timestamp")
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
	}
	var lastErr error
	for _, layout := range layouts {
		t, err := time.Parse(layout, s)
		if err == nil {
			return t, nil
		}
		lastErr = err
	}
	return time.Time{}, lastErr
}

// ParseFloat is a permissive float parser used for values that GPSBabel
// occasionally writes with surrounding whitespace.
func ParseFloat(s string) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(s), 64)
}
