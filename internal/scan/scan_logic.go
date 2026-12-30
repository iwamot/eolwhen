package scan

import (
	"bytes"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/iwamot/eolwhen/internal/compose"
	"github.com/iwamot/eolwhen/internal/composerjson"
	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/dockerfile"
	"github.com/iwamot/eolwhen/internal/gemfile"
	"github.com/iwamot/eolwhen/internal/packagejson"
	"github.com/iwamot/eolwhen/internal/pomxml"
	"github.com/iwamot/eolwhen/internal/projectfile"
	"github.com/iwamot/eolwhen/internal/pythonmanifest"
	"github.com/iwamot/eolwhen/internal/runtimefile"
	"github.com/iwamot/eolwhen/internal/toolfile"
	"github.com/iwamot/eolwhen/internal/workflow"
)

// skipped are directories whose contents belong to something else: another
// project's dependencies, a virtual environment, a build tree. A .nvmrc
// inside node_modules is a package author's declaration, not this
// directory's, and reading it would answer a question nobody asked.
var skipped = map[string]bool{
	".git":         true,
	".terraform":   true,
	".tox":         true,
	".venv":        true,
	"__pycache__":  true,
	"node_modules": true,
	"third-party":  true,
	"third_party":  true,
	"vendor":       true,
	"venv":         true,
}

// Found is what the files of a directory hold.
//
// Skipped is the files that were recognized and read nothing from, because
// they do not parse or do not hold what they are read for. They are what
// keeps a directory that declares nothing apart from one whose declarations
// this run could not see, which are the same empty answer and not the same
// thing to do about it.
type Found struct {
	Declared   []decl.Decl
	Unreadable []decl.Unreadable
	Skipped    []decl.Skipped
}

// join puts what several files hold together, in the order given.
func join(parts ...Found) Found {
	var out Found
	for _, p := range parts {
		out.Declared = append(out.Declared, p.Declared...)
		out.Unreadable = append(out.Unreadable, p.Unreadable...)
		out.Skipped = append(out.Skipped, p.Skipped...)
	}
	return out
}

// step is what the walk does with a path it comes to.
type step int

const (
	passOver step = iota
	stayOut
	readIt
)

// stepAt is what to do with a path below root, or with root itself.
//
// The skip list never applies to the directory that was asked about:
// `eolwhen vendor` reads that vendor directory.
//
// Only the directory's own files are read. A link names a file that sits
// somewhere else, whose declarations are that directory's rather than this
// one's, and a pipe or a device named like a manifest holds no manifest at
// all. Both are passed over as quietly as a skipped directory is: nothing
// here was offered as a file of this directory in the first place.
func stepAt(root, path string, mode fs.FileMode) step {
	switch {
	case mode.IsDir() && path != root && skipped[filepath.Base(path)]:
		return stayOut
	case mode.IsRegular() && kindOf(below(root, path)) != unrecognized:
		return readIt
	}
	return passOver
}

// read is what one file holds. A file that was set aside holds nothing but
// the reason it was.
func read(root, path string, data []byte) Found {
	file := below(root, path)
	ds, us, reason := extract(kindOf(file), file, unmarked(data))
	if reason != "" {
		return Found{Skipped: []decl.Skipped{{File: file, Reason: reason}}}
	}
	return Found{Declared: ds, Unreadable: us}
}

// isNeeded reports whether nothing can be answered when a path cannot be
// opened. The directory that was asked about has to be readable; a corner of
// the tree that is not only costs whatever it held, and saying so beats
// refusing to answer at all.
func isNeeded(root, path string) bool { return path == root }

// unopened is a path the walk offered but could not open.
func unopened(root, path string, err error) Found {
	return Found{Unreadable: []decl.Unreadable{unreadableAt(root, path, err)}}
}

// unmarked is a file without the byte order mark some editors put in front of
// it. The mark says how the text is encoded and is no part of it, so it is no
// part of the first key or version in it either.
func unmarked(data []byte) []byte {
	return bytes.TrimPrefix(data, []byte("\ufeff"))
}

// below is the path of a file from the directory it was found in. Every path
// under a cleaned root starts with the root and a separator, which the root
// ends in already where it is the top of a disk.
//
// Which extractor reads a file depends on the directory it sits in, and a
// path that still carries the platform's separator would hide
// .github/workflows from the one that reads it.
func below(root, path string) string {
	const separator = string(filepath.Separator)
	return filepath.ToSlash(strings.TrimPrefix(path, strings.TrimSuffix(root, separator)+separator))
}

// unreadableAt words a path the walk offered but could not open, so that a
// file missing from the answer is never missing without a word.
func unreadableAt(root, path string, err error) decl.Unreadable {
	reason := "could not be read"
	if errors.Is(err, fs.ErrPermission) {
		reason = "could not be read: permission denied"
	}
	// Nothing was read, so there is no text to quote; the path is the whole
	// of what there is to say.
	return decl.Unreadable{Source: decl.Source{File: below(root, path)}, Reason: reason}
}

// kind is which package reads a file.
type kind int

const (
	unrecognized kind = iota
	runtimefileKind
	dockerfileKind
	composeKind
	toolfileKind
	gemfileKind
	composerjsonKind
	packagejsonKind
	pythonmanifestKind
	projectfileKind
	pomxmlKind
	workflowKind
)

// kindOf is the kind of the file at a path. Which package reads a file is
// settled by where it sits and what it is called, which is what lets each
// one know the software it is reading about without guessing. A workflow is
// the one that needs the directory too: a YAML file is only a workflow
// because of where it lives.
func kindOf(path string) kind {
	name := filepath.Base(path)
	if _, ok := runtimefile.Product(name); ok {
		return runtimefileKind
	}
	switch {
	case dockerfile.Matches(name):
		return dockerfileKind
	case compose.Matches(name):
		return composeKind
	case toolfile.Matches(name):
		return toolfileKind
	case gemfile.Matches(name):
		return gemfileKind
	case composerjson.Matches(name):
		return composerjsonKind
	case packagejson.Matches(name):
		return packagejsonKind
	case pythonmanifest.Matches(path):
		return pythonmanifestKind
	case projectfile.Matches(name):
		return projectfileKind
	case pomxml.Matches(name):
		return pomxmlKind
	case workflow.Matches(path):
		return workflowKind
	}
	return unrecognized
}

// extract reads one file of a kind. The last value is why it read nothing
// from the file, empty when it read it, and a file it read nothing from
// yields no declarations at all: half a file is not half a set of
// declarations.
//
// A Dockerfile, a Gemfile and a .nvmrc are read a line at a time. They have
// no document to parse, so there is no state the file could be in that leaves
// the whole of it unread, and nothing for one of them to set aside.
func extract(k kind, file string, data []byte) (ds []decl.Decl, us []decl.Unreadable, reason string) {
	switch k {
	case runtimefileKind:
		ds, us = runtimefile.Extract(file, data)
		return ds, us, ""
	case dockerfileKind:
		ds, us = dockerfile.Extract(file, data)
		return ds, us, ""
	case composeKind:
		return compose.Extract(file, data)
	case toolfileKind:
		return toolfile.Extract(file, data)
	case gemfileKind:
		ds, us = gemfile.Extract(file, data)
		return ds, us, ""
	case composerjsonKind:
		return composerjson.Extract(file, data)
	case packagejsonKind:
		return packagejson.Extract(file, data)
	case pythonmanifestKind:
		return pythonmanifest.Extract(file, data)
	case projectfileKind:
		return projectfile.Extract(file, data)
	case pomxmlKind:
		return pomxml.Extract(file, data)
	case workflowKind:
		return workflow.Extract(file, data)
	}
	return nil, nil, ""
}
