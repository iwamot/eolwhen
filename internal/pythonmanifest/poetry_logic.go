package pythonmanifest

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/pep440"
	"github.com/iwamot/eolwhen/internal/span"
)

// readPoetry reads the dependencies a pyproject.toml declares Poetry's way.
//
// Poetry writes a dependency as a key rather than as a PEP 508 string, and
// asks for versions in operators of its own: a caret and a tilde that mean
// what npm's mean, beside the comparisons every manifest shares.
func readPoetry(path string, data []byte) ([]decl.Decl, []decl.Unreadable, string) {
	entries, skipped := poetry(data)
	if skipped != "" {
		return nil, nil, skipped
	}
	var ds []decl.Decl
	var us []decl.Unreadable
	for _, a := range entries {
		allowed, ok := poetryAllows(a.text)
		d, u := placed(path, a, allowed, ok)
		ds = append(ds, d...)
		us = append(us, u...)
	}
	return ds, us, ""
}

// poetry reads every dependency of every Poetry table. The file is parsed
// for what it says and then scanned for where it said it, the TOML reader
// having no line numbers in it.
//
// The python key is among them. Poetry reserves it for the interpreters the
// project accepts, which is requires-python under another name, and it is
// read the same way: as a requirement on the interpreter, which names a
// cycle when it is written closed and nothing when it is not. The text of an
// entry that names no version of its own is empty: a dependency taken from a
// repository or a path, or one written as a version per interpreter.
func poetry(data []byte) ([]asked, string) {
	tables, skipped := poetryTables(data)
	if skipped != "" {
		return nil, skipped
	}
	lines := poetryLines(data)
	var out []asked
	for _, t := range tables {
		for _, key := range slices.Sorted(maps.Keys(t.constraints)) {
			out = append(out, asked{
				name:    key,
				text:    t.constraints[key],
				line:    lines[t.name+"."+key],
				runtime: key == "python",
			})
		}
	}
	return out, ""
}

// poetryTable is one dependency table: the name it is written under, which
// is what finds its lines, and the version each dependency in it asks for.
type poetryTable struct {
	name        string
	constraints map[string]string
}

// poetryTables lists the dependency tables a file holds: the project's own,
// then each group's. A group holds what a project needs to develop, which
// goes out of support the same way. A mapping has no order of its own, so
// the groups are sorted and a file read twice is read the same way round.
func poetryTables(data []byte) ([]poetryTable, string) {
	var doc struct {
		Tool struct {
			Poetry struct {
				Dependencies map[string]any `toml:"dependencies"`
				Group        map[string]struct {
					Dependencies map[string]any `toml:"dependencies"`
				} `toml:"group"`
			} `toml:"poetry"`
		} `toml:"tool"`
	}
	if _, err := toml.Decode(string(data), &doc); err != nil {
		return nil, tomlReason(err)
	}
	poetry := doc.Tool.Poetry
	out := []poetryTable{{"tool.poetry.dependencies", constraints(poetry.Dependencies)}}
	for _, group := range slices.Sorted(maps.Keys(poetry.Group)) {
		out = append(out, poetryTable{"tool.poetry.group." + group + ".dependencies", constraints(poetry.Group[group].Dependencies)})
	}
	return out, ""
}

// constraints is the version each dependency of a table asks for.
func constraints(deps map[string]any) map[string]string {
	out := map[string]string{}
	for key, value := range deps {
		out[key] = constraint(value)
	}
	return out
}

// constraint is the version a dependency asks for, which Poetry writes as a
// string or as the version member of a table.
//
// Anything else names no one version: a dependency taken from a repository, a
// path or a URL, and one written as a list of constraints, each for a
// different interpreter. Reading part of those would be answering a question
// only an install can.
func constraint(value any) string {
	if table, ok := value.(map[string]any); ok {
		value = table["version"]
	}
	text, _ := value.(string)
	return text
}

// poetryLines finds the line each dependency key sits on, keyed by the table
// it sits in, so that the same package asked for in two groups is sent to
// the line each group wrote.
func poetryLines(data []byte) map[string]int {
	out := map[string]int{}
	table := ""
	for i, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if header, ok := strings.CutPrefix(line, "["); ok {
			table, _, _ = strings.Cut(header, "]")
			continue
		}
		key, _, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.Trim(strings.TrimSpace(key), `"'`)
		if key != "" {
			out[table+"."+key] = i + 1
		}
	}
	return out
}

// poetryAllows reads what a Poetry constraint lets a package be: the lowest
// version it admits, and the first version past it.
//
// ok is false when the constraint leaves the upper end open, or is a union,
// which leaves two ranges behind rather than one. A stability marker after
// an at sign asks for something a number does not order, and a constraint
// that is no version at all — a bare *, or the empty one an entry with no
// version of its own reaches here with — names nothing to place.
func poetryAllows(constraint string) (span.Span, bool) {
	if strings.Contains(constraint, "||") || strings.Contains(constraint, "@") {
		return span.Span{}, false
	}
	fields := clauses(constraint)
	if len(fields) == 0 {
		return span.Span{}, false
	}
	var s span.Span
	for _, field := range fields {
		var ok bool
		if s, ok = narrow(s, field); !ok {
			return span.Span{}, false
		}
	}
	if !s.Closed() {
		return span.Span{}, false
	}
	return s, true
}

// clauses is a constraint split into the ones that have to hold at once. A
// comma or a space separates them, and space may also stand between an
// operator and its version.
func clauses(constraint string) []string {
	joined := spacedOperator.ReplaceAllString(constraint, "$1")
	return strings.FieldsFunc(joined, func(r rune) bool { return r == ',' || r == ' ' })
}

// narrow is a range with one more clause of a Poetry constraint holding, ok
// being false for one this does not read.
func narrow(s span.Span, clause string) (narrowed span.Span, ok bool) {
	op, v := poetrySplit(clause)
	if line, wild := strings.CutSuffix(v, ".*"); wild {
		// A wildcard segment names a line of versions rather than a version,
		// which is a range already: 1.2.* runs from 1.2 to 1.3. Only
		// equality may stand in front of one here.
		if op != "" && op != "==" {
			return span.Span{}, false
		}
		ceiling, ok := span.Next(line)
		return s.AtLeast(line).Under(ceiling), ok
	}
	// An exclusion is checked too, though it is not used: a clause that
	// names no version is not a constraint to read the rest of.
	if !span.Numeric(v) {
		return span.Span{}, false
	}
	switch op {
	case "!=":
		// Excluding one version leaves the rest of its line, and a cycle is
		// a line of versions, so the cycles the range reaches are the same
		// with it or without it.
		return s, true
	// Poetry's caret and tilde are npm's: a caret holds the first segment
	// that says anything about compatibility, and a tilde holds the minor
	// where one is given.
	case "^":
		ceiling, ok := span.AfterCompatible(v)
		return s.AtLeast(v).Under(ceiling), ok
	case "~":
		ceiling, ok := span.AfterMinor(v)
		return s.AtLeast(v).Under(ceiling), ok
	case "~=":
		// PEP 440's compatible release holds everything but the last segment
		// given, and Poetry reads one of a single segment too.
		ceiling, ok := span.AfterLine(v)
		return s.AtLeast(v).Under(ceiling), ok
	case "", "==", "<=":
		// Poetry pads the shorter version with zeros.
		v = span.Padded(v)
	}
	return s.Narrow(pep440.Comparison(op), v)
}

// spacedOperator is an operator with space after it.
var spacedOperator = regexp.MustCompile(`([=!<>^~])\s+`)

// poetrySplit reads one clause as its operator and its version. A clause
// with no operator is a version on its own, which Poetry reads as that one
// version.
func poetrySplit(field string) (op, v string) {
	for _, o := range []string{"==", "!=", ">=", "<=", "~=", "^", "~", ">", "<"} {
		if rest, found := strings.CutPrefix(field, o); found {
			return o, rest
		}
	}
	return "", field
}
