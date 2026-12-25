package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"runwhiz/internal/htmlviz"
	"runwhiz/internal/run"
)

// Options configures the initial TUI state.
type Options struct {
	Year        int
	AllYears    bool
	Granularity run.Granularity
	Metric      run.Metric
	Now         time.Time
}

// Model is the Bubble Tea model for the Runwhiz interface.
type Model struct {
	allRuns []run.Run
	runs    []run.Run
	year    int
	all     bool
	now     time.Time

	gran   run.Granularity
	metric run.Metric

	buckets   []run.Bucket
	sel       int
	runScroll int

	summary  run.Summary
	spark    []float64
	sparkMax float64

	width  int
	height int
	help   bool
	status string
}

// New builds a model from already-loaded runs.
func New(runs []run.Run, opts Options) Model {
	if opts.Now.IsZero() {
		opts.Now = time.Now()
	}
	if opts.Year == 0 {
		opts.Year = opts.Now.Year()
	}
	m := Model{
		allRuns: runs,
		year:    opts.Year,
		all:     opts.AllYears,
		now:     opts.Now,
		gran:    opts.Granularity,
		metric:  opts.Metric,
		width:   100,
		height:  32,
	}
	m.reload()
	return m
}

func (m *Model) reload() {
	m.runs = run.SelectRuns(m.allRuns, m.year, m.all)
	cutoff := m.cutoff()
	m.summary = run.Summarize(m.runs, cutoff)
	m.buckets = run.BuildBuckets(m.runs, m.gran, m.year, m.all)
	m.sel = defaultSelection(m.buckets)
	m.runScroll = 0
	m.rebuildSpark()
}

func (m Model) cutoff() time.Time {
	if m.all {
		return time.Time{}
	}
	return run.YearCutoff(m.year, m.now)
}

func (m *Model) rebuildSpark() {
	days := run.BuildBuckets(m.runs, run.ByDay, m.year, m.all)
	cutoff := m.cutoff()
	m.spark = m.spark[:0]
	var total float64
	for _, b := range days {
		if !cutoff.IsZero() && !b.Start.Before(cutoff) {
			break
		}
		total += b.DistanceKm()
		m.spark = append(m.spark, total)
	}
	m.sparkMax = 0
	for _, v := range m.spark {
		if v > m.sparkMax {
			m.sparkMax = v
		}
	}
}

func defaultSelection(buckets []run.Bucket) int {
	for i := len(buckets) - 1; i >= 0; i-- {
		if len(buckets[i].Runs) > 0 {
			return i
		}
	}
	return 0
}

func (m Model) focusTime() time.Time {
	if m.sel >= 0 && m.sel < len(m.buckets) {
		return m.buckets[m.sel].Start
	}
	return time.Time{}
}

func (m *Model) setGranularity(g run.Granularity) {
	if g == m.gran {
		return
	}
	focus := m.focusTime()
	m.gran = g
	m.buckets = run.BuildBuckets(m.runs, g, m.year, m.all)
	m.sel = selectionForTime(m.buckets, focus)
	m.runScroll = 0
}

func selectionForTime(buckets []run.Bucket, t time.Time) int {
	if len(buckets) == 0 || t.IsZero() {
		return defaultSelection(buckets)
	}
	for i := range buckets {
		if !t.Before(buckets[i].Start) && t.Before(buckets[i].End) {
			return i
		}
	}
	// Nothing contained the focus (for example when switching from a month
	// to individual runs). Pick the closest bucket start.
	best := 0
	bestDelta := time.Duration(math.MaxInt64)
	for i := range buckets {
		d := buckets[i].Start.Sub(t)
		if d < 0 {
			d = -d
		}
		if d < bestDelta {
			bestDelta = d
			best = i
		}
	}
	return best
}

func (m *Model) move(delta int) {
	if len(m.buckets) == 0 {
		return
	}
	m.sel += delta
	if m.sel < 0 {
		m.sel = 0
	}
	if m.sel >= len(m.buckets) {
		m.sel = len(m.buckets) - 1
	}
	m.runScroll = 0
}

func (m *Model) moveActive(dir int) {
	if len(m.buckets) == 0 {
		return
	}
	for i := m.sel + dir; i >= 0 && i < len(m.buckets); i += dir {
		if len(m.buckets[i].Runs) > 0 {
			m.sel = i
			m.runScroll = 0
			return
		}
	}
}

func (m *Model) moveEdge(last bool) {
	if len(m.buckets) == 0 {
		return
	}
	if last {
		for i := len(m.buckets) - 1; i >= 0; i-- {
			if len(m.buckets[i].Runs) > 0 {
				m.sel = i
				m.runScroll = 0
				return
			}
		}
		return
	}
	for i := 0; i < len(m.buckets); i++ {
		if len(m.buckets[i].Runs) > 0 {
			m.sel = i
			m.runScroll = 0
			return
		}
	}
}

func (m *Model) scrollRuns(delta int) {
	if m.sel < 0 || m.sel >= len(m.buckets) {
		return
	}
	n := len(m.buckets[m.sel].Runs)
	if n == 0 {
		return
	}
	entries := m.listRows() - 1
	if entries < 1 {
		entries = 1
	}
	visible := entries
	if n > entries {
		visible = entries - 1
	}
	if visible < 1 {
		visible = 1
	}
	max := n - visible
	if max < 0 {
		max = 0
	}
	m.runScroll += delta
	if m.runScroll < 0 {
		m.runScroll = 0
	}
	if m.runScroll > max {
		m.runScroll = max
	}
}

// listRows estimates how many rows the run list can use in the current layout.
func (m Model) listRows() int {
	used := 1 // title
	if m.width >= 116 {
		used++ // one-line stats
	} else {
		used += 2 // two-line stats
	}
	if m.height >= 26 && len(m.spark) > 1 {
		used++ // sparkline
	}
	used++                      // tabs
	used += m.chartHeight() + 2 // chart + baseline + labels
	used++                      // bucket detail
	used++                      // footer
	return m.height - used
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		if msg.Width > 0 {
			m.width = msg.Width
		}
		if msg.Height > 0 {
			m.height = msg.Height
		}
		return m, nil

	case tea.KeyMsg:
		if m.help {
			m.help = false
			return m, nil
		}
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "esc":
			return m, tea.Quit
		case "?":
			m.help = true
		case "left", "h":
			m.move(-1)
		case "right", "l":
			m.move(1)
		case "[":
			m.moveActive(-1)
		case "]":
			m.moveActive(1)
		case "g", "home":
			m.moveEdge(false)
		case "G", "end":
			m.moveEdge(true)
		case "up", "k":
			m.scrollRuns(-1)
		case "down", "j":
			m.scrollRuns(1)
		case "tab":
			m.setGranularity(m.nextGranularity(1))
		case "shift+tab":
			m.setGranularity(m.nextGranularity(-1))
		case "r", "1":
			m.setGranularity(run.ByRun)
		case "d", "2":
			m.setGranularity(run.ByDay)
		case "w", "3":
			m.setGranularity(run.ByWeek)
		case "m", "4":
			m.setGranularity(run.ByMonth)
		case "y", "5":
			m.setGranularity(run.ByYear)
		case "M":
			m.metric = m.metric.Next()
		case "e":
			m.export()
		}
		return m, nil
	}
	return m, nil
}

func (m Model) nextGranularity(dir int) run.Granularity {
	all := run.AllGranularities()
	idx := 0
	for i, g := range all {
		if g == m.gran {
			idx = i
			break
		}
	}
	idx = (idx + dir + len(all)) % len(all)
	return all[idx]
}

func (m *Model) export() {
	name := fmt.Sprintf("runwhiz-%d.html", m.year)
	if m.all {
		name = "runwhiz-all.html"
	}
	err := htmlviz.WriteFile(name, m.allRuns, htmlviz.Options{
		Year:     m.year,
		AllYears: m.all,
		Now:      m.now,
	})
	if err != nil {
		m.status = "export failed: " + err.Error()
		return
	}
	m.status = "wrote " + name
}

// View implements tea.Model.
func (m Model) View() string {
	if m.width <= 0 {
		m.width = 100
	}
	if m.height <= 0 {
		m.height = 32
	}
	if m.help {
		return m.viewHelp()
	}

	var lines []string
	lines = append(lines, m.viewTitle())
	lines = append(lines, m.viewStats()...)
	if m.height >= 26 && len(m.spark) > 1 {
		lines = append(lines, m.viewSparkline())
	}
	lines = append(lines, m.viewTabs())

	chartH := m.chartHeight()
	chart := m.viewChart(chartH)
	lines = append(lines, chart...)

	lines = append(lines, m.viewBucketDetail())
	// One row is reserved for the footer.
	listRows := m.height - len(lines) - 1
	if listRows > 0 {
		lines = append(lines, m.viewRunList(listRows)...)
	}
	lines = append(lines, m.viewFooter())

	if len(lines) > m.height {
		lines = lines[:m.height]
	}
	return strings.Join(lines, "\n")
}

// Render returns a frame for non-interactive output.
func (m Model) Render(width, height int) string {
	m.width = width
	m.height = height
	return m.View()
}

func (m Model) chartHeight() int {
	h := m.height
	if h < 18 {
		return 3
	}
	ch := h / 3
	if ch < 5 {
		ch = 5
	}
	if ch > 12 {
		ch = 12
	}
	return ch
}

func (m Model) viewTitle() string {
	logo := titleStyle.Render("◈ RUNWHIZ")
	var period string
	if m.all {
		period = mutedStyle.Render("all years")
	} else {
		period = mutedStyle.Render(fmt.Sprintf("%d in running", m.year))
	}
	right := ""
	if m.width > 70 {
		right = accentStyle.Render(fmt.Sprintf("%d runs loaded", len(m.runs)))
	}
	return fitWithRight(logo+"  "+period, right, m.width)
}

func (m Model) viewStats() []string {
	s := m.summary
	sep := mutedStyle.Render("  ·  ")
	label := func(k string, v string) string {
		return mutedStyle.Render(k+" ") + statStyle.Render(v)
	}

	when := "all years"
	if !m.all {
		if m.year == m.now.Year() {
			when = "through " + m.now.Format("Jan 02")
		} else {
			when = "full year"
		}
	}

	parts := []string{
		statStyle.Render("Year to date"),
		mutedStyle.Render(when),
		label("", run.FormatKm(s.DistanceM)),
		label("", fmt.Sprintf("%d runs", s.Runs)),
		label("moving", run.FormatDuration(s.Duration)),
		label("avg", run.FormatPace(s.Pace())),
		label("", run.FormatElevation(s.ElevationGain)),
	}
	if m.all {
		parts[0] = statStyle.Render("All time")
	}
	line := strings.Join(parts, sep)

	if m.width >= 116 {
		return []string{fit(line, m.width)}
	}
	line2 := strings.Join([]string{
		label("moving time", run.FormatDuration(s.Duration)),
		label("avg pace", run.FormatPace(s.Pace())),
		label("elevation", run.FormatElevation(s.ElevationGain)),
	}, sep)
	return []string{
		fit(strings.Join([]string{
			statStyle.Render("Year to date"),
			mutedStyle.Render(when),
			label("", run.FormatKm(s.DistanceM)),
			label("", fmt.Sprintf("%d runs", s.Runs)),
		}, sep), m.width),
		fit(line2, m.width),
	}
}

func (m Model) viewSparkline() string {
	if len(m.spark) < 2 || m.width < 30 {
		return ""
	}
	chars := []rune("▁▂▃▄▅▆▇█")
	label := mutedStyle.Render("cumulative ")
	right := mutedStyle.Render(m.sparkEndLabel())
	leftW := lipgloss.Width(label)
	rightW := lipgloss.Width(right)
	sparkW := m.width - leftW - rightW - 2
	if sparkW < 10 {
		return ""
	}
	if sparkW > 140 {
		sparkW = 140
	}
	var b strings.Builder
	for i := 0; i < sparkW; i++ {
		idx := 0
		if sparkW > 1 {
			idx = int(math.Round(float64(i) / float64(sparkW-1) * float64(len(m.spark)-1)))
		}
		v := 0.0
		if m.sparkMax > 0 {
			v = m.spark[idx] / m.sparkMax
		}
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		ch := chars[int(math.Round(v*float64(len(chars)-1)))]
		if i >= sparkW-1 {
			b.WriteString(todayStyle.Render(string(ch)))
		} else {
			b.WriteString(sparkStyle.Render(string(ch)))
		}
	}
	return label + b.String() + "  " + right
}

func (m Model) sparkEndLabel() string {
	cutoff := m.cutoff()
	if !cutoff.IsZero() {
		return cutoff.AddDate(0, 0, -1).Format("Jan 02")
	}
	if len(m.runs) > 0 {
		return m.runs[len(m.runs)-1].Start.Format("Jan 02")
	}
	return ""
}

func (m Model) viewTabs() string {
	var tabs []string
	for i, g := range run.AllGranularities() {
		label := fmt.Sprintf("%d %s", i+1, g.Title())
		if g == m.gran {
			tabs = append(tabs, activeTabStyle.Render(label))
		} else {
			tabs = append(tabs, tabStyle.Render(label))
		}
	}
	left := strings.Join(tabs, " ")
	if m.width < 72 {
		return truncate(left, m.width)
	}
	right := mutedStyle.Render("metric ") + accentStyle.Render(m.metric.Title())
	if m.width > 84 {
		right += mutedStyle.Render(" (" + m.metric.Unit() + ")")
	}
	return fitWithRight(left, right, m.width)
}

func (m Model) viewChart(chartH int) []string {
	if chartH < 1 {
		chartH = 1
	}
	if len(m.buckets) == 0 {
		return []string{"", mutedStyle.Render("  No runs to chart."), ""}
	}

	// Determine the widest axis label so numeric columns line up.
	maxVal := 0.0
	for _, b := range m.buckets {
		if v := b.Value(m.metric); v > maxVal {
			maxVal = v
		}
	}
	if maxVal <= 0 {
		maxVal = 1
	}
	axisSamples := []float64{maxVal, maxVal / 2, 0}
	axisW := 1
	for _, v := range axisSamples {
		if l := len(run.FormatMetricValueShort(m.metric, v)); l > axisW {
			axisW = l
		}
	}
	if axisW > 8 {
		axisW = 8
	}

	area := m.width - axisW - 3
	if area < 8 {
		area = 8
	}

	barW, gap := 1, 0
	if n := len(m.buckets); n > 0 {
		if n <= area/3 {
			barW = area/n - 1
			if barW > 5 {
				barW = 5
			}
			if barW < 1 {
				barW = 1
			}
			gap = 1
		} else if n <= area/2 {
			barW = 2
		}
	}
	cell := barW + gap
	visible := area / cell
	if visible < 1 {
		visible = 1
	}
	if visible > len(m.buckets) {
		visible = len(m.buckets)
	}
	start := 0
	if len(m.buckets) > visible {
		start = m.sel - visible/2
		if start < 0 {
			start = 0
		}
		if start > len(m.buckets)-visible {
			start = len(m.buckets) - visible
		}
	}
	end := start + visible

	barH := func(v float64) int {
		if v <= 0 {
			return 0
		}
		h := int(math.Ceil(v / maxVal * float64(chartH)))
		if h < 1 {
			h = 1
		}
		if h > chartH {
			h = chartH
		}
		return h
	}

	heights := make([]int, visible)
	for i := 0; i < visible; i++ {
		heights[i] = barH(m.buckets[start+i].Value(m.metric))
	}

	lines := make([]string, 0, chartH+2)
	for row := chartH - 1; row >= 0; row-- {
		axis := ""
		switch row {
		case chartH - 1:
			axis = run.FormatMetricValueShort(m.metric, maxVal)
		case chartH / 2:
			axis = run.FormatMetricValueShort(m.metric, maxVal/2)
		case 0:
			axis = "0"
		}
		var b strings.Builder
		b.WriteString(axisStyle.Render(padLeft(axis, axisW)))
		b.WriteString(axisStyle.Render(" │"))
		for i := 0; i < visible; i++ {
			idx := start + i
			filled := row < heights[i]
			selected := idx == m.sel
			var ch string
			if filled {
				ch = strings.Repeat("█", barW)
			} else {
				ch = strings.Repeat(" ", barW)
			}
			if row == 0 && heights[i] == 0 {
				ch = strings.Repeat("·", barW)
			}
			switch {
			case selected && filled:
				b.WriteString(selectedBarStyle.Render(ch))
			case selected:
				b.WriteString(selectedEmptyStyle.Render(ch))
			case filled:
				frac := float64(heights[i]) / float64(chartH)
				switch {
				case frac > 0.75:
					b.WriteString(highBarStyle.Render(ch))
				case frac > 0.4:
					b.WriteString(midBarStyle.Render(ch))
				default:
					b.WriteString(lowBarStyle.Render(ch))
				}
			default:
				b.WriteString(dimStyle.Render(ch))
			}
			if gap > 0 {
				b.WriteString(strings.Repeat(" ", gap))
			}
		}
		lines = append(lines, b.String())
	}

	// Baseline, with small arrows indicating that the window can scroll.
	var base strings.Builder
	base.WriteString(strings.Repeat(" ", axisW))
	base.WriteString(axisStyle.Render(" └"))
	if start > 0 {
		base.WriteString(axisStyle.Render("‹"))
	}
	base.WriteString(axisStyle.Render(strings.Repeat("─", visible*cell)))
	if end < len(m.buckets) {
		base.WriteString(axisStyle.Render("›"))
	}
	lines = append(lines, base.String())

	// X labels: individual labels when there is room, otherwise endpoints.
	var labels strings.Builder
	labels.WriteString(strings.Repeat(" ", axisW+2))
	if cell >= 3 {
		for i := 0; i < visible; i++ {
			idx := start + i
			label := m.buckets[idx].Label
			if lipgloss.Width(label) > cell {
				label = ""
			}
			pad := cell - lipgloss.Width(label)
			l := strings.Repeat(" ", pad/2) + label + strings.Repeat(" ", pad-pad/2)
			if idx == m.sel {
				labels.WriteString(selectedLabelStyle.Render(l))
			} else {
				labels.WriteString(labelStyle.Render(l))
			}
		}
	} else {
		left := m.buckets[start].Label
		right := m.buckets[end-1].Label
		width := visible * cell
		space := width - lipgloss.Width(left) - lipgloss.Width(right)
		if space < 1 {
			labels.WriteString(selectedLabelStyle.Render(left))
			labels.WriteString(axisStyle.Render(strings.Repeat(" ", max(0, width-lipgloss.Width(left)))))
		} else {
			labels.WriteString(labelStyle.Render(left))
			labels.WriteString(strings.Repeat(" ", space))
			labels.WriteString(labelStyle.Render(right))
		}
	}
	lines = append(lines, labels.String())
	return lines
}

func (m Model) viewBucketDetail() string {
	if len(m.buckets) == 0 || m.sel < 0 || m.sel >= len(m.buckets) {
		return ""
	}
	b := m.buckets[m.sel]
	title := b.FullLabel
	stats := strings.Join([]string{
		fmt.Sprintf("%d runs", b.Count()),
		run.FormatKm(b.DistanceM),
		run.FormatDuration(b.Duration),
		run.FormatElevation(b.ElevationGain),
	}, mutedStyle.Render("  ·  "))
	left := selectedLabelStyle.Render("▍ ") + bucketTitleStyle.Render(title)
	right := mutedStyle.Render(stats)
	if lipgloss.Width(left)+lipgloss.Width(right)+2 > m.width {
		return fit(left, m.width)
	}
	return fitWithRight(left, right, m.width)
}

func (m Model) viewRunList(rows int) []string {
	if len(m.buckets) == 0 || m.sel < 0 || m.sel >= len(m.buckets) || rows < 1 {
		return nil
	}
	b := m.buckets[m.sel]
	if len(b.Runs) == 0 {
		return []string{truncate(mutedStyle.Render("  No runs in this bucket.  ")+hintStyle.Render("] next active"), m.width)}
	}

	var out []string
	out = append(out, runHeaderStyle.Render(fmt.Sprintf("  %-11s  %8s  %8s  %7s  %7s  %s", "DATE", "DIST", "TIME", "PACE", "ELEV", "ACTIVITY")))
	entries := rows - 1
	if entries < 1 {
		return out
	}

	// Keep one line for an overflow/scroll indicator when the list does not
	// fit, then clamp the scroll offset to the last full window.
	visible := entries
	if len(b.Runs) > entries {
		visible = entries - 1
	}
	if visible < 1 {
		visible = 1
	}
	maxOffset := len(b.Runs) - visible
	if maxOffset < 0 {
		maxOffset = 0
	}
	offset := m.runScroll
	if offset > maxOffset {
		offset = maxOffset
	}
	if offset < 0 {
		offset = 0
	}
	show := visible
	if offset+show > len(b.Runs) {
		show = len(b.Runs) - offset
	}
	for _, ri := range b.Runs[offset : offset+show] {
		r := m.runs[ri]
		line := fmt.Sprintf("  %-11s  %8s  %8s  %7s  %7s  %s",
			r.Start.Format("Jan 02 15:04"),
			run.FormatKm(r.DistanceM),
			run.FormatClock(r.Duration),
			run.FormatPace(r.Pace()),
			run.FormatElevation(r.ElevationGain),
			r.Name,
		)
		out = append(out, fit(runLineStyle.Render(line), m.width))
	}
	if remaining := len(b.Runs) - (offset + show); remaining > 0 {
		out = append(out, truncate(mutedStyle.Render(fmt.Sprintf("  ↓ %d more · ↓/↑ scroll", remaining)), m.width))
	} else if offset > 0 {
		out = append(out, truncate(mutedStyle.Render(fmt.Sprintf("  ↑ %d earlier · ↓/↑ scroll", offset)), m.width))
	}
	return out
}

func (m Model) viewFooter() string {
	if m.status != "" {
		return truncate(hintStyle.Render("  "+m.status)+"   "+mutedStyle.Render("q quit"), m.width)
	}
	keys := "  ←/→ move · [/] active · d/w/m/y granularity · M metric · ↑/↓ scroll · e export · ? help · q quit"
	if m.width < 110 {
		keys = "  ←/→ move · [/] active · d/w/m/y · M metric · e export · ? help · q quit"
	}
	if m.width < 70 {
		keys = "  ←/→  [/]  d/w/m/y  M  e  ?  q"
	}
	return truncate(hintStyle.Render(keys), m.width)
}

func (m Model) viewHelp() string {
	lines := []string{
		titleStyle.Render("◈ RUNWHIZ") + "  " + mutedStyle.Render("keyboard help"),
		"",
		bucketTitleStyle.Render("Navigation"),
		"  ←/→ or h/l      previous / next bucket",
		"  [ / ]           previous / next bucket that contains runs",
		"  g / G           first / last active bucket",
		"  ↑/↓ or j/k      scroll the run list",
		"",
		bucketTitleStyle.Render("Views"),
		"  1/r             one bar per run",
		"  2/d             group by day",
		"  3/w             group by week",
		"  4/m             group by month",
		"  5/y             group by year",
		"  Tab / Shift+Tab cycle granularity",
		"  M               cycle chart metric (distance, runs, duration, elevation)",
		"",
		bucketTitleStyle.Render("Other"),
		"  e               export an interactive HTML dashboard",
		"  ?               toggle this help",
		"  q / esc         quit",
		"",
		hintStyle.Render("press any key to return"),
	}
	for i := range lines {
		lines[i] = fit(lines[i], m.width)
	}
	return strings.Join(lines, "\n")
}

func fit(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) > width {
		return ansi.Truncate(s, width, "…")
	}
	return s
}

func truncate(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	return ansi.Truncate(s, width, "…")
}

func fitWithRight(left, right string, width int) string {
	if right == "" {
		return truncate(left, width)
	}
	lw := lipgloss.Width(left)
	rw := lipgloss.Width(right)
	if lw+rw+1 > width {
		return truncate(left, width)
	}
	return left + strings.Repeat(" ", width-lw-rw) + right
}

func padLeft(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return strings.Repeat(" ", width-len(s)) + s
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

var (
	titleStyle = lipgloss.NewStyle().Bold(true).
			Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FFB86B"})
	accentStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#0F766E", Dark: "#2DD4BF"})
	statStyle = lipgloss.NewStyle().Bold(true).
			Foreground(lipgloss.AdaptiveColor{Light: "#111827", Dark: "#F8FAFC"})
	mutedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#7C8B9A"})
	dimStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#D1D5DB", Dark: "#3B4654"})
	axisStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#9CA3AF", Dark: "#4B5563"})
	labelStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#7C8B9A"})
	selectedLabelStyle = lipgloss.NewStyle().Bold(true).
				Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FFB86B"})
	activeTabStyle = lipgloss.NewStyle().Bold(true).Underline(true).
			Foreground(lipgloss.AdaptiveColor{Light: "#0F766E", Dark: "#5EEAD4"})
	tabStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#64748B"})
	sparkStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#0D9488", Dark: "#2DD4BF"})
	todayStyle = lipgloss.NewStyle().Bold(true).
			Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FFB86B"})
	lowBarStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#93C5FD", Dark: "#3B5B85"})
	midBarStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#38BDF8", Dark: "#4EA8D8"})
	highBarStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#0D9488", Dark: "#5EEAD4"})
	selectedBarStyle = lipgloss.NewStyle().Bold(true).
				Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FFB86B"})
	selectedEmptyStyle = lipgloss.NewStyle().Bold(true).
				Foreground(lipgloss.AdaptiveColor{Light: "#F59E0B", Dark: "#B45309"})
	bucketTitleStyle = lipgloss.NewStyle().Bold(true).
				Foreground(lipgloss.AdaptiveColor{Light: "#111827", Dark: "#E5E7EB"})
	runHeaderStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#9CA3AF", Dark: "#4B5563"})
	runLineStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#374151", Dark: "#CBD5E1"})
	hintStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#64748B"})
)
