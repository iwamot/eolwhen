// Package projectfile reads the target framework an MSBuild project file
// declares: the <TargetFramework> of a .csproj, .fsproj or .vbproj, and the
// <TargetFrameworkVersion> a project written before the SDK-style project
// existed spelled the same thing as.
//
// A target framework moniker is a runtime declaration and not a package
// one. net6.0 says the project runs on .NET 6 the way a .python-version
// says 2.7, so there is no purl to go through and no name to guess at: the
// monikers are a vocabulary .NET defines, and the word in front of the
// digits says which .NET. net6.0 is Microsoft .NET and net472 is the .NET
// Framework, which are different products with different calendars, and the
// version is what tells them apart: 5 and above is Microsoft .NET, and the
// .NET Framework stopped at 4.8.1.
//
// A moniker naming something else — netstandard, a Xamarin or UWP target —
// is read as the declaration it is and looked up like any other. netstandard
// is an API contract rather than a thing that runs, and nothing publishes an
// end-of-life date for one, so it is set aside like a tool the catalog does
// not track.
//
// A project file is a program MSBuild runs from the top. A property may be
// set twice, the later one replacing the earlier, and may be written in
// terms of others. What such a reference stands for is read where the file
// settles it on its own, and is left to MSBuild where another file or a
// condition may decide it. A target framework written out under a condition
// is read all the same, being one the project is built for somewhere.
package projectfile

import (
	"encoding/xml"
	"maps"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/xmlfile"
)

// extensions are the ones a project file carries. Which of them it is says
// the language the project is written in rather than what it declares: all
// three hold the same property, spelled the same way.
var extensions = []string{".csproj", ".fsproj", ".vbproj"}

// Matches reports whether a file is an MSBuild project file. The extension
// is compared without case, as MSBuild and the platform it grew up on
// compare it.
func Matches(name string) bool {
	return slices.Contains(extensions, strings.ToLower(filepath.Ext(name)))
}

// Extract reads every target framework a project file declares.
//
// A file that does not parse is read as nothing at all, and whole: half a
// file is not half a set of declarations, and the tool that owns it reports
// a broken one better than this one can. It earns no complaint, a file
// mid-edit not being a declaration that could not be read, and comes back as
// the reason it was set aside, which --verbose and --json account for.
func Extract(file string, data []byte) ([]decl.Decl, []decl.Unreadable, string) {
	sets, skipped := settings(data)
	if skipped != "" {
		return nil, nil, skipped
	}
	props := settle(sets)
	var ds []decl.Decl
	var us []decl.Unreadable
	for _, p := range props {
		id, looked := frameworkOf(props, p)
		if !looked {
			continue
		}
		d, u := targets(file, id, p)
		ds = append(ds, d...)
		us = append(us, u...)
	}
	return ds, us, ""
}

// frameworkOf is the framework the values of a property are versions of, or
// empty for a property that holds monikers, which name their own. looked is
// false for a property MSBuild takes no target from.
func frameworkOf(props []property, p property) (id string, looked bool) {
	switch p.name {
	case identifierProperty:
		return "", false
	case legacy:
		return identifier(props, p.group)
	}
	return "", true
}

// targets is what the values of one property declare.
func targets(file, id string, p property) ([]decl.Decl, []decl.Unreadable) {
	var ds []decl.Decl
	var us []decl.Unreadable
	src := decl.Source{File: file, Line: p.line}
	for _, text := range p.values {
		product, version, reason, moving := target(id, text)
		if reason != "" {
			us = append(us, decl.Unreadable{Source: src, Text: text, Reason: reason, Moving: moving})
			continue
		}
		ds = append(ds, decl.Decl{Product: product, Version: version, Source: src})
	}
	return ds, us
}

// The properties that carry a target framework, in lower case, a property's
// name being the same in any. Which of them a file uses says how old it is
// rather than what it targets.
const (
	single = "targetframework"
	// plural holds several at once, separated by semicolons, which is how one
	// project builds for more than one runtime. Each is a declaration of its
	// own, as each line of a .python-version is.
	plural = "targetframeworks"
	// legacy is the property an older project used to say the same thing, its
	// value written as v4.7.2.
	legacy = "targetframeworkversion"
	// identifierProperty says which framework legacy is a version of.
	identifierProperty = "targetframeworkidentifier"
)

// wanted are the properties read for what they say. The rest are read only
// for what they stand for in these.
var wanted = []string{single, plural, legacy, identifierProperty}

// netFramework is what a TargetFrameworkVersion is a version of where the
// project does not say.
const netFramework = ".netframework"

// identifier is the framework the TargetFrameworkVersion of a group is a
// version of. ok is false where MSBuild never looks at that version: beside a
// TargetFramework it counts only when the identifier is there as well.
//
// A project may set the two together under a condition for each of its
// targets, so the identifier of the same group comes first.
func identifier(props []property, group int) (id string, ok bool) {
	monikers := false
	for _, p := range props {
		switch {
		case len(p.values) == 0:
		case p.name == single, p.name == plural:
			monikers = true
		case p.name == identifierProperty:
			if p.group == group {
				return p.values[0], true
			}
			id = p.values[0]
		}
	}
	if id == "" && !monikers {
		id = netFramework
	}
	return id, id != ""
}

// target says what one target framework value declares: the product and the
// version of it, or the reason there is neither. id is the framework a
// TargetFrameworkVersion is a version of, and is empty for a moniker, which
// names its own.
//
// The version an MSBuild property stands in for may not be in this file. It
// is in a Directory.Build.props or on the command line, which is the same
// kind of answer a manifest gives when it leaves a version to the lockfile:
// the line names no version of its own on purpose, so there is nothing here
// to place and nothing to go and change.
func target(id, text string) (product, version, reason string, moving bool) {
	if strings.Contains(id+text, "$(") {
		return "", "", "is written as an MSBuild property, whose value this file does not settle", true
	}
	if id == "" {
		product, version, reason = moniker(text)
		return product, version, reason, false
	}
	// The v is there by custom, and MSBuild reads the version without it.
	v := strings.TrimPrefix(strings.ToLower(text), "v")
	if !numeric(v) {
		return "", "", "is not a target framework version", false
	}
	switch id = strings.ToLower(id); id {
	case netFramework:
		return "dotnetfx", framework(v), "", false
	case ".netcoreapp":
		return "dotnet", v, "", false
	}
	return id, v, "", false
}

// moniker reads a target framework moniker: the framework it names, and the
// version of it.
//
// The two are read as NuGet reads them.
func moniker(text string) (product, version, reason string) {
	identifier, digits, ok := monikerParts(text)
	if !ok {
		return "", "", notAMoniker
	}
	v := digits
	if !strings.Contains(v, ".") {
		v = spread(v)
	}
	switch {
	case identifier == "dotnet":
		// This is .NET Platform Standard, which came before netstandard and
		// is an API contract as that is. It is not the .NET that the catalog
		// has under the same word.
		return "netplatform", digits, ""
	case identifier != "net" && identifier != "netcoreapp":
		// Anything else is looked up under the name it gave. A platform
		// target may carry no version at all, which is still a declaration
		// of the platform.
		if digits != "" && !numeric(digits) {
			return "", "", notAMoniker
		}
		return identifier, digits, ""
	case !numeric(digits):
		return "", "", notAMoniker
	// NuGet reads net as Microsoft .NET from 5 up and as the .NET Framework
	// below, with a dot in the version or without. netcoreapp is Microsoft
	// .NET under the name it had before.
	case identifier == "netcoreapp", major(v) >= 5:
		return "dotnet", v, ""
	default:
		return "dotnetfx", framework(v), ""
	}
}

// monikerParts is the letters in front of a moniker and the version behind
// them, which is the whole of its shape. ok is false where there are no
// letters: no moniker starts with a digit, and a value that is all platform
// and no framework is not one either.
//
// The platform a moniker may end in — the -windows of net8.0-windows, the
// profile of a portable-net45+win8 — says which APIs the target adds and not
// which version of it is being targeted, so it is cut away.
func monikerParts(text string) (identifier, digits string, ok bool) {
	name, _, _ := strings.Cut(strings.ToLower(text), "-")
	i := strings.IndexFunc(name, func(r rune) bool { return r >= '0' && r <= '9' })
	if name == "" || i == 0 {
		return "", "", false
	}
	identifier = name
	if i > 0 {
		identifier, digits = name[:i], name[i:]
	}
	// NuGet takes a framework by its full name as well, .NETFramework472 being
	// net472.
	identifier = strings.TrimPrefix(identifier, ".")
	if identifier == "netframework" {
		identifier = "net"
	}
	return identifier, digits, true
}

// major is the number in front of the first dot of a version, which is made
// of digits. One too long to be a number is past every release there is.
func major(v string) int {
	digits, _, _ := strings.Cut(v, ".")
	n, err := strconv.Atoi(digits)
	if err != nil {
		return math.MaxInt
	}
	return n
}

// notAMoniker is what is said about a value that is not a target framework
// at all, which is one complaint however many ways there are to write one.
const notAMoniker = "is not a target framework moniker"

// spread reads digits with no dot among them as the version they stand for,
// one digit per segment: net48 is 4.8 and net472 is 4.7.2.
func spread(digits string) string {
	var b strings.Builder
	for i, d := range digits {
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteRune(d)
	}
	return b.String()
}

// framework answers with the cycle endoflife.date tracks a .NET Framework
// version under, which is the version itself everywhere but one.
//
// 3.5 is tracked as 3.5-sp1, the service pack being the only 3.5 still
// installable and the only one still supported — for years yet, and longer
// than several of the 4.x versions above it. Leaving it as 3.5 would reach
// no cycle at all and fall below the oldest one tracked, which would date a
// target that is still supported by the day 4.0 went out of support.
func framework(v string) string {
	if v == "3.5" {
		return "3.5-sp1"
	}
	return v
}

// numeric reports whether a string is a version's worth of digits and dots.
func numeric(s string) bool {
	if s == "" {
		return false
	}
	return strings.IndexFunc(s, func(r rune) bool {
		return (r < '0' || r > '9') && r != '.'
	}) < 0
}

// property is what a target framework property comes to: the values it lists,
// the line it sits on, and which PropertyGroup of the file it is in.
type property struct {
	name   string
	values []string
	line   int
	group  int
}

// setting is one step MSBuild takes in reading a project: a property being
// set, or a file being imported, which has no name. Conditional is one that
// MSBuild may pass over.
type setting struct {
	name        string
	value       string
	line        int
	group       int
	conditional bool
}

// settle is the target framework properties as they stand at the end of a
// file.
func settle(sets []setting) []property {
	var out []property
	known := map[string]string{}
	for _, s := range sets {
		out = s.over(out, known)
		known = s.knownAfter(known)
	}
	return out
}

// over is the target framework properties once this step has been taken. A
// property set again replaces what was there, unless it is set under a
// condition, when either may be the one that is built, or in terms of itself,
// when it adds to what was there.
func (s setting) over(props []property, known map[string]string) []property {
	if !slices.Contains(wanted, s.name) {
		return props
	}
	earlier := slices.ContainsFunc(props, func(p property) bool { return p.name == s.name })
	values, adds := s.values(earlier, known)
	var out []property
	for _, p := range props {
		if adds || s.conditional || p.name != s.name {
			out = append(out, p)
		}
	}
	return append(out, property{name: s.name, values: values, line: s.line, group: s.group})
}

// values is what this step writes, each reference to a known property standing
// for its value. adds says that it is written in terms of the property itself,
// which has an earlier value for that to mean.
func (s setting) values(earlier bool, known map[string]string) (out []string, adds bool) {
	for _, written := range split(s.value) {
		if earlier && itself(written, s.name) {
			adds = true
			continue
		}
		text, ok := expand(written, known)
		if !ok {
			// What it comes to is not read, so it stays the reference it is.
			text = written
		}
		out = append(out, split(text)...)
	}
	return out, adds
}

// knownAfter is what each property is known to stand for once this step has
// been taken, given what was known before it. What is imported may set any of
// them again, and one set under a condition, or in terms of one that is not
// known, is not known either.
func (s setting) knownAfter(known map[string]string) map[string]string {
	out := map[string]string{}
	if s.name == "" {
		return out
	}
	maps.Copy(out, known)
	delete(out, s.name)
	if value, ok := expand(s.value, known); ok && !s.conditional && !strings.Contains(value, "$(") {
		out[s.name] = value
	}
	return out
}

// reReference matches a reference to a property by its name alone. One that
// calls a function on it is MSBuild's to work out.
var reReference = regexp.MustCompile(`\$\(([A-Za-z_][A-Za-z0-9_-]*)\)`)

// itself reports whether an entry of a list is the property being set.
func itself(entry, name string) bool {
	ref := reReference.FindStringSubmatch(entry)
	return ref != nil && ref[0] == entry && strings.EqualFold(ref[1], name)
}

// expand is a text with each reference to a known property standing for its
// value. MSBuild takes one it does not know as empty, but here it may be set
// somewhere else, so it stays as written.
func expand(text string, known map[string]string) (out string, ok bool) {
	return xmlfile.Expand(text, reReference, known, true)
}

// split is the entries of a list separated by semicolons, without the empty
// ones. A semicolon in parentheses is an argument of a function rather than
// the end of an entry.
func split(list string) []string {
	var out []string
	add := func(entry string) {
		if entry = strings.TrimSpace(entry); entry != "" {
			out = append(out, entry)
		}
	}
	depth, from := 0, 0
	for i, r := range list {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		case r == ';' && depth <= 0:
			add(list[from:i])
			from = i + 1
		}
	}
	add(list[from:])
	return out
}

// settings reads the properties a project sets and the files it imports, in
// order, keeping the line each sits on. The document is walked as tokens
// rather than unmarshalled into a struct, because a struct has no line
// numbers in it and the line is what a reader is sent to.
func settings(data []byte) (out []setting, skipped string) {
	ts, ok := xmlfile.Tokens(data, nil)
	if !ok {
		return nil, decl.NotXML
	}
	var stack []string
	// conditions is how many of the elements in the stack have a condition.
	conditions, group := 0, 0
	for i := 0; i < len(ts); {
		at := ts[i]
		i++
		switch t := at.Token.(type) {
		case xml.StartElement:
			if sets(stack) {
				// The line is that of the start tag, so that a value written
				// across several lines still sends the reader to the property
				// rather than to the end of it.
				var value string
				value, i = xmlfile.Text(ts, i)
				out = append(out, setting{strings.ToLower(t.Name.Local), value, at.Line, group, conditions > 0 || conditional(t)})
				continue
			}
			stack = append(stack, t.Name.Local)
			switch t.Name.Local {
			case "PropertyGroup":
				group++
			case "Import":
				out = append(out, setting{})
			}
			if conditions > 0 || conditional(t) {
				conditions++
			}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
			conditions = max(conditions-1, 0)
		}
	}
	return out, ""
}

// sets reports whether an element inside the ones named sets a property of
// the project. Its parent is a PropertyGroup, which is what keeps the same
// name apart from the metadata of a project reference, where it says which
// build of another project to use rather than what this one targets. The
// group itself is the project's, or that of a Choose: one in a Target sets
// its properties while the project builds, after the framework is settled.
func sets(stack []string) bool {
	last := len(stack) - 1
	if last < 1 || stack[last] != "PropertyGroup" {
		return false
	}
	return !slices.ContainsFunc(stack[1:last], func(name string) bool {
		return name != "Choose" && name != "When" && name != "Otherwise"
	})
}

// conditional reports whether MSBuild may pass over an element: it has a
// condition, or it is what a Choose falls back on.
func conditional(t xml.StartElement) bool {
	return t.Name.Local == "Otherwise" || slices.ContainsFunc(t.Attr, func(a xml.Attr) bool { return a.Name.Local == "Condition" })
}
