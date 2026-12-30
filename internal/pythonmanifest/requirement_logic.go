package pythonmanifest

import "strings"

// requirement is one line of a manifest read apart: the package it names and
// what it asks of it. ok is false when the line is not a requirement on a
// named package at all.
//
// The shape is PEP 508, which writes a name, then extras, then a version
// specifier, then a marker. Only the first and the third say anything about
// which version is running. Extras name parts of the same package; a marker
// says when the requirement applies and not to what.
func requirement(line string) (name, specifier string, ok bool) {
	// A marker follows a semicolon, and a direct reference an at sign. The
	// reference names a URL to install from, which says where a version
	// came from and not which one it is.
	line, _, _ = strings.Cut(line, ";")
	if before, _, found := strings.Cut(line, "@"); found {
		line = before
	}
	line = strings.TrimSpace(line)
	// The name runs up to whatever is not part of one, and extras sit in
	// brackets between the name and the specifier.
	i := strings.IndexFunc(line, func(r rune) bool { return !nameRune(r) })
	if line == "" || i == 0 {
		return "", "", false
	}
	if i < 0 {
		return line, "", true
	}
	name, rest := line[:i], strings.TrimSpace(line[i:])
	if after, found := strings.CutPrefix(rest, "["); found {
		// Extras name parts of the same package rather than a version of
		// it, and a bracket nothing closes is not a requirement to read.
		_, tail, closed := strings.Cut(after, "]")
		if !closed {
			return "", "", false
		}
		rest = strings.TrimSpace(tail)
	}
	// The specifier may stand in parentheses, as Poetry writes it.
	if inner, found := strings.CutPrefix(rest, "("); found {
		if inner, closed := strings.CutSuffix(inner, ")"); closed {
			rest = strings.TrimSpace(inner)
		}
	}
	return name, rest, true
}

// nameRune reports whether a rune may sit in a package name, which PEP 508
// writes with letters, digits and the three separators PyPI treats alike.
func nameRune(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	case r == '-', r == '_', r == '.':
		return true
	}
	return false
}
