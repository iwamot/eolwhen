// Package runtimefile reads the small files that name a runtime version:
// .python-version, .nvmrc, .node-version, .ruby-version, .php-version,
// .go-version, .terraform-version, and the go directive in go.mod.
//
// The file name decides the product. .nvmrc can only be about Node.js, so
// nothing here has to guess a product from the text it reads, and a version
// that turns out to be a word rather than a number is reported rather than
// guessed at. .ruby-version and .python-version may name another
// implementation of their runtime, and they do so in words of a closed
// vocabulary rather than in anything left to guess.
//
// That is what keeps .java-version out. A version manager writes 17 in it
// and nothing else, and endoflife.date tracks nine builds of Java, each with
// a calendar of its own, so the file settles which software no more than the
// bare number does.
package runtimefile

import (
	"path/filepath"
	"strings"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/pep440"
	"github.com/iwamot/eolwhen/internal/python"
	"github.com/iwamot/eolwhen/internal/ruby"
)

// File is one of the files this package reads, and what reading it takes.
//
// Prefixes are the decorations that file's own writers put in front of the
// version, and only that file's: stripping ruby- inside an .nvmrc would turn
// a line that makes no sense there into a Node.js version.
//
// Settings says the file's syntax lets a line be a setting rather than a
// version. An .nvmrc may carry key=value pairs beside the one bare line that
// names the version, and nvm keeps the two apart.
//
// Engine is the runtime whose implementations a line may name, for a file
// that names more than one, and empty for any other: .ruby-version says
// jruby-9.4 as readily as ruby-3.3 or 3.3, and JRuby has a calendar of its
// own. PyPy is the same to a .python-version.
//
// Ranges says a line may name a range as PEP 440 writes one: uv takes
// >=3.11,<3.12 in a .python-version as it does in a pyproject.toml.
type File struct {
	Name     string
	Product  string
	Prefixes []string
	Settings bool
	Engine   string
	Ranges   bool
}

// implementation reads which implementation of a runtime a version is of,
// and what was written for that implementation's version. reason is empty
// when the version is left to read, and otherwise says why there is none.
func (f File) implementation(text string) (product, version, reason string) {
	switch f.Engine {
	case "python":
		return python.Read(text)
	case "ruby":
		return ruby.Read(text)
	}
	return f.Product, text, ""
}

// hostDecides is what is said about a range that names no one version.
const hostDecides = "names no single version here, so whatever the host has decides which one"

// Files lists each supported file, in the order they are looked for.
var Files = []File{
	{Name: ".python-version", Product: "python", Engine: "python", Ranges: true},
	{Name: ".nvmrc", Product: "nodejs", Prefixes: []string{"node-", "nodejs-"}, Settings: true},
	{Name: ".node-version", Product: "nodejs", Prefixes: []string{"node-", "nodejs-"}},
	{Name: ".ruby-version", Product: "ruby", Engine: "ruby"},
	{Name: ".php-version", Product: "php"},
	{Name: ".go-version", Product: "go"},
	{Name: ".terraform-version", Product: "terraform"},
	{Name: "go.mod", Product: "go"},
}

// lookup finds the entry for a file name.
func lookup(file string) (int, bool) {
	for i, f := range Files {
		if f.Name == file {
			return i, true
		}
	}
	return 0, false
}

// Product returns the product a supported file declares.
func Product(file string) (string, bool) {
	i, ok := lookup(file)
	if !ok {
		return "", false
	}
	return Files[i].Product, true
}

// Extract reads one supported file. path is reported as written, so a file
// found below the directory keeps the path it was found at; the product
// comes from the base name, which is the part that decides it.
func Extract(path string, data []byte) ([]decl.Decl, []decl.Unreadable) {
	name := filepath.Base(path)
	i, ok := lookup(name)
	if !ok {
		return nil, nil
	}
	if name == "go.mod" {
		return goMod(path, data)
	}
	return versionLines(path, Files[i], data)
}

// versionLines reads a file whose lines are versions. .python-version may
// name several at once, which pyenv uses to make more than one interpreter
// available, so every line is kept, and a line that names a setting instead
// is passed over where the file's syntax has them.
//
// A byte order mark is no part of the first line. nvm and mise take it off,
// and Windows editors are what put it there.
func versionLines(path string, f File, data []byte) ([]decl.Decl, []decl.Unreadable) {
	var ds []decl.Decl
	var us []decl.Unreadable
	for i, raw := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		d, u := versionLine(decl.Source{File: path, Line: i + 1}, f, content(raw))
		ds = append(ds, d...)
		us = append(us, u...)
	}
	return ds, us
}

// versionLine is what one line of such a file declares, its comment off.
func versionLine(src decl.Source, f File, line string) ([]decl.Decl, []decl.Unreadable) {
	if line == "" || (f.Settings && setting(line)) {
		return nil, nil
	}
	if f.Ranges && pep440.Is(line) {
		admits, ok := pep440.Allows(line)
		if !ok {
			return nil, []decl.Unreadable{{Source: src, Product: f.Product, Text: line, Reason: hostDecides, Moving: true}}
		}
		return []decl.Decl{{Product: f.Product, Version: line, Allows: admits, Source: src}}, nil
	}
	return versionWord(src, f, line)
}

// versionWord is what a line that names one version declares.
func versionWord(src decl.Source, f File, line string) ([]decl.Decl, []decl.Unreadable) {
	// pyenv, nodenv and rbenv read the first word of a line and ignore
	// whatever follows it, so a second word falls away here as a trailing
	// comment already has.
	word, _, _ := strings.Cut(strings.Join(strings.Fields(line), " "), " ")
	product, text, why := f.implementation(word)
	if why != "" {
		return nil, []decl.Unreadable{{Source: src, Product: product, Text: text, Reason: why, Moving: true}}
	}
	v := normalize(text, f.Prefixes)
	// A codename is only read where a file's own syntax marks one: nvm's
	// lts/hydrogen names Node.js 18, while a bare word in a .python-version is
	// an interpreter's name and not a release.
	if !looksLikeVersion(v) && !(strings.HasPrefix(text, "lts/") && codename(v)) {
		why, moving := reason(text)
		return nil, []decl.Unreadable{{Source: src, Product: product, Text: text, Reason: why, Moving: moving}}
	}
	return []decl.Decl{{Product: product, Version: v, Source: src}}, nil
}

// goMod reads the go directive, which is the language version the module
// promises to work with and the lowest toolchain it will build under. Its
// support window is worth checking like any other declared version.
//
// It is not a pin of what runs. Since Go 1.21 the go command will fetch a
// newer toolchain when the one to hand is older than the directive asks
// for, and a toolchain directive in the same file may name a newer one
// outright. So a go 1.16 says the module still supports a Go that lost
// support years ago; it does not say anything is being built with it. The
// toolchain directive is left alone for the same reason the rest of the
// tool leaves resolution alone: which toolchain a build picks up is the go
// command's answer, settled where the build runs and not in this file.
func goMod(file string, data []byte) ([]decl.Decl, []decl.Unreadable) {
	v, line, ok := goDirective(strings.Split(string(data), "\n"))
	if !ok {
		return nil, nil
	}
	src := decl.Source{File: file, Line: line}
	if !looksLikeVersion(v) {
		r, moving := reason(v)
		return nil, []decl.Unreadable{{Source: src, Product: "go", Text: v, Reason: r, Moving: moving}}
	}
	return []decl.Decl{{Product: "go", Version: v, Source: src}}, nil
}

// goDirective is the version of the first go directive and the line it is on,
// counted from 1.
//
// The directive is a word and its arguments, separated by any run of spaces
// or tabs, so the version is the second word rather than whatever follows a
// single space. What comes after it is a comment.
func goDirective(lines []string) (version string, line int, ok bool) {
	for i, raw := range lines {
		if fields := strings.Fields(raw); len(fields) >= 2 && fields[0] == "go" {
			return fields[1], i + 1, true
		}
	}
	return "", 0, false
}

// content is what a line says once its comment is off. nvm reads an .nvmrc
// that way — a # starts a comment wherever it appears — while pyenv, nodenv
// and rbenv read the first word of a line and ignore the rest of it, so a
// trailing comment falls away under either reading. An empty result is a
// line that says nothing, comment or not.
func content(line string) string {
	text, _, _ := strings.Cut(line, "#")
	return strings.TrimSpace(text)
}

// setting reports whether a line is one of the key=value pairs an .nvmrc may
// carry beside its version. A pair names something other than a version — the
// version is the bare line — so there is nothing in it to look up. A line
// with nothing before the = is not a pair, and nvm reads it as the bare line.
func setting(line string) bool {
	return strings.Index(line, "=") > 0
}

// normalize strips the decorations these files carry around a version: the
// product name that rvm and friends write in front of it, the lts/ that nvm
// writes in front of a codename, and a leading v.
func normalize(line string, prefixes []string) string {
	v := line
	for _, prefix := range prefixes {
		if rest, ok := strings.CutPrefix(v, prefix); ok {
			v = rest
			break
		}
	}
	v = strings.TrimPrefix(v, "lts/")
	return strings.TrimPrefix(v, "v")
}

// codename reports whether what nvm's lts/ was written in front of is one
// word, which is how nvm names a release line it does not number:
// lts/hydrogen is Node.js 18. Which words are codenames is the catalog's
// answer, and a word that is none of them reaches no cycle.
//
// lts/* and lts/latest are not read this way: they are the newest of them,
// which moves.
func codename(s string) bool {
	if s == "" || s == "latest" {
		return false
	}
	for i := range len(s) {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return true
}

// looksLikeVersion reports whether s starts with a digit, which is the whole
// test. Whether the version reaches a real cycle is the catalog's answer,
// not this package's.
func looksLikeVersion(s string) bool {
	return s != "" && s[0] >= '0' && s[0] <= '9'
}

// reason says why a line could not be used, in words that name the next step
// where there is one, and whether the line names no fixed version by design.
// A moving target, a version left to whatever is installed, and one left to
// the configuration beside it are all the latter: they were never going to
// have a date, so there is nothing to go and look at.
func reason(text string) (string, bool) {
	switch {
	case strings.HasPrefix(text, "lts/"), text == "lts", text == "node", text == "latest", text == "stable":
		return "names a moving target, not a version", true
	// tfenv writes the newest release matching a pattern, which is a rule
	// for following one rather than a version, and reads min-required out
	// of the configuration beside it, which is where the version then is.
	case strings.HasPrefix(text, "latest:"):
		return "names the newest release matching a pattern, not a version", true
	case text == "min-required":
		return "defers to what the configuration requires", true
	case text == "system":
		return "defers to whatever is installed", true
	default:
		return "is not a version", false
	}
}
