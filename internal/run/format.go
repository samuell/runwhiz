package run

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// FormatKm renders a distance in metres as kilometres with one decimal and
// thousands separators.
func FormatKm(meters float64) string {
	return formatNumber(meters/1000, 1) + " km"
}

// FormatKmValue renders a kilometre value with one decimal.
func FormatKmValue(km float64) string { return formatNumber(km, 1) }

// FormatDuration renders a duration as e.g. "2h 05m" or "42m".
func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = -d
	}
	totalMinutes := int(d.Round(time.Minute) / time.Minute)
	h := totalMinutes / 60
	m := totalMinutes % 60
	if h > 0 {
		return fmt.Sprintf("%dh %02dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

// FormatClock renders a duration as h:mm:ss or m:ss.
func FormatClock(d time.Duration) string {
	if d < 0 {
		d = -d
	}
	totalSeconds := int(d.Round(time.Second) / time.Second)
	h := totalSeconds / 3600
	m := (totalSeconds % 3600) / 60
	s := totalSeconds % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// FormatPace renders a duration per kilometre as "5:12 /km".
func FormatPace(d time.Duration) string {
	if d <= 0 {
		return "–"
	}
	totalSeconds := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d /km", totalSeconds/60, totalSeconds%60)
}

// FormatElevation renders an elevation gain.
func FormatElevation(meters float64) string {
	return "↑ " + formatNumber(meters, 0) + " m"
}

// FormatMetricValue renders a value in the units of m.
func FormatMetricValue(m Metric, value float64) string {
	switch m {
	case MetricDistance:
		return formatNumber(value, 1) + " km"
	case MetricRuns:
		if int(value) == 1 {
			return "1 run"
		}
		return fmt.Sprintf("%d runs", int(value))
	case MetricDuration:
		return FormatDuration(time.Duration(value * float64(time.Minute)))
	case MetricElevation:
		return formatNumber(value, 0) + " m"
	default:
		return formatNumber(value, 0)
	}
}

// FormatMetricValueShort renders a compact value for a chart axis.
func FormatMetricValueShort(m Metric, value float64) string {
	switch m {
	case MetricDistance:
		return formatNumber(value, 1)
	case MetricRuns:
		return fmt.Sprintf("%.0f", value)
	case MetricDuration:
		return fmt.Sprintf("%.0f", value)
	case MetricElevation:
		return fmt.Sprintf("%.0f", value)
	default:
		return formatNumber(value, 0)
	}
}

func formatNumber(v float64, decimals int) string {
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	intPart := s
	frac := ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		intPart, frac = s[:i], s[i:]
	}
	if len(intPart) > 3 {
		var b strings.Builder
		first := len(intPart) % 3
		if first > 0 {
			b.WriteString(intPart[:first])
		}
		for i := first; i < len(intPart); i += 3 {
			if b.Len() > 0 {
				b.WriteByte(',')
			}
			b.WriteString(intPart[i : i+3])
		}
		intPart = b.String()
	}
	if neg {
		intPart = "-" + intPart
	}
	return intPart + frac
}
