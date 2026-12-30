// Package pythonmanifest reads the packages a Python project declares: the
// dependencies of a pyproject.toml and the lines of a requirements.txt.
//
// What a package name reaches is settled elsewhere. This package says only
// that the line named a PyPI package, and the catalog answers through the
// purls upstream publishes: `django` is Django because endoflife.date says
// pkg:pypi/django, while the rest of a manifest is software it does not
// track. PyPI compares a name with its dashes, underscores and dots reduced
// to one, so a manifest may spell it any of those ways and the catalog
// answers to all of them.
//
// A requirement usually names a range rather than a version, and Python's
// are narrow: == names one version outright, and ~=4.2.0 and ==4.2.* each
// name one release cycle, which is how a requirements.txt is usually
// written.
//
// requires-python is read the same way, being the same kind of statement
// about the interpreter instead of a package. It is almost always written
// >=3.9 or the like, which names a floor and no ceiling and so names no
// cycle, and it is then set aside like any other requirement no one version
// answers.
package pythonmanifest

import (
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/pep440"
	"github.com/iwamot/eolwhen/internal/span"
)

// Ecosystem is the purl type a Python package name belongs to.
const Ecosystem = "pypi"

// unsettled is what is said about a requirement naming no one version, and
// hostDecides the same for the one that is not on a package.
//
// Not the lockfile the other manifests are told to blame: a requirements.txt
// is often the whole of what a project pins, with nothing beside it to hold
// the answer. And which interpreter a project runs on is whatever the
// machine has, which is not an install's answer either.
const (
	unsettled   = "names no single version here, so what gets installed decides which one"
	hostDecides = "names no single version here, so whatever the host has decides which one"
)

// reason says which of the two a requirement gets.
func reason(runtime bool) string {
	if runtime {
		return hostDecides
	}
	return unsettled
}

// ecosystemOf says where a name is looked up: among the purls of a registry,
// or among the catalog's own names, which is where a runtime is answered.
func ecosystemOf(runtime bool) string {
	if runtime {
		return ""
	}
	return Ecosystem
}

// Matches reports whether a file is one of the manifests this reads.
//
// A requirements file is named by convention rather than by a rule, and
// there are two conventions: a name beginning with requirements, and a
// requirements directory of them, which pip-tools projects keep beside a
// pyproject.toml.
func Matches(path string) bool {
	name := filepath.Base(path)
	if name == "pyproject.toml" {
		return true
	}
	if !strings.HasSuffix(name, ".txt") {
		return false
	}
	return strings.HasPrefix(name, "requirements") ||
		filepath.Base(filepath.Dir(path)) == "requirements"
}

// Extract reads one manifest. A requirements.txt is read line by line and
// has no parse to fail; a pyproject.toml is TOML and may not be TOML yet.
func Extract(path string, data []byte) ([]decl.Decl, []decl.Unreadable, string) {
	if filepath.Base(path) == "pyproject.toml" {
		return pyprojectToml(path, data)
	}
	ds, us := read(path, requirementsTxt(data))
	return ds, us, ""
}

// pyprojectToml reads a pyproject.toml, which may declare its dependencies
// either way, and a project moving from one to the other has both for a while.
// Each way is read against a struct of its own, so each has a mismatch of its
// own to meet, and either one sets the whole file aside: half a file is not
// half a set of declarations.
func pyprojectToml(path string, data []byte) ([]decl.Decl, []decl.Unreadable, string) {
	entries, skipped := pyproject(data)
	if skipped != "" {
		return nil, nil, skipped
	}
	poetryDs, poetryUs, skipped := readPoetry(path, data)
	if skipped != "" {
		return nil, nil, skipped
	}
	ds, us := read(path, entries)
	return append(ds, poetryDs...), append(us, poetryUs...), ""
}

// entry is one requirement the file wrote, and the line it sits on.
//
// runtime says the requirement is on the interpreter rather than on a
// package, which is what requires-python is. The catalog answers a runtime
// by name, as it does for a .python-version, and no purl is involved.
type entry struct {
	text    string
	line    int
	runtime bool
}

// read turns the requirements a file wrote into declarations. Which file
// they came from no longer matters here: PEP 508 is the same grammar in a
// pyproject.toml and a requirements.txt.
func read(path string, entries []entry) ([]decl.Decl, []decl.Unreadable) {
	var ds []decl.Decl
	var us []decl.Unreadable
	for _, e := range entries {
		name, specifier, ok := requirement(e.text)
		if !ok {
			continue
		}
		allowed, ok := pep440.Allows(specifier)
		d, u := placed(path, asked{name: name, text: strings.TrimSpace(specifier), line: e.line, runtime: e.runtime}, allowed, ok)
		ds = append(ds, d...)
		us = append(us, u...)
	}
	return ds, us
}

// asked is what a manifest asks for: a package, or a runtime, and the version
// of it as written.
type asked struct {
	name    string
	text    string
	line    int
	runtime bool
}

// placed is a requirement as a declaration, given the range it allows, or as
// one whose version something else settles where it names no range.
func placed(path string, a asked, allowed span.Span, ok bool) ([]decl.Decl, []decl.Unreadable) {
	ecosystem := ecosystemOf(a.runtime)
	src := decl.Source{File: path, Line: a.line}
	if !ok {
		return nil, []decl.Unreadable{{
			Source:    src,
			Ecosystem: ecosystem,
			Product:   a.name,
			Text:      a.text,
			Reason:    reason(a.runtime),
			Moving:    true,
		}}
	}
	return []decl.Decl{{
		Ecosystem: ecosystem,
		Product:   a.name,
		Version:   a.text,
		Allows:    allowed,
		Source:    src,
	}}, nil
}

// requirementsTxt reads the requirements a pip requirements file lists.
//
// A line may be an option rather than a requirement — another file to
// include with -r, an editable install with -e, a hash to check — and pip
// tells them apart by the dash they start with. A requirement may carry
// options after it on the same line, which the same dash ends.
func requirementsTxt(data []byte) []entry {
	var out []entry
	for i, raw := range strings.Split(string(data), "\n") {
		if text := requirementOn(raw); text != "" {
			out = append(out, entry{text: text, line: i + 1})
		}
	}
	return out
}

// requirementOn is the requirement a line of a requirements file holds, or
// nothing where it holds none.
func requirementOn(line string) string {
	line, _, _ = strings.Cut(line, "#")
	// A backslash continues a line, and what it carries onto the next one is
	// the requirement's options in every file that writes them — a hash to
	// check — rather than more of the requirement.
	line = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), "\\"))
	line, _, _ = strings.Cut(line, " --")
	if strings.HasPrefix(line, "-") {
		return ""
	}
	return strings.TrimSpace(line)
}

// tables are the members of a pyproject.toml that hold requirements written
// as PEP 508 strings: what the project needs, what its extras need, and what
// its dependency groups need. A group holds what a project needs to develop,
// which goes out of support the same way.
type tables struct {
	Project project          `toml:"project"`
	Groups  map[string][]any `toml:"dependency-groups"`
}

// project is the table of a pyproject.toml that says what the project is.
type project struct {
	Dependencies []string            `toml:"dependencies"`
	Optional     map[string][]string `toml:"optional-dependencies"`
	Python       string              `toml:"requires-python"`
}

// pyproject reads the requirements a pyproject.toml declares.
//
// The file is parsed for what it says and then scanned for where it said it,
// the TOML reader having no line numbers in it. A requirement that cannot be
// located keeps the file without a line, which is the worst the scan can do;
// it never changes what was read.
func pyproject(data []byte) ([]entry, string) {
	var doc tables
	if _, err := toml.Decode(string(data), &doc); err != nil {
		// The tool that owns the file reports a broken one better than this
		// one can, and half a file is not half a set of declarations.
		return nil, tomlReason(err)
	}
	return written(doc, data), ""
}

// written is the requirements a pyproject.toml holds, each with the line it
// is found on.
func written(doc tables, data []byte) []entry {
	var out []entry
	if spec := strings.TrimSpace(doc.Project.Python); spec != "" {
		// requires-python writes the specifier on its own, and what it
		// specifies is the interpreter, so it is read as the requirement on
		// python that it means.
		out = append(out, entry{
			text:    "python " + spec,
			line:    linesOf(data, []string{"requires-python"})[0],
			runtime: true,
		})
	}
	texts := slices.Concat(lists(doc)...)
	for i, line := range linesOf(data, texts) {
		out = append(out, entry{text: texts[i], line: line})
	}
	return out
}

// lists gathers the requirement lists: what the project needs, then what its
// extras need, then its groups. A mapping has no order of its own, so its
// keys are sorted and a file read twice is read the same way round. Where
// each requirement sits is carried by the line found for it, which is what
// the reader is sent to.
func lists(doc tables) [][]string {
	out := [][]string{doc.Project.Dependencies}
	for _, key := range slices.Sorted(maps.Keys(doc.Project.Optional)) {
		out = append(out, doc.Project.Optional[key])
	}
	for _, key := range slices.Sorted(maps.Keys(doc.Groups)) {
		out = append(out, ownIn(doc.Groups[key]))
	}
	return out
}

// ownIn is the requirements a dependency group writes itself. A member that is
// a table includes another group, which is read where it is written.
func ownIn(group []any) []string {
	var out []string
	for _, member := range group {
		if text, ok := member.(string); ok {
			out = append(out, text)
		}
	}
	return out
}

// linesOf finds the line each requirement was written on, 0 for one that
// cannot be found.
//
// Two lists may ask for the same package, and each asks on a line of its
// own, so the second search starts past the first answer. Two requirements
// may equally share a line, an array being allowed to sit on one, so the
// search is kept per requirement rather than per line.
func linesOf(data []byte, texts []string) []int {
	lines := strings.Split(string(data), "\n")
	from := map[string]int{}
	out := make([]int, 0, len(texts))
	for _, text := range texts {
		line := lineBelow(lines, text, from[text])
		if line > 0 {
			from[text] = line
		}
		out = append(out, line)
	}
	return out
}

// lineBelow is the first line a requirement is written on below the ones
// already passed, counted from 1, and 0 when there is none.
//
// A requirement is looked for in its quotes first: one may be the start of
// another, as ansible is of ansible-lint. One the file writes with an escape
// is not found that way, and is looked for as it reads.
func lineBelow(lines []string, text string, passed int) int {
	passed = min(max(passed, 0), len(lines))
	quoted := func(line string) bool {
		return strings.Contains(line, `"`+text+`"`) || strings.Contains(line, "'"+text+"'")
	}
	if i := slices.IndexFunc(lines[passed:], quoted); i >= 0 {
		return passed + i + 1
	}
	if i := slices.IndexFunc(lines[passed:], func(line string) bool { return strings.Contains(line, text) }); i >= 0 {
		return passed + i + 1
	}
	return 0
}

// tomlReason tells a file that is not TOML from one that is TOML and does
// not hold what it is read for. The decoder answers the first with a parse
// error and the second with a mismatch against the struct it was handed, and
// the two are different things for a reader to go and see.
func tomlReason(err error) string {
	if _, ok := errors.AsType[toml.ParseError](err); ok {
		return decl.NotTOML
	}
	return decl.Shape
}
