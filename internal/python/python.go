// Package python reads a Python version the way the tools that take one
// write it: the implementation's name in front, for uv and setup-python, and
// a build of the same release behind. cpython@3.12 and python3.12 are Python
// 3.12, while pypy3.10 is PyPy, whose releases follow a calendar of their
// own.
package python

import "regexp"

// reNamed takes the name off the front. pyenv writes a dash after it, uv a
// dash, an at sign or nothing, and setup-python a dash or nothing. The names
// are the implementations uv and setup-python both install, so reading one
// is a reading rather than a guess; a word outside them is left for the
// caller to report, and so is a name with no number after it.
var reNamed = regexp.MustCompile(`^(?:(c?python|pypy|graalpy)[-@]?)?v?([0-9].*)$`)

// reBuild takes off what names a build of a release line rather than another
// line. 3.13t and 3.13+freethreaded are Python 3.13 built without its global
// lock, and 3.12-dev is the newest of 3.12, released or not. Each is
// supported for as long as its line is. uv pins cpython-3.12 as
// cpython-3.12-any-any-any, the last three being the platform.
var reBuild = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)*)(?:t|\+freethreaded)?(?:-dev|-(?:any|linux|macos|windows)(?:-.*)?)?$`)

// Read splits a version into the implementation it is of and what was
// written for that implementation's version. A word it does not know is
// Python's, whole, for the caller to read or report.
//
// PyPy and GraalPy are handed to the catalog by name as Ruby's other
// implementations are, and whether it tracks one is its answer to give.
func Read(s string) (engine, version, reason string) {
	named := reNamed.FindStringSubmatch(s)
	if named == nil {
		return "python", s, ""
	}
	if engine = named[1]; engine == "" || engine == "cpython" {
		engine = "python"
	}
	version = named[2]
	if build := reBuild.FindStringSubmatch(version); build != nil {
		version = build[1]
	}
	return engine, version, ""
}
