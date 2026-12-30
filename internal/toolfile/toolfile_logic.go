// Package toolfile reads the files that list a directory's tools and the
// version pinned for each: mise.toml and .tool-versions.
//
// These differ from the single-runtime files in one way that matters. A
// .nvmrc can only be about Node.js, but a tool list names whatever the
// project uses — biome, hugo, gh, jq — and most of those publish no
// end-of-life policy at all. The names are read as written and handed on;
// deciding which of them anything is known about is the catalog's job.
//
// A key may carry a backend — aqua:, go:, npm:, pipx: — and then it names a
// package rather than a tool. The backend is what fixes the registry, which
// is what lets the name be answered the way a Gemfile's is: through the
// purls upstream publishes for that registry and through nothing else. A
// backend that names no registry — an asdf plugin, a download from a URL —
// is passed over, there being no table to answer its names from.
package toolfile

import (
	"cmp"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/iwamot/eolwhen/internal/decl"
)

// Matches reports whether a file name is a tool list.
func Matches(name string) bool {
	return name == "mise.toml" || name == ".mise.toml" || name == ".tool-versions"
}

// Extract reads one tool list. A .tool-versions is read line by line and has
// no parse to fail; a mise.toml is TOML and may not be TOML yet.
func Extract(path string, data []byte) ([]decl.Decl, []decl.Unreadable, string) {
	if filepath.Base(path) == ".tool-versions" {
		ds, us := toolVersions(path, data)
		return ds, us, ""
	}
	return miseToml(path, data)
}

// miseToml reads the [tools] table.
//
// The file is parsed for what it says and then scanned for where it said it.
// A version that cannot be located keeps the file without a line, which is
// the worst the scan can do; it never changes what was read.
func miseToml(path string, data []byte) ([]decl.Decl, []decl.Unreadable, string) {
	tools, skipped := toolsIn(data)
	if skipped != "" {
		return nil, nil, skipped
	}
	lines := lineOf(data)
	var ds []decl.Decl
	var us []decl.Unreadable
	for _, key := range inFileOrder(tools, lines) {
		ecosystem, name, ok := backend(key)
		if !ok {
			continue
		}
		d, u := pinned(ecosystem, name, tools[key], decl.Source{File: path, Line: lines[key]})
		ds = append(ds, d...)
		us = append(us, u...)
	}
	return ds, us, ""
}

// pinned is what one tool with the versions written for it declares.
func pinned(ecosystem, name string, versions []string, src decl.Source) ([]decl.Decl, []decl.Unreadable) {
	var ds []decl.Decl
	var us []decl.Unreadable
	for _, v := range versions {
		if d, u, ok := read(ecosystem, name, v, src); ok {
			ds = append(ds, d)
		} else {
			us = append(us, u)
		}
	}
	return ds, us
}

// toolsIn is the [tools] table: each key, and the versions written for it.
func toolsIn(data []byte) (tools map[string][]string, skipped string) {
	var doc struct {
		Tools any `toml:"tools"`
	}
	if _, err := toml.Decode(string(data), &doc); err != nil {
		// mise reports a broken config better than this tool can.
		return nil, decl.NotTOML
	}
	table, ok := doc.Tools.(map[string]any)
	if !ok && doc.Tools != nil {
		return nil, decl.Shape
	}
	tools = map[string][]string{}
	for key, value := range table {
		tools[key] = versionsIn(value)
	}
	return tools, ""
}

// versionsIn is the versions a tool is given: one, or a list of them, which
// may also be written as a table for each. What names no version is left out.
func versionsIn(value any) []string {
	var written []string
	switch value := value.(type) {
	case []any:
		for _, each := range value {
			written = append(written, versionIn(each))
		}
	case []map[string]any:
		for _, each := range value {
			written = append(written, versionIn(each))
		}
	default:
		written = []string{versionIn(value)}
	}
	return slices.DeleteFunc(written, func(v string) bool { return v == "" })
}

// versionIn is the one version a value names, which is written as a string,
// or as a table with the version among its options. What is neither names
// none.
func versionIn(value any) string {
	switch value := value.(type) {
	case string:
		return value
	case map[string]any:
		return versionOf(value)
	}
	return ""
}

// versionOf is the version a tool's table asks for. It may say prefix, ref or
// path in place of version, which mise takes as the same word in front of a
// colon. It is empty for one that says none of them.
func versionOf(options map[string]any) string {
	if version, ok := options["version"].(string); ok && version != "" {
		return version
	}
	for _, word := range []string{"prefix", "ref", "path"} {
		if text, ok := options[word].(string); ok && text != "" {
			return word + ":" + text
		}
	}
	return ""
}

// toolVersions reads asdf's format: one tool and its versions per line.
func toolVersions(path string, data []byte) ([]decl.Decl, []decl.Unreadable) {
	var ds []decl.Decl
	var us []decl.Unreadable
	for i, raw := range strings.Split(string(data), "\n") {
		name, versions := toolLine(raw)
		d, u := pinned("", name, versions, decl.Source{File: path, Line: i + 1})
		ds = append(ds, d...)
		us = append(us, u...)
	}
	return ds, us
}

// toolLine is the tool a line of asdf's format names and its versions, or
// nothing where it names none. asdf reads a plugin name and nothing else, so
// a colon in it is not a backend and names nothing this can look up.
func toolLine(line string) (name string, versions []string) {
	line, _, _ = strings.Cut(line, "#")
	fields := strings.Fields(line)
	if len(fields) < 2 || strings.Contains(fields[0], ":") {
		return "", nil
	}
	return fields[0], fields[1:]
}

// backends are the mise backends whose key names a package, and the purl
// type that package belongs to. aqua, github and ubi install from a GitHub
// release and name the repository it comes from, which is what
// endoflife.date publishes as a github purl; the rest name a registry of
// their own.
//
// The backends left out are the ones with no registry to look a name up in:
// an asdf or vfox plugin, a download from a URL or a bucket, a forge no purl
// type covers.
var backends = map[string]string{
	"aqua":   "github",
	"github": "github",
	"ubi":    "github",
	"cargo":  "cargo",
	"conda":  "conda",
	"dotnet": "nuget",
	"gem":    "gem",
	"go":     "golang",
	"npm":    "npm",
	"pipx":   "pypi",
	"spm":    "swift",
}

// backend reads a tool list key: the registry its name belongs to, and the
// name. A key with no backend names a tool, whose identity the name settles
// on its own. Options may follow the name in brackets, and are no part of
// it. ok is false for a backend with no registry to read from, and for one
// with no name after it.
func backend(key string) (ecosystem, name string, ok bool) {
	if strings.HasSuffix(key, "]") {
		key, _, _ = strings.Cut(key, "[")
	}
	prefix, rest, found := strings.Cut(key, ":")
	if !found {
		return "", key, true
	}
	if rest == "" {
		return "", "", false
	}
	// mise's core tools are the ones a bare name already reaches, so the
	// backend says nothing about the name: core:node is node.
	if prefix == "core" {
		return "", rest, true
	}
	ecosystem, known := backends[prefix]
	if !known {
		return "", "", false
	}
	return ecosystem, rest, true
}

// read turns one tool and one version into a declaration, or into the reason
// it is not one.
func read(ecosystem, name, v string, src decl.Source) (decl.Decl, decl.Unreadable, bool) {
	version := strings.TrimPrefix(v, "v")
	if strings.Contains(version, ":") {
		// ref:main, prefix:1.27, sub-2:lts — each defers the choice to
		// whatever mise resolves it to at install time.
		version = ""
	}
	if version == "" || version[0] < '0' || version[0] > '9' {
		// The tool is named apart from the version, so that whether the
		// catalog tracks it can still decide if this line is worth a word.
		r, moving := reason(v)
		return decl.Decl{}, decl.Unreadable{Source: src, Ecosystem: ecosystem, Product: name, Text: v, Reason: r, Moving: moving}, false
	}
	return decl.Decl{Ecosystem: ecosystem, Product: name, Version: version, Source: src}, decl.Unreadable{}, true
}

// reason says why a version could not be used, and whether the line names no
// fixed version by design: each of these but the last leaves the choice to
// something other than the file, so there was never a date to place.
func reason(v string) (string, bool) {
	switch {
	case v == "latest", v == "lts", v == "stable", strings.HasPrefix(v, "lts-"):
		return "names a moving target, not a version", true
	case v == "system":
		return "defers to whatever is installed", true
	case strings.Contains(v, ":"):
		return "leaves the version for mise to resolve", true
	default:
		return "is not a version", false
	}
}

// lineOf finds the line each tool was written on: the one its key is set on,
// as node = "22" in the [tools] table or tools.node = "22" above every table,
// or the header of a table of its own, as [tools.node]. It decorates the
// answer and never decides it: a tool it cannot find keeps line 0, which
// prints as the file alone.
func lineOf(data []byte) map[string]int {
	out := map[string]int{}
	var table toml.Key
	for i, raw := range strings.Split(string(data), "\n") {
		path := keyOf(raw)
		if header := headerOf(raw); header != nil {
			table, path = header, nil
		}
		path = slices.Concat(table, path)
		if len(path) > 1 && path[0] == "tools" && out[path[1]] == 0 {
			out[path[1]] = i + 1
		}
	}
	return out
}

// headerOf is the name of the table a line opens, or nothing where it opens
// none.
func headerOf(line string) toml.Key {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "[") {
		return nil
	}
	return firstKey(line)
}

// keyOf is the key a line sets, or nothing where the line sets none. It ends
// at the first = that leaves a whole key in front, since one in quotes may
// hold an = of its own, as the options of "npm:next[exe=x]" do.
func keyOf(line string) toml.Key {
	for i, r := range line {
		if r == '=' {
			if key := firstKey(line[:i] + "=0"); key != nil {
				return key
			}
		}
	}
	return nil
}

// firstKey is the first key of a TOML document, or nothing where the text is
// not one or has none.
func firstKey(text string) toml.Key {
	var doc map[string]toml.Primitive
	md, err := toml.Decode(text, &doc)
	if err != nil || len(md.Keys()) == 0 {
		return nil
	}
	return md.Keys()[0]
}

// inFileOrder orders the tool names the way the file wrote them, which is
// the order every other file is read in, so that what is said about a tool
// list reads down the file like the rest. A map has no order of its own, and
// a name whose line could not be found comes after the ones that could, by
// name, so the output never moves between runs.
func inFileOrder(tools map[string][]string, lines map[string]int) []string {
	at := func(name string) int {
		if l := lines[name]; l != 0 {
			return l
		}
		return math.MaxInt
	}
	out := slices.Collect(maps.Keys(tools))
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(at(a), at(b)), strings.Compare(a, b))
	})
	return out
}
