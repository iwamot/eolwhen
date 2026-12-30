package main

import (
	"errors"
	"fmt"
	"io/fs"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/iwamot/eolwhen/internal/catalog"
	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/period"
	"github.com/iwamot/eolwhen/internal/resolve"
	"github.com/iwamot/eolwhen/internal/timeline"
)

// Exit codes. 1 and 2 are both answers, not errors, and they are separate
// because the next step differs: something has already expired and needs
// work now, or nothing has and there is only a date to put in the calendar.
const (
	exitNone    = 0
	exitPast    = 1
	exitFuture  = 2
	exitUsage   = 3
	exitCatalog = 4
)

const devVersion = "0.0.0-dev"

type cliArgs struct {
	showHelp         bool
	showVersion      bool
	showInstructions bool
	dir              string
	dirGiven         bool
	within           time.Duration
	withinSet        bool
	withinText       string
	asJSON           bool
	verbose          bool
}

// parseArgs reads the command line.
func parseArgs(argv []string) (cliArgs, error) {
	a := cliArgs{dir: "."}
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" {
			// Everything after "--" is the directory, even one that starts
			// with "-".
			return directories(a, argv[i+1:])
		}
		var err error
		switch {
		case arg == "--within" && i+1 >= len(argv):
			return cliArgs{}, errors.New("--within needs a value")
		case arg == "--within":
			i++
			a, err = window(a, argv[i])
		case strings.HasPrefix(arg, "-"):
			a, err = option(a, arg)
		default:
			a, err = directory(a, arg)
		}
		if err != nil {
			return cliArgs{}, err
		}
	}
	return a, nil
}

// option is the arguments with an option that takes no value.
func option(a cliArgs, arg string) (cliArgs, error) {
	out := a
	switch arg {
	case "-h", "--help":
		out.showHelp = true
	case "-v", "--version":
		out.showVersion = true
	case "--instructions":
		out.showInstructions = true
	case "--json":
		out.asJSON = true
	case "--verbose":
		out.verbose = true
	default:
		return cliArgs{}, fmt.Errorf("unknown flag %q; run `eolwhen --help` for the options", arg)
	}
	return out, nil
}

// window is the arguments with the value of --within.
func window(a cliArgs, value string) (cliArgs, error) {
	d, err := period.Parse(value)
	if err != nil {
		return cliArgs{}, fmt.Errorf("--within: %w", err)
	}
	out := a
	out.within, out.withinSet, out.withinText = d, true, value
	return out, nil
}

// directory is the arguments with the directory to read, which is given once.
func directory(a cliArgs, dir string) (cliArgs, error) {
	if a.dirGiven {
		return cliArgs{}, fmt.Errorf("one directory per run, got %q and %q; loop in the shell to cover several", a.dir, dir)
	}
	out := a
	out.dir, out.dirGiven = dir, true
	return out, nil
}

// directories is the arguments with every word a directory.
func directories(a cliArgs, dirs []string) (cliArgs, error) {
	for _, dir := range dirs {
		var err error
		if a, err = directory(a, dir); err != nil {
			return cliArgs{}, err
		}
	}
	return a, nil
}

// resolveVersion picks the most authoritative version string available.
//
// Priority:
//  1. injected (set via `-ldflags '-X main.version=...'` during a GoReleaser
//     build) when it differs from devVersion.
//  2. info.Main.Version when present and not "(devel)" or "" — this is what
//     `go install module@vX.Y.Z` records, even though ldflags don't apply.
//     Its leading "v" is dropped, so every way of installing prints the
//     version as GoReleaser and the Homebrew cask spell it.
//  3. injected (devVersion) as the final fallback.
func resolveVersion(injected string, info *debug.BuildInfo) string {
	if injected != devVersion {
		return injected
	}
	if info != nil {
		v := info.Main.Version
		if v != "" && v != "(devel)" {
			return strings.TrimPrefix(v, "v")
		}
	}
	return injected
}

// exitCode turns the answer into the code. Anything expired outranks
// anything merely coming, because that is the half that needs work now.
func exitCode(fs []timeline.Finding, now time.Time) int {
	past, future := timeline.Counts(fs, now)
	switch {
	case past > 0:
		return exitPast
	case future > 0:
		return exitFuture
	default:
		return exitNone
	}
}

// notes lists what the answer still owes the caller in words: the lines that
// could not be read, the files nothing could be read from, why an empty
// table is empty, and what a window hid. They go to stderr so stdout carries
// rows alone.
func notes(dir string, r resolve.Result, shown []timeline.Finding, sk []decl.Skipped, a cliArgs) []string {
	// A cycle upstream calls over is out of support whether or not the reader
	// asked for detail, which is the question they ran the tool with, so it is
	// said like a line that could not be read rather than kept back for
	// --verbose.
	out := slices.Concat(complaints(r.Unreadable), complaints(ended(r.Ended)))
	if a.verbose {
		out = append(out, details(r, shown, sk)...)
	}
	if why := closing(dir, r, len(shown), a.withinText); why != "" {
		out = append(out, why)
	}
	// A file that was read nothing from is the one thing an empty answer
	// cannot account for on its own: the directory may declare plenty this
	// run never saw, and the line above would say none of it. Only when
	// there is no row at all, because a run with rows has its answer and
	// the default output is where that answer has to stay short. --verbose
	// has already named each file above.
	if len(r.Findings) == 0 && !a.verbose {
		out = append(out, unreadNotes(sk, false)...)
	}
	return out
}

// complaints words the lines that could not be placed, each distinct one
// once.
func complaints(us []decl.Unreadable) []string {
	var out []string
	for _, u := range collapse(us) {
		out = append(out, complaint(u))
	}
	return out
}

// details words what --verbose asks for: what got no row, and how each row
// that was printed was reached.
func details(r resolve.Result, shown []timeline.Finding, sk []decl.Skipped) []string {
	// A line that follows the newest release is folded like any other: a
	// repository saying ubuntu-latest in nine workflows is saying one thing,
	// whether or not the reader asked to hear it.
	out := complaints(r.Moving)
	for _, u := range r.Undated {
		out = append(out, fmt.Sprintf("%s: %s %s has no end-of-life date yet", u.Source, u.Product, u.Cycle))
	}
	for _, d := range r.Untracked {
		out = append(out, fmt.Sprintf("%s: %s is not tracked by endoflife.date", d.Source, d.What()))
	}
	out = append(out, unreadNotes(sk, true)...)
	// Last, so that the rows a reader is about to see are explained next to
	// them rather than above everything else the run set aside. Only the rows
	// that were printed: a window hides what it hides, and explaining a row
	// nobody can see is noise.
	for _, f := range shown {
		out = append(out, evidence(f))
	}
	return out
}

// closing is the line that says why the table is empty, or what a window of
// the length within hid from it, and nothing where the table is the whole of
// the answer.
//
// The reader wants the line to answer the question they ran the tool with.
// Declarations that have no date to place mean there is nothing to do; a line
// that could not be read means the answer is short of what the directory
// declares, and the complaints above say which lines to go and look at.
//
// Something was read on every path here: answer says so apart when a
// directory declares nothing.
func closing(dir string, r resolve.Result, shown int, within string) string {
	switch {
	case len(r.Findings) > shown:
		return hidden(len(r.Findings)-shown, within)
	case len(r.Findings) > 0:
		return ""
	case len(r.Unreadable) > 0:
		return "nothing in " + dir + " could be placed on the timeline"
	case len(r.Ended) > 0:
		return "nothing declared in " + dir + " has a date to put on the timeline"
	case len(r.Undated) > 0:
		return "nothing declared in " + dir + " has an end-of-life date yet"
	case len(r.Moving) > 0:
		return "everything declared in " + dir + " follows the newest release, so there is no date to place"
	}
	return "nothing declared in " + dir + " is tracked by endoflife.date"
}

// unreadNotes words the files that were recognized and read nothing from:
// each of them when detail was asked for, and otherwise the count alone.
//
// The count is what says an answer may be short of what the directory
// declares, which is a different thing from the answer being empty. Which
// files they were is detail, and detail is what --verbose is.
func unreadNotes(sk []decl.Skipped, verbose bool) []string {
	if len(sk) == 0 {
		return nil
	}
	if !verbose {
		if len(sk) == 1 {
			return []string{"1 file was recognized and read nothing from; --verbose names it"}
		}
		return []string{fmt.Sprintf("%d files were recognized and read nothing from; --verbose names them", len(sk))}
	}
	out := make([]string, 0, len(sk))
	for _, s := range sk {
		out = append(out, fmt.Sprintf("%s: %s, so nothing in it was read", s.File, s.Reason))
	}
	return out
}

// hidden words what a window kept out. It counts declarations and not rows,
// because a row is a release cycle and the same cycle may be declared in
// several places; what was held back is those places.
func hidden(n int, within string) string {
	if n == 1 {
		return fmt.Sprintf("1 more declaration expires further out than %s; drop --within to see it", within)
	}
	return fmt.Sprintf("%d more declarations expire further out than %s; drop --within to see them", n, within)
}

// matchedBy words how a declaration's name reached its product. The set is
// the one resolve fills, and a product reached through a registry is worth
// saying out loud: a Gemfile naming rails is Ruby on Rails because upstream
// publishes pkg:gem/rails for it, which is a different kind of answer from
// a file that names python.
var matchedBy = map[string]string{
	timeline.ByName:     "matched by name",
	timeline.ByAlias:    "matched by an alias endoflife.date lists",
	timeline.ByPackage:  "matched by the package name upstream publishes",
	timeline.ByImage:    "matched by the image name upstream publishes",
	timeline.ByCodename: "matched by the codename of the release",
}

// evidence words how one row was arrived at: the version read from the
// line, the cycle it reached, how its name was answered, and where the day
// came from. A row is a claim about somebody else's software, worked out
// through a name table, a purl, a codename or an ordering of cycles, and
// this is what lets a reader take the claim apart instead of taking it on
// trust. The page at the end is where to check it.
func evidence(f timeline.Finding) string {
	line := fmt.Sprintf("%s: %s is %s, %s; %s",
		f.Source, f.Version, f.What(), matchedBy[f.Matched], dating(f))
	if f.Page != "" {
		line += " — " + f.Page
	}
	return line
}

// dating words where a row's date came from. A cycle endoflife.date has
// dated answers for itself. A version below every cycle it tracks has no
// date of its own, and the day on the row is the oldest tracked cycle's,
// which support for anything older had already run out by — an upper bound
// worked out from an ordering, and not a day anyone published for the
// version that was declared.
func dating(f timeline.Finding) string {
	if f.Dated == timeline.DatedByPredating {
		return fmt.Sprintf("no cycle covers it, so the date is the day %s ended, which support for anything older had run out by",
			timeline.OldestCycle(f.Cycle))
	}
	return "the date is that cycle's own"
}

// complaint words one line that could not be placed, with the count of the
// further places that said exactly the same thing. A file nothing could be
// read from has no text to quote, and the path is the whole of what there is
// to say about it.
func complaint(u repeated) string {
	line := fmt.Sprintf("%s: %s", u.Source, u.Reason)
	if what := u.What(); what != "" {
		line = fmt.Sprintf("%s: %s %s", u.Source, what, u.Reason)
	}
	if u.more > 0 {
		line += fmt.Sprintf(" (and %d more)", u.more)
	}
	return line
}

// infoText is what the options that ask about eolwhen itself print, or ""
// when none was given. One is answered per call: the help before the
// version, and the version before the instructions.
func infoText(a cliArgs, version string) string {
	switch {
	case a.showHelp:
		return helpText
	case a.showVersion:
		return version + "\n"
	case a.showInstructions:
		return instructionsText
	}
	return ""
}

// refusal is why a path cannot be read as a directory, or "" when it can,
// given whether the filesystem says it is one, or why it did not say.
func refusal(dir string, isDirectory bool, err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return dir + " does not exist; give a directory to read"
	case err != nil:
		return err.Error()
	case !isDirectory:
		return dir + " is not a directory; eolwhen reads a directory, not a file"
	}
	return ""
}

// output is what a run says, and the exit code it says it with.
type output struct {
	stdout string
	stderr string
	code   int
}

// said is notes as stderr carries them, each on a line that starts with the
// program's name.
func said(notes []string) string {
	var b strings.Builder
	for _, n := range notes {
		fmt.Fprintln(&b, "eolwhen:", n)
	}
	return b.String()
}

// failed is what a run that could not be carried out says, and the code that
// tells what has to be done about it.
func failed(reason string, code int) output {
	return output{stderr: said([]string{reason}), code: code}
}

// nothingDeclared is the answer for a directory nothing was declared in,
// which is an answer of its own. The files that were read nothing from are
// what says whether it is the whole of one, so they are said here as they
// are said anywhere else.
func nothingDeclared(a cliArgs, sk []decl.Skipped, now time.Time) output {
	notes := append([]string{"no version declarations in " + a.dir}, unreadNotes(sk, a.verbose)...)
	o := output{stderr: said(notes), code: exitNone}
	if a.asJSON {
		o.stdout = timeline.JSON(timeline.Report{Directory: a.dir, Skipped: sk}, now)
	}
	return o
}

// needsCatalog reports whether anything read has to be looked up: a
// declaration, or an unreadable line whose software is named and might turn
// out to be nothing endoflife.date tracks.
//
// A directory that declares nothing, or one whose every line was unreadable
// before any software was named — runs-on: ubuntu-latest in every workflow
// and not much else — has its answer already, and asking would only make it
// depend on the network.
func needsCatalog(ds []decl.Decl, us []decl.Unreadable) bool {
	if len(ds) > 0 {
		return true
	}
	for _, u := range us {
		if u.Product != "" {
			return true
		}
	}
	return false
}

// answer turns what was read into what the run says. Everything that decides
// it lives here, with the catalog handed in, so the whole path from a
// declaration to a row and an exit code is exercised without a request. The
// catalog may be the zero one when needsCatalog said nothing has to be looked
// up.
func answer(a cliArgs, c catalog.Catalog, ds []decl.Decl, us []decl.Unreadable, sk []decl.Skipped, now time.Time) output {
	if len(ds) == 0 && len(us) == 0 {
		return nothingDeclared(a, sk, now)
	}
	r := resolve.All(c, ds, us)
	r.Findings = timeline.Sorted(r.Findings)
	shown := shownOf(a, r.Findings, now)
	if a.asJSON {
		return output{stdout: timeline.JSON(reportOf(a, r, shown, sk), now), code: exitCode(shown, now)}
	}
	return output{
		stdout: timeline.Table(shown, now),
		stderr: said(notes(a.dir, r, shown, sk, a)),
		code:   exitCode(shown, now),
	}
}

// shownOf is the findings that are printed: those within the window, where
// one was asked for.
func shownOf(a cliArgs, fs []timeline.Finding, now time.Time) []timeline.Finding {
	if !a.withinSet {
		return fs
	}
	return timeline.Within(fs, now, a.within)
}

// reportOf is the answer as the document carries it.
//
// The cycles that ended without a date and the files read nothing from are
// said on stderr without being asked for, so they are carried here without
// being asked for: a caller reading the document is owed everything one
// reading the words would have been told.
func reportOf(a cliArgs, r resolve.Result, shown []timeline.Finding, sk []decl.Skipped) timeline.Report {
	doc := timeline.Report{
		Directory:  a.dir,
		Findings:   shown,
		Unreadable: r.Unreadable,
		Hidden:     len(r.Findings) - len(shown),
		Ended:      r.Ended,
		Skipped:    sk,
	}
	if a.verbose {
		doc.Moving, doc.Untracked, doc.Undated = r.Moving, r.Untracked, r.Undated
	}
	return doc
}

// repeated is one unreadable line together with how many further places said
// exactly the same thing.
type repeated struct {
	decl.Unreadable
	more int
}

// ended words a cycle upstream calls over as the complaint it is. It has no
// date and so no row, which is what a line that could not be read has in
// common with it, and saying both the same way is what lets one folding rule
// serve them both.
func ended(us []timeline.Undated) []decl.Unreadable {
	out := make([]decl.Unreadable, 0, len(us))
	for _, u := range us {
		out = append(out, decl.Unreadable{
			Source:  u.Source,
			Product: u.Product,
			Text:    u.Cycle,
			Reason:  "is out of support, with no date published",
		})
	}
	return out
}

// collapse folds identical complaints into one line each, keeping the place
// they were first seen. Nearly every workflow in a healthy repository says
// runs-on: ubuntu-latest, so a project with nine jobs would otherwise spend
// nine lines saying one thing; the reader wants to know it once, and grep
// finds the rest.
func collapse(us []decl.Unreadable) []repeated {
	var out []repeated
	at := map[string]int{}
	for _, u := range us {
		k := u.Product + "\x00" + u.Text + "\x00" + u.Reason
		if i, seen := at[k]; seen {
			out[i].more++
			continue
		}
		at[k] = len(out)
		out = append(out, repeated{Unreadable: u})
	}
	return out
}
