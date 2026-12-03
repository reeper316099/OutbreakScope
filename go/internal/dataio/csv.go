package dataio

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/reeper316099/outbreakscope/internal/sim"
)

// Defensive CSV reading for case-count files. Nothing is dropped silently: every skipped, fixed or suspicious row is
// reported as an ImportProblem, and problems that make the data unusable block the import.

// ProblemSeverity says how serious an import finding is.
type ProblemSeverity string

// The severities.
const (
	SeverityError   ProblemSeverity = "error"
	SeverityWarning ProblemSeverity = "warning"
	SeverityInfo    ProblemSeverity = "info"
)

// ImportProblem is one finding from reading a data file. Line is the 1-based file line number (header = line 1), or nil for file-level problems.
type ImportProblem struct {
	Severity ProblemSeverity `json:"severity"`
	Line     *int            `json:"line"`
	Message  string          `json:"message"`
}

// problems collects findings.
type problems []ImportProblem

func lineRef(line int) *int { return &line }

func (p *problems) add(sev ProblemSeverity, line *int, msg string) {
	*p = append(*p, ImportProblem{Severity: sev, Line: line, Message: msg})
}

func (p problems) hasError() bool {
	for _, x := range p {
		if x.Severity == SeverityError {
			return true
		}
	}
	return false
}

// Row is one data row (cells as text) with its 1-based file line number.
type Row struct {
	Line  int      `json:"line"`
	Cells []string `json:"cells"`
}

// ParsedCsv is the table read from a file.
type ParsedCsv struct {
	Delimiter string          `json:"delimiter"`
	Header    []string        `json:"header"`
	Rows      []Row           `json:"rows"`
	Problems  []ImportProblem `json:"problems"`
}

// bomPrefix is the UTF-8 byte-order mark (U+FEFF).
const bomPrefix = "\xEF\xBB\xBF"

// firstLines returns the first n non-blank lines of text (lines end with \r\n, \n or \r).
func firstLines(text string, n int) []string {
	var lines []string
	start := 0
	for i := 0; i <= len(text) && len(lines) < n; i++ {
		if i < len(text) && text[i] != '\n' && text[i] != '\r' {
			continue
		}
		if l := text[start:i]; strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
		if i < len(text) && text[i] == '\r' && i+1 < len(text) && text[i+1] == '\n' {
			i++
		}
		start = i + 1
	}
	return lines
}

// detectDelimiter picks the most likely delimiter by counting candidates in the first lines (outside quotes).
func detectDelimiter(text string) string {
	lines := firstLines(text, 10)
	best, bestScore := ",", -1
	for _, d := range []byte{',', ';', '\t', '|'} {
		counts := make([]int, len(lines))
		for i, l := range lines {
			inQuotes := false
			for j := 0; j < len(l); j++ {
				if l[j] == '"' {
					inQuotes = !inQuotes
				} else if l[j] == d && !inQuotes {
					counts[i]++
				}
			}
		}
		first := 0
		if len(counts) > 0 {
			first = counts[0]
		}
		consistent := first > 0
		for _, c := range counts {
			consistent = consistent && c == first
		}
		score := first
		if consistent {
			score = first + 1000
		}
		if score > bestScore {
			bestScore, best = score, string(d)
		}
	}
	return best
}

// splitRecords splits text into records, honouring quoted fields (with "" escapes and embedded delimiters/newlines).
func splitRecords(text, delimiter string) []Row {
	delim := delimiter[0] // every candidate delimiter is a single ASCII byte
	var records []Row
	var cells []string
	var field []byte
	inQuotes, quotedField := false, false
	line, recordLine := 1, 1
	endField := func() {
		s := string(field)
		if !quotedField {
			s = strings.TrimSpace(s)
		}
		cells = append(cells, s)
		field = field[:0]
		quotedField = false
	}
	for i := 0; i < len(text); i++ {
		ch := text[i]
		switch {
		case inQuotes:
			if ch == '"' {
				if i+1 < len(text) && text[i+1] == '"' {
					field = append(field, '"')
					i++
				} else {
					inQuotes = false
				}
			} else {
				if ch == '\n' {
					line++
				}
				field = append(field, ch)
			}
		case ch == '"' && strings.TrimSpace(string(field)) == "":
			inQuotes, quotedField = true, true
			field = field[:0]
		case ch == delim:
			endField()
		case ch == '\n' || ch == '\r':
			if ch == '\r' && i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			endField()
			records = append(records, Row{Line: recordLine, Cells: cells})
			cells = nil
			line++
			recordLine = line
		default:
			field = append(field, ch)
		}
	}
	if len(field) > 0 || len(cells) > 0 {
		endField()
		records = append(records, Row{Line: recordLine, Cells: cells})
	}
	return records
}

// ParseCsvText reads CSV text into a header and rows; it reports (never hides) structural problems.
func ParseCsvText(rawText string) ParsedCsv {
	var probs problems
	text := rawText
	if strings.HasPrefix(text, bomPrefix) {
		text = strings.TrimPrefix(text, bomPrefix)
		probs.add(SeverityInfo, nil, "Removed a byte-order mark (BOM) at the start of the file.")
	}
	if strings.TrimSpace(text) == "" {
		probs.add(SeverityError, nil, "The file is empty.")
		return ParsedCsv{Delimiter: ",", Header: []string{}, Rows: []Row{}, Problems: probs}
	}
	delimiter := detectDelimiter(text)
	if delimiter != "," {
		shown := `"` + delimiter + `"`
		if delimiter == "\t" {
			shown = "TAB"
		}
		probs.add(SeverityInfo, nil, "Detected the delimiter "+shown+".")
	}
	records := splitRecords(text, delimiter)
	var nonEmpty []Row
	for _, r := range records {
		if len(r.Cells) == 1 && r.Cells[0] == "" {
			continue
		}
		nonEmpty = append(nonEmpty, r)
	}
	for _, r := range records {
		if len(r.Cells) == 1 && r.Cells[0] == "" {
			probs.add(SeverityInfo, lineRef(r.Line), "Blank line ignored.")
		}
	}
	if len(nonEmpty) == 0 {
		probs.add(SeverityError, nil, "The file has no header row.")
		return ParsedCsv{Delimiter: delimiter, Header: []string{}, Rows: []Row{}, Problems: probs}
	}
	header := nonEmpty[0].Cells
	rows := []Row{}
	for _, r := range nonEmpty[1:] {
		if len(r.Cells) != len(header) {
			probs.add(SeverityWarning, lineRef(r.Line), fmt.Sprintf("Row has %d cells but the header has %d; the row is skipped.", len(r.Cells), len(header)))
			continue
		}
		rows = append(rows, r)
	}
	return ParsedCsv{Delimiter: delimiter, Header: header, Rows: rows, Problems: probs}
}

// ColumnMapping says which columns to use.
type ColumnMapping struct {
	// DateColumn is the index of the date (or day-number) column; nil means use row order.
	DateColumn  *int `json:"dateColumn"`
	CountColumn int  `json:"countColumn"`
	// Interval is 0 for "auto" (detect daily vs weekly from the dates), or 1 or 7 to force it.
	Interval int `json:"interval"`
}

var (
	dateNameRe  = regexp.MustCompile(`date|week|day|time|period`)
	countNameRe = regexp.MustCompile(`case|count|admission|new|inci|n$|value|number`)
	thousandsRe = regexp.MustCompile(`^-?\d{1,3}(,\d{3})+(\.\d+)?$`)
	numberRe    = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)
	isoDateRe   = regexp.MustCompile(`^(\d{4})[-/](\d{1,2})[-/](\d{1,2})(?:[T ].*)?$`)
	usDateRe    = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/(\d{4})$`)
)

// SuggestMapping guesses sensible columns from header names and cell contents.
func SuggestMapping(t ParsedCsv) ColumnMapping {
	names := make([]string, len(t.Header))
	for i, h := range t.Header {
		names[i] = strings.ToLower(h)
	}
	dateIdx := -1
	for i, n := range names {
		if dateNameRe.MatchString(n) {
			dateIdx = i
			break
		}
	}
	isNumeric := func(col int) bool {
		if len(t.Rows) == 0 {
			return false
		}
		for _, r := range t.Rows {
			cell := ""
			if col < len(r.Cells) {
				cell = r.Cells[col]
			}
			if _, ok := parseCount(cell); !ok && cell != "" {
				return false
			}
		}
		return true
	}
	countIdx := -1
	for i, n := range names {
		if i != dateIdx && countNameRe.MatchString(n) && isNumeric(i) {
			countIdx = i
			break
		}
	}
	if countIdx < 0 {
		for i := range t.Header {
			if i != dateIdx && isNumeric(i) {
				countIdx = i
				break
			}
		}
	}
	m := ColumnMapping{CountColumn: countIdx}
	if countIdx < 0 {
		m.CountColumn = max(0, len(t.Header)-1)
	}
	if dateIdx >= 0 {
		m.DateColumn = &dateIdx
	}
	return m
}

// parseCount parses a count cell: plain numbers, with thousands separators allowed; ok is false if not numeric.
func parseCount(cell string) (float64, bool) {
	t := strings.TrimSpace(cell)
	if t == "" {
		return 0, false
	}
	if len(t) <= 15 && allDigits(t) { // fast path for plain whole numbers
		var v int64
		for i := 0; i < len(t); i++ {
			v = v*10 + int64(t[i]-'0')
		}
		return float64(v), true
	}
	cleaned := t
	if thousandsRe.MatchString(t) {
		cleaned = strings.ReplaceAll(t, ",", "")
	}
	if !numberRe.MatchString(cleaned) {
		return 0, false
	}
	v, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, false
	}
	return v, true
}

// allDigits reports whether s is non-empty and made only of ASCII digits.
func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ParseDateToDay parses YYYY-MM-DD (optionally followed by a time), YYYY/MM/DD or M/D/YYYY into days since 1970-01-01 (UTC); ok is false if invalid.
func ParseDateToDay(cell string) (int, bool) {
	t := strings.TrimSpace(cell)
	var y, m, d int
	if len(t) == 10 && t[4] == '-' && t[7] == '-' && allDigits(t[:4]) && allDigits(t[5:7]) && allDigits(t[8:]) { // fast path for YYYY-MM-DD
		y = int(t[0]-'0')*1000 + int(t[1]-'0')*100 + int(t[2]-'0')*10 + int(t[3]-'0')
		m = int(t[5]-'0')*10 + int(t[6]-'0')
		d = int(t[8]-'0')*10 + int(t[9]-'0')
	} else if g := isoDateRe.FindStringSubmatch(t); g != nil {
		y, _ = strconv.Atoi(g[1])
		m, _ = strconv.Atoi(g[2])
		d, _ = strconv.Atoi(g[3])
	} else if g := usDateRe.FindStringSubmatch(t); g != nil {
		m, _ = strconv.Atoi(g[1]) // US order month/day/year
		d, _ = strconv.Atoi(g[2])
		y, _ = strconv.Atoi(g[3])
	} else {
		return 0, false
	}
	if y < 100 { // JavaScript's Date.UTC maps two-digit years to 19xx, which the original rejects as a mismatch
		return 0, false
	}
	tm := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if tm.Year() != y || int(tm.Month()) != m || tm.Day() != d {
		return 0, false
	}
	return int(tm.Unix() / 86400), true
}

// DayToIso formats days since 1970-01-01 as YYYY-MM-DD.
func DayToIso(day int) string {
	return time.Unix(int64(day)*86400, 0).UTC().Format("2006-01-02")
}

// BuildResult is a series or the problems that blocked it.
type BuildResult struct {
	OK       bool                `json:"ok"`
	Series   *sim.ObservedSeries `json:"series"`
	Problems []ImportProblem     `json:"problems"`
}

type observation struct {
	line  int
	day   int
	count float64
	date  *string
}

// BuildSeries turns the chosen columns into a validated series; blocking problems return OK = false.
func BuildSeries(table ParsedCsv, mapping ColumnMapping, label string) BuildResult {
	probs := problems(append([]ImportProblem(nil), table.Problems...))
	fail := func() BuildResult { return BuildResult{OK: false, Problems: probs} }
	if table.Problems != nil && problems(table.Problems).hasError() {
		return fail()
	}
	if mapping.CountColumn < 0 || mapping.CountColumn >= len(table.Header) {
		probs.add(SeverityError, nil, "Choose which column holds the case counts.")
		return fail()
	}
	var obs []observation
	dateFailures := 0
	for index, r := range table.Rows {
		countCell := ""
		if mapping.CountColumn < len(r.Cells) {
			countCell = r.Cells[mapping.CountColumn]
		}
		if strings.TrimSpace(countCell) == "" {
			probs.add(SeverityWarning, lineRef(r.Line), "The count is missing; this row is skipped (it is NOT treated as zero).")
			continue
		}
		raw, ok := parseCount(countCell)
		if !ok {
			probs.add(SeverityError, lineRef(r.Line), fmt.Sprintf("\"%s\" is not a number.", countCell))
			continue
		}
		if raw < 0 {
			probs.add(SeverityError, lineRef(r.Line), fmt.Sprintf("The count is negative (%s); counts cannot be below zero.", jsString(raw)))
			continue
		}
		count := raw
		if raw != math.Trunc(raw) {
			count = math.Floor(raw + 0.5) // JavaScript Math.round
			probs.add(SeverityWarning, lineRef(r.Line), fmt.Sprintf("The count %s is not a whole number; rounded to %s for the count-based likelihood.", jsString(raw), jsString(count)))
		}
		if mapping.DateColumn == nil {
			// Row order stands in for time: consecutive rows are one interval apart (daily unless the user chose weekly).
			step := 1
			if mapping.Interval == 7 {
				step = 7
			}
			obs = append(obs, observation{line: r.Line, day: index * step, count: count})
			continue
		}
		dateCell := ""
		if *mapping.DateColumn < len(r.Cells) {
			dateCell = r.Cells[*mapping.DateColumn]
		}
		trimmed := strings.TrimSpace(dateCell)
		asNumber := -1
		if allDigits(trimmed) {
			if n, err := strconv.Atoi(trimmed); err == nil {
				asNumber = n
			}
		}
		var day int
		isNumberDay := asNumber >= 0 && len(trimmed) != 4
		okDay := true
		if isNumberDay {
			day = asNumber
		} else {
			day, okDay = ParseDateToDay(dateCell)
		}
		if !okDay {
			dateFailures++
			if dateFailures <= 5 {
				probs.add(SeverityError, lineRef(r.Line), fmt.Sprintf("\"%s\" is not a recognised date (use YYYY-MM-DD, YYYY/MM/DD or M/D/YYYY) or day number.", dateCell))
			}
			continue
		}
		o := observation{line: r.Line, day: day, count: count}
		if asNumber < 0 { // a calendar date (the JavaScript version also treats a 4-digit number as a date that failed to parse)
			iso := DayToIso(day)
			o.date = &iso
		}
		obs = append(obs, o)
	}
	if dateFailures > 5 {
		probs.add(SeverityError, nil, fmt.Sprintf("%d more rows have unrecognised dates.", dateFailures-5))
	}
	if probs.hasError() {
		return fail()
	}
	if len(obs) == 0 {
		probs.add(SeverityError, nil, "No usable rows were found.")
		return fail()
	}
	// Order and duplicates.
	sorted := true
	for i := 1; i < len(obs); i++ {
		sorted = sorted && obs[i].day >= obs[i-1].day
	}
	if !sorted {
		sort.SliceStable(obs, func(i, j int) bool { return obs[i].day < obs[j].day })
		probs.add(SeverityWarning, nil, "Rows were not in date order; they were sorted by date.")
	}
	for i := 1; i < len(obs); i++ {
		if obs[i-1].day == obs[i].day {
			probs.add(SeverityError, lineRef(obs[i].line), fmt.Sprintf("Duplicate date: lines %d and %d have the same date. Remove or merge one.", obs[i-1].line, obs[i].line))
		}
	}
	if probs.hasError() {
		return fail()
	}
	if len(obs) < 5 {
		probs.add(SeverityError, nil, fmt.Sprintf("Only %d usable observations; at least 5 are needed to fit anything.", len(obs)))
		return fail()
	}
	if len(obs) < 8 {
		probs.add(SeverityWarning, nil, fmt.Sprintf("Only %d observations: the fit will be very uncertain.", len(obs)))
	}
	allZero := true
	for _, o := range obs {
		allZero = allZero && o.count == 0
	}
	if allZero {
		probs.add(SeverityError, nil, "Every count is zero; there is nothing to fit.")
		return fail()
	}
	// Daily or weekly?
	gaps := make([]int, 0, len(obs)-1)
	for i := 1; i < len(obs); i++ {
		gaps = append(gaps, obs[i].day-obs[i-1].day)
	}
	interval := mapping.Interval
	if interval == 0 {
		sortedGaps := append([]int(nil), gaps...)
		sort.Ints(sortedGaps)
		median := 1
		if len(sortedGaps) > 0 {
			median = sortedGaps[len(sortedGaps)/2]
		}
		switch median {
		case 1:
			interval = 1
		case 7:
			interval = 7
		default:
			probs.add(SeverityError, nil, fmt.Sprintf("The typical gap between rows is %d days, so I cannot tell if the data is daily or weekly. Choose \"daily\" or \"weekly\" manually.", median))
			return fail()
		}
		kind, plural := "weekly", "s"
		if interval == 1 {
			kind = "daily"
		}
		if median == 1 {
			plural = ""
		}
		probs.add(SeverityInfo, nil, fmt.Sprintf("Detected %s data (typical gap %d day%s).", kind, median, plural))
	}
	irregular := 0
	smallest := 0
	for _, g := range gaps {
		if g != interval {
			irregular++
		}
		if g < interval && (smallest == 0 || g < smallest) {
			smallest = g
		}
	}
	if irregular > 0 {
		unit := "days"
		if interval == 1 {
			unit = "day"
		}
		if smallest > 0 {
			probs.add(SeverityError, nil, fmt.Sprintf("Some rows are closer together (%d day) than the %d-day interval; the intervals would overlap. Check the dates or the interval setting.", smallest, interval))
		} else {
			plural, verb := "s", "are"
			if irregular == 1 {
				plural, verb = "", "is"
			}
			_ = verb
			probs.add(SeverityWarning, nil, fmt.Sprintf("%d gap%s between rows are longer than %d %s (missing observations); they are left out, not filled in.", irregular, plural, interval, unit))
		}
	}
	if probs.hasError() {
		return fail()
	}
	first := obs[0].day
	series := sim.ObservedSeries{Label: label, IntervalDays: interval}
	for _, o := range obs {
		series.Counts = append(series.Counts, o.count)
		series.EndDays = append(series.EndDays, float64(o.day-first+interval)) // model day 0 = start of the first interval
	}
	if mapping.DateColumn != nil {
		for _, o := range obs {
			if o.date != nil {
				series.Dates = append(series.Dates, *o.date)
			} else {
				series.Dates = append(series.Dates, strconv.Itoa(o.day))
			}
		}
	}
	return BuildResult{OK: true, Series: &series, Problems: probs}
}

// TrimSeries keeps observations from index from to index to (inclusive); model day 0 moves to the start of the first kept interval.
func TrimSeries(s sim.ObservedSeries, from, to int) sim.ObservedSeries {
	lo := max(0, min(from, to))
	hi := min(len(s.Counts)-1, max(from, to))
	offset := s.EndDays[lo] - float64(s.IntervalDays)
	out := s
	out.Counts = append([]float64(nil), s.Counts[lo:hi+1]...)
	out.EndDays = make([]float64, 0, hi-lo+1)
	for _, d := range s.EndDays[lo : hi+1] {
		out.EndDays = append(out.EndDays, d-offset)
	}
	if s.Dates != nil {
		out.Dates = append([]string(nil), s.Dates[lo:hi+1]...)
	}
	return out
}

// ImportResult is everything the import dialog needs.
type ImportResult struct {
	BuildResult
	Table   ParsedCsv     `json:"table"`
	Mapping ColumnMapping `json:"mapping"`
}

// ImportCsvText parses text, suggests columns, and builds the series in one step.
func ImportCsvText(text, label string) ImportResult {
	table := ParseCsvText(text)
	mapping := SuggestMapping(table)
	return ImportResult{BuildResult: BuildSeries(table, mapping, label), Table: table, Mapping: mapping}
}
