// Package timeline turns matched declarations into the one ordered list that
// is this tool's answer, and renders it. Nothing here does I/O.
package timeline

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/iwamot/eolwhen/internal/decl"
)

// Finding is one declaration placed on the timeline: what it names, which
// release cycle it falls in, and the day that cycle goes out of support.
//
// The rest is what the row was worked out from. A row is a claim about
// somebody else's software, arrived at through a name table, a purl, a
// codename or an ordering of cycles, and what a reader deciding whether to
// act on it needs is a way to take it apart rather than take it on trust.
type Finding struct {
	Product string
	Cycle   string
	// Version is the version read from the line, which the cycle no longer
	// shows: 2.7.18 and 2.7.9 are both python 2.7, and the line is what says
	// which one is there to change.
	Version string
	// Matched is how the declaration's name reached this product, and Dated
	// is where the day came from. Page is upstream's own page for the
	// product, to check the row against.
	Matched string
	Dated   string
	Page    string
	EOL     time.Time
	Source  decl.Source
	// Later are the cycles of the product newer than this one, oldest
	// first, which is where Upgrade looks for the nearest one still
	// supported.
	Later []Successor
}

// Successor is a cycle newer than the one a finding fell in, with what
// upstream says about its end: a day, or no day and whether support has
// ended anyway.
type Successor struct {
	Cycle string
	EOL   time.Time
	Dated bool
	Ended bool
}

// Upgrade names the oldest cycle newer than an expired finding's that is
// still supported, which is how far the line has to move to be supported
// again. It answers only for a finding whose support has ended: one still
// ahead has nothing to move to yet.
//
// Newer is the point. An older cycle can outlive a newer one — an LTS line
// kept up after the release that followed it went out of support — and
// moving a line back to it is not what the row is asking for. And a product
// whose cycles are words has none newer, since words have no order: the
// runner images name theirs macos-15 and ubuntu-24.04, and the oldest
// supported of those is not where an ubuntu job goes next.
func Upgrade(now time.Time, f Finding) (string, bool) {
	if !Past(now, f) {
		return "", false
	}
	for _, s := range f.Later {
		if s.Dated && day(s.EOL).After(day(now)) || !s.Dated && !s.Ended {
			return s.Cycle, true
		}
	}
	return "", false
}

// How a declaration's name reached its product. A name table, a registry
// and a codename are three different kinds of answer, and they are not
// equally close to the declaration: a file naming python says which software
// it means, while a Gemfile naming rails means Ruby on Rails only because
// upstream publishes pkg:gem/rails for it.
const (
	ByName     = "name"
	ByAlias    = "alias"
	ByPackage  = "package"
	ByImage    = "image"
	ByCodename = "codename"
)

// Where a row's date came from. A cycle endoflife.date has dated answers for
// itself; a version older than every cycle it tracks has no date of its own,
// and the row carries the day the oldest tracked cycle ended, which support
// for anything older had already run out by. The second is an upper bound
// worked out from an ordering rather than a published day, and the two are
// not the same claim even though they print the same way.
const (
	DatedByCycle     = "cycle"
	DatedByPredating = "predates"
)

// below is what marks a cycle name as standing for everything under the
// oldest one tracked rather than for a cycle upstream published.
const below = "<"

// PredatingCycle names the cycle a version below everything tracked falls
// in, and OldestCycle reads the name back. They sit together because the
// shape of that name is a convention and not a contract: what a caller
// reading the document is owed is the Dated field, which says the same
// thing without a caller having to take a string apart — and having to,
// since Go writes < escaped and a caller looking for the character finds
// < or nothing. Here it is the two sides of one convention, so the
// place that decides the shape is the place that depends on it.
func PredatingCycle(oldest string) string { return below + oldest }

// OldestCycle is the cycle a predating row's day came from.
func OldestCycle(cycle string) string { return strings.TrimPrefix(cycle, below) }

// What names the software and cycle, as one column.
func (f Finding) What() string { return f.Product + " " + f.Cycle }

// Undated is a declaration that reached a release cycle endoflife.date has
// given no end date. The line was read and the cycle was found; only the
// date is missing.
//
// There are two ways to be here and they are opposite. Support has not been
// dated yet, which is what a directory running current versions looks like
// and is nothing to do. Or upstream says support has ended and published no
// date for it, which is everything to do and still has no day to put on a
// timeline. The two are kept in separate lists for that reason, and
// --verbose says which lines were which.
type Undated struct {
	Product string
	Cycle   string
	Source  decl.Source
}

// Days is how many days away the end of support is, as of now: negative
// once it has passed, positive while it is ahead.
//
// Both are reduced to a calendar day first, each in its own reckoning: the
// end-of-life date carries no zone because endoflife.date publishes a date
// and not a moment, and now is counted on the calendar of whoever is asking.
// Anything else puts a date and a number that disagree on the same row —
// east of Greenwich, a cycle ending on the day shown would read as a day
// away for the first hours of it.
func Days(now time.Time, f Finding) int {
	return int(day(f.EOL).Sub(day(now)) / (24 * time.Hour))
}

// day drops everything below the date, keeping the year, month, and day as
// they read in whatever zone t carries.
func day(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// Past reports whether support has already ended. The end-of-life date is
// the first day without support, so a finding due today is already past.
func Past(now time.Time, f Finding) bool { return Days(now, f) <= 0 }

// Sorted is the list ordered by the day itself, oldest first, so the most overdue
// reads at the top and the timeline runs in one direction. Findings sharing
// a day are ordered by what they name, then by where they were found, so the
// output does not move between runs — and so the places a row lists read
// down the directory in one direction too.
//
// Where they were found is compared as a path and then as a number, because
// a Dockerfile that names the same image in four stages would otherwise put
// line 8 after line 62.
func Sorted(fs []Finding) []Finding {
	return slices.SortedStableFunc(slices.Values(fs), func(a, b Finding) int {
		return cmp.Or(a.EOL.Compare(b.EOL), cmp.Compare(a.What(), b.What()), a.Source.Compare(b.Source))
	})
}

// Within drops findings further ahead than d. Past findings are always kept:
// the window narrows what is coming, never what has already expired.
func Within(fs []Finding, now time.Time, d time.Duration) []Finding {
	limit := int(d / (24 * time.Hour))
	var out []Finding
	for _, f := range fs {
		if Past(now, f) || Days(now, f) <= limit {
			out = append(out, f)
		}
	}
	return out
}

// Counts reports how many findings are behind and ahead, which is what the
// exit code is made of.
func Counts(fs []Finding, now time.Time) (past, future int) {
	for _, f := range fs {
		if Past(now, f) {
			past++
		} else {
			future++
		}
	}
	return past, future
}

// Distance renders how far off the end of support is, for the first column.
//
// The sign says which side of today a date falls on, so the day it lands on
// carries none: +0d reads as still to come, for something that has already
// arrived.
func Distance(now time.Time, f Finding) string {
	d := Days(now, f)
	if d == 0 {
		return "0d"
	}
	return fmt.Sprintf("%+dd", d)
}

// Table renders the findings as aligned columns: the signed distance in
// days, the day itself, what it names, and every place it was declared.
// There is no header, so every line of stdout is a finding and awk can read
// the columns without skipping one.
//
// An expired row also says where to move: the oldest newer cycle still
// supported, as → 3.11 after what it names. The column is there only when
// some row has one, so a table with nothing expired reads as it did before
// the column existed, and a row with nothing to move to leaves it blank.
//
// One row is one release cycle, however many lines declared it. What the
// reader has to deal with is that Debian 11 stops getting security fixes,
// and a multi-stage Dockerfile naming the same base three times is one thing
// to deal with and not three; the places follow as the list of what to go
// and change.
func Table(fs []Finding, now time.Time) string {
	rows := make([]row, 0, len(fs))
	for _, group := range fold(fs) {
		rows = append(rows, rowOf(group, now))
	}
	width := widths(rows)
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(line(r, width))
	}
	return b.String()
}

// row is what the table says of one cycle: the columns that are aligned, and
// the places, which end the line.
type row struct {
	columns [4]string
	where   string
}

// rowOf is the row of the findings of one cycle.
func rowOf(group []Finding, now time.Time) row {
	if len(group) == 0 {
		return row{}
	}
	f := group[0]
	to := ""
	if c, ok := Upgrade(now, f); ok {
		to = "→ " + c
	}
	return row{
		columns: [4]string{Distance(now, f), f.EOL.Format(time.DateOnly), f.What(), to},
		where:   sources(group),
	}
}

// widths is how wide each column has to be. fmt pads by code points, so they
// are counted the same way: the arrow is one character on the screen and
// three bytes.
func widths(rows []row) [4]int {
	var out [4]int
	for _, r := range rows {
		for i, text := range r.columns {
			out[i] = max(out[i], utf8.RuneCountInString(text))
		}
	}
	return out
}

// line is a row with its columns padded, the first to the left and the others
// to the right. The last is left out where no row has one.
func line(r row, width [4]int) string {
	c := r.columns
	out := fmt.Sprintf("%*s  %-*s  %-*s  ", width[0], c[0], width[1], c[1], width[2], c[2])
	if width[3] > 0 {
		out += fmt.Sprintf("%-*s  ", width[3], c[3])
	}
	return out + r.where + "\n"
}

// fold groups the findings that name the same release cycle, keeping the
// order they were sorted into: the first of a cycle is where its row goes.
// A cycle settles its own end date, so everything a group holds shares a
// day as well as a name.
func fold(fs []Finding) [][]Finding {
	var out [][]Finding
	at := map[string]int{}
	for _, f := range fs {
		k := f.What()
		if i, seen := at[k]; seen {
			out[i] = append(out[i], f)
			continue
		}
		at[k] = len(out)
		out = append(out, []Finding{f})
	}
	return out
}

// sources renders where a cycle was declared: every place, in the order they
// were sorted into, with a file named once however many of its lines
// declared it. A multi-stage Dockerfile reads as Dockerfile:2,22,34 rather
// than three times over, which is what keeps the list short enough to be
// read where it matters most — the repository declaring one base image
// everywhere.
func sources(fs []Finding) string {
	var out []string
	for _, p := range places(fs) {
		out = append(out, p.text())
	}
	return strings.Join(out, ", ")
}

// place is a file and the lines of it that declare one cycle.
type place struct {
	file  string
	lines []string
}

// places is where findings were declared, a file named once. One with no
// meaningful line to point at has none, and a line declaring the same cycle
// twice is still the one line.
func places(fs []Finding) []place {
	var out []place
	at := map[string]int{}
	for _, f := range fs {
		i, seen := at[f.Source.File]
		if !seen {
			i = len(out)
			at[f.Source.File] = i
			out = append(out, place{file: f.Source.File})
		}
		line := strconv.Itoa(f.Source.Line)
		if f.Source.Line != 0 && !slices.Contains(out[i].lines, line) {
			out[i].lines = append(out[i].lines, line)
		}
	}
	return out
}

// text is a place as a row has it.
func (p place) text() string {
	if len(p.lines) == 0 {
		return p.file
	}
	return p.file + ":" + strings.Join(p.lines, ",")
}

// Report is one run's whole answer, as the document renders it.
type Report struct {
	Directory  string
	Findings   []Finding
	Unreadable []decl.Unreadable
	// Hidden is how many findings a window kept out of Findings.
	Hidden int
	// Moving are the lines that follow the newest release by design. Like
	// Untracked and Undated, they are filled only when they were asked for.
	Moving []decl.Unreadable
	// Untracked and Undated are filled only when they were asked for. Both
	// are declarations with no date to place — software endoflife.date has
	// no policy for, and cycles it has not dated yet — and a tool list holds
	// enough of the first to bury the answer.
	Untracked []decl.Decl
	Undated   []Undated
	// Ended are the cycles upstream says are out of support without saying
	// when. They earn no row, having no date, but they are not news the
	// reader has to ask for, so unlike the three above they are always
	// filled.
	Ended []Undated
	// Skipped are the files that were recognized and read nothing from.
	// Every other list here holds declarations; this one holds the files
	// whose declarations were never reached, which is what says an empty
	// answer is short rather than complete. Like Ended it is always filled,
	// because the count of it is said in words whether or not it was asked
	// for.
	Skipped []decl.Skipped
}

type document struct {
	Directory  string       `json:"directory"`
	Findings   []entry      `json:"findings"`
	Unreadable []unreadable `json:"unreadable"`
	Hidden     int          `json:"hidden"`
	Moving     []unreadable `json:"moving"`
	Untracked  []untracked  `json:"untracked"`
	Undated    []undated    `json:"undated"`
	Ended      []undated    `json:"ended"`
	Skipped    []skipped    `json:"skipped"`
}

// skipped names a file that was read nothing from, and why. It carries no
// line: the whole of the file was set aside, and the line a parser stopped
// on is not where the reader has to go. The reasons are the closed set decl
// declares, so a caller tells one from another without reading the prose.
type skipped struct {
	Source string `json:"source"`
	Reason string `json:"reason"`
}

type untracked struct {
	Source  string `json:"source"`
	Product string `json:"product"`
	Version string `json:"version"`
}

// undated names the cycle the version reached, which is the line to watch
// for a date, rather than the version as it was written.
type undated struct {
	Source  string `json:"source"`
	Product string `json:"product"`
	Cycle   string `json:"cycle"`
}

func cycleOf(u Undated) undated {
	return undated{
		Source:  u.Source.String(),
		Product: u.Product,
		Cycle:   u.Cycle,
	}
}

// entry is one declaration's row. Beside the answer it carries what the
// answer was worked out from, so that a caller reading the document can tell
// a published date from one carried over, and a product reached by its own
// name from one reached through a registry.
type entry struct {
	Product string `json:"product"`
	Cycle   string `json:"cycle"`
	Version string `json:"version"`
	EOL     string `json:"eol"`
	Days    int    `json:"days"`
	Past    bool   `json:"past"`
	Matched string `json:"matched"`
	Dated   string `json:"dated"`
	Link    string `json:"link"`
	Source  string `json:"source"`
	// Upgrade is the cycle the table's arrow names, and null where the
	// table leaves it blank: support has not ended, or nothing newer is
	// supported.
	Upgrade *string `json:"upgrade"`
}

// unreadable carries the product apart from the text when the file named
// them apart, and an empty product when the text is the whole of what was
// written, as with an image reference.
type unreadable struct {
	Source  string `json:"source"`
	Product string `json:"product"`
	Text    string `json:"text"`
	Reason  string `json:"reason"`
}

func lineOf(u decl.Unreadable) unreadable {
	return unreadable{
		Source:  u.Source.String(),
		Product: u.Product,
		Text:    u.Text,
		Reason:  u.Reason,
	}
}

func entryOf(f Finding, now time.Time) entry {
	var upgrade *string
	if c, ok := Upgrade(now, f); ok {
		upgrade = &c
	}
	return entry{
		Product: f.Product,
		Cycle:   f.Cycle,
		Version: f.Version,
		EOL:     f.EOL.Format(time.DateOnly),
		Days:    Days(now, f),
		Past:    Past(now, f),
		Matched: f.Matched,
		Dated:   f.Dated,
		Link:    f.Page,
		Source:  f.Source.String(),
		Upgrade: upgrade,
	}
}

func softwareOf(d decl.Decl) untracked {
	return untracked{
		Source:  d.Source.String(),
		Product: d.Product,
		Version: d.Version,
	}
}

// JSON renders the same answer as one document. Everything the table needs
// said in words on stderr is a field here instead, so a caller reading the
// document is owed nothing it cannot see.
func JSON(r Report, now time.Time) string {
	// The document holds only strings, numbers, and booleans, so Marshal
	// cannot fail.
	b, _ := json.MarshalIndent(documentOf(r, now), "", "  ")
	return string(b) + "\n"
}

// documentOf is a report as the document has it. A list nothing is in is an
// empty one, never null.
func documentOf(r Report, now time.Time) document {
	doc := document{
		Directory:  r.Directory,
		Findings:   []entry{},
		Unreadable: []unreadable{},
		Hidden:     r.Hidden,
		Moving:     []unreadable{},
		Untracked:  []untracked{},
		Undated:    []undated{},
		Ended:      []undated{},
		Skipped:    []skipped{},
	}
	for _, f := range r.Findings {
		doc.Findings = append(doc.Findings, entryOf(f, now))
	}
	for _, u := range r.Unreadable {
		doc.Unreadable = append(doc.Unreadable, lineOf(u))
	}
	for _, u := range r.Moving {
		doc.Moving = append(doc.Moving, lineOf(u))
	}
	for _, d := range r.Untracked {
		doc.Untracked = append(doc.Untracked, softwareOf(d))
	}
	for _, u := range r.Undated {
		doc.Undated = append(doc.Undated, cycleOf(u))
	}
	for _, u := range r.Ended {
		doc.Ended = append(doc.Ended, cycleOf(u))
	}
	for _, s := range r.Skipped {
		doc.Skipped = append(doc.Skipped, skipped{Source: s.File, Reason: s.Reason})
	}
	return doc
}
