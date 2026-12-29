// Package pomxml reads the dependencies a Maven pom.xml declares: the parent
// it builds on, and each dependency it asks for by name and version.
//
// What a package name reaches is settled elsewhere. This package says only
// that the line named a Maven artifact, which is its group and its artifact
// together, and the catalog answers through the purls upstream publishes:
// org.springframework.boot/spring-boot-starter-web is Spring Boot because
// endoflife.date says so, while the rest of a manifest is software it does
// not track.
//
// A pom.xml does not close over itself the way the other manifests do. A
// version may be a property, and a property may be set in a parent POM this
// file does not hold; a dependency may carry no version at all, the parent
// deciding it. What is read is what the file settles on its own: a literal
// version, and one written in terms of the project's own properties and
// coordinates. The rest names no version here, and Maven is the one that
// resolves it.
package pomxml

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/xmlfile"
)

// Ecosystem is the purl type a Maven artifact belongs to.
const Ecosystem = "maven"

// Matches reports whether a file is a Maven POM.
func Matches(name string) bool { return name == "pom.xml" }

// inherited is what is said about a dependency with no version of its own,
// which is the usual way a POM inheriting from a parent is written.
const inherited = "names no version here, so the POM it inherits from decides"

// Extract reads the parent and every dependency a POM declares.
//
// A file that does not parse is read as nothing at all, and whole: half a
// file is not half a set of declarations, and the tool that owns it reports
// a broken one better than this one can. It earns no complaint, a file
// mid-edit not being a declaration that could not be read, and comes back as
// the reason it was set aside, which --verbose and --json account for.
func Extract(file string, data []byte) ([]decl.Decl, []decl.Unreadable, string) {
	p, skipped := parse(data)
	if skipped != "" {
		return nil, nil, skipped
	}
	var ds []decl.Decl
	var us []decl.Unreadable
	for _, c := range p.coords {
		group, artifact := p.expand(c.group), p.expand(c.artifact)
		if group == "" || artifact == "" {
			// Maven needs both to name an artifact, and so does a purl.
			continue
		}
		src := decl.Source{File: file, Line: c.line}
		name := group + "/" + artifact
		v, reason := resolve(p.expand(c.version))
		if reason != "" {
			// Each of these leaves the version to Maven on purpose, so
			// there is nothing here to place and nothing to go and change.
			us = append(us, decl.Unreadable{
				Source:    src,
				Ecosystem: Ecosystem,
				Product:   name,
				Text:      c.version,
				Reason:    reason,
				Moving:    true,
			})
			continue
		}
		ds = append(ds, decl.Decl{Ecosystem: Ecosystem, Product: name, Version: v, Source: src})
	}
	return ds, us, ""
}

// resolve reads the version a dependency asks for, its references already
// standing for what this file sets. reason is empty when the file settles a
// version, and otherwise says which way it does not.
//
// There are four ways, and they are not the same thing to read. A dependency
// may carry no version, the parent deciding it. It may be written in terms
// of a property this file does not settle, which a parent POM sets and this
// does not hold. It may name a range, or ask for whatever is newest. Each
// leaves the choice to Maven, which is a resolver this tool does not run.
func resolve(version string) (v, reason string) {
	v = strings.TrimSpace(version)
	if only := reOnly.FindStringSubmatch(v); only != nil {
		return only[1], ""
	}
	switch {
	case v == "":
		return "", inherited
	case strings.Contains(v, "${"):
		return "", "takes its version from a property this file does not settle"
	case v == "LATEST", v == "RELEASE":
		return "", "asks for whatever is newest, not a version"
	// A range admits a stretch of versions rather than one, and which of
	// them is built with is settled when the build runs.
	case strings.ContainsAny(v, "[](),"):
		return "", "names a range of versions rather than one, so the build decides which one"
	}
	return v, ""
}

// reOnly matches a range holding one version, which is how Maven writes that
// it must be that one: [1.2] asks for 1.2 more firmly than 1.2 does.
var reOnly = regexp.MustCompile(`^\[([^][(),{}\s]+)\]$`)

// reReference matches a reference to a value, up to the first closing brace
// as Maven reads one.
var reReference = regexp.MustCompile(`\$\{([^}]*)\}`)

// pom is what a POM says that its declarations are read from: the artifacts
// it names, the properties it sets, and its own coordinates, by the names a
// reference calls them.
type pom struct {
	coords []coord
	props  map[string]string
	own    map[string]string
}

// expand is a text with each reference this file settles standing for its
// value, which may be written with references of its own. One it does not
// settle stays as written, and so does one that comes back to itself, which
// Maven refuses to build.
func (p pom) expand(text string, within ...string) string {
	return reReference.ReplaceAllStringFunc(text, func(ref string) string {
		name := ref[len("${") : len(ref)-len("}")]
		v, ok := p.value(name)
		if !ok || slices.Contains(within, name) {
			return ref
		}
		return p.expand(v, append(slices.Clone(within), name)...)
	})
}

// value is what a reference stands for. A name under project., or pom. as it
// was once written, is the project's own before it is a property; a name
// with neither is a property first, and then the project's all the same.
func (p pom) value(name string) (string, bool) {
	for _, prefix := range []string{"project.", "pom."} {
		if field, ok := strings.CutPrefix(name, prefix); ok {
			if v, ok := p.own[field]; ok {
				return v, true
			}
		}
	}
	if v, ok := p.props[name]; ok {
		return v, true
	}
	v, ok := p.own[name]
	return v, ok
}

// coordinates is what the project's own fields come to: the ones it writes,
// its parent's under parent., and its parent's group and version where it
// writes none, since it inherits those.
func coordinates(written map[string]string, parent coord) map[string]string {
	own := map[string]string{}
	set := func(name, v string) {
		if v != "" {
			own[name] = v
		}
	}
	set("groupId", parent.group)
	set("version", parent.version)
	set("parent.groupId", parent.group)
	set("parent.artifactId", parent.artifact)
	set("parent.version", parent.version)
	for name, v := range written {
		set(name, v)
	}
	return own
}

// coord is one artifact a POM names: its group, its artifact, the version as
// written, and the line to send a reader to.
type coord struct {
	group    string
	artifact string
	version  string
	line     int
}

// parse walks the document, gathering the artifacts it names, the
// properties it sets and the coordinates it has. All are needed before any
// can be read, a property being allowed to sit after the dependency that
// uses it.
//
// Maven reads a character written by name, as &copy; is in a project's
// description, whether or not the file says what the name stands for.
func parse(data []byte) (pom, string) {
	data = xmlfile.UTF8(data)
	dec := xmlfile.NewDecoder(data)
	dec.Entity = xml.HTMLEntity
	var path []string
	var coords []coord
	var parent coord
	props, written := map[string]string{}, map[string]string{}
	for {
		t, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return pom{coords, props, coordinates(written, parent)}, ""
			}
			return pom{}, decl.NotXML
		}
		switch t := t.(type) {
		case xml.StartElement:
			path = append(path, t.Name.Local)
			switch {
			case names(path):
				c, ok := artifact(dec, data)
				if !ok {
					return pom{}, decl.NotXML
				}
				coords = append(coords, c)
				if len(path) == 2 {
					parent = c
				}
				path = path[:len(path)-1]
			case sets(path), identifies(path):
				v, ok := text(dec)
				if !ok {
					return pom{}, decl.NotXML
				}
				into := props
				if len(path) == 2 {
					into = written
				}
				into[t.Name.Local] = v
				path = path[:len(path)-1]
			}
		case xml.EndElement:
			path = path[:len(path)-1]
		}
	}
}

// names reports whether the element just entered names an artifact: the
// parent a POM builds on, or one of its dependencies. A dependency is read
// wherever it is declared — under a profile, or in the dependencyManagement
// that decides versions for the modules below — because each of those is the
// project saying which version it builds with.
func names(path []string) bool {
	if len(path) < 2 {
		return false
	}
	switch last, up := path[len(path)-1], path[len(path)-2]; {
	case last == "parent" && up == "project":
		return true
	case last == "dependency" && up == "dependencies":
		return true
	}
	return false
}

// sets reports whether the element just entered sets a property, which is a
// child of the project's own properties and of nothing else.
//
// A profile may set its own, and two profiles may set the same one to
// different values; which of them applies is settled when the build runs, so
// none of them is read. A profile's dependencies are read all the same: each
// names a version the project builds with somewhere, and a version is what a
// row is about.
func sets(path []string) bool {
	return len(path) == 3 && path[0] == "project" && path[1] == "properties"
}

// identifies reports whether the element just entered is one of the
// project's own coordinates.
func identifies(path []string) bool {
	return len(path) == 2 && path[0] == "project" && slices.Contains([]string{"groupId", "artifactId", "version"}, path[1])
}

// artifact reads the group, artifact and version of the element just
// entered, up to its end tag. The line kept is the version's, that being the
// line to go and change; an artifact with no version of its own keeps the
// line it was named on.
func artifact(dec *xml.Decoder, data []byte) (coord, bool) {
	c := coord{line: lineAt(data, dec.InputOffset())}
	for {
		t, err := dec.Token()
		if err != nil {
			return coord{}, false
		}
		switch t := t.(type) {
		case xml.StartElement:
			line := lineAt(data, dec.InputOffset())
			// text reads to this element's own end tag, so what sits deeper
			// is passed over: the groupId of an exclusion is not the
			// dependency's own.
			v, ok := text(dec)
			if !ok {
				return coord{}, false
			}
			switch t.Name.Local {
			case "groupId":
				c.group = v
			case "artifactId":
				c.artifact = v
			case "version":
				c.version, c.line = v, line
			}
		case xml.EndElement:
			return c, true
		}
	}
}

// text reads the character data of the element the decoder has just entered,
// up to its end tag. Markup inside it is passed over: a version is the text,
// and an element carrying anything else carries no more of one for it.
func text(dec *xml.Decoder) (string, bool) {
	var b strings.Builder
	for {
		t, err := dec.Token()
		if err != nil {
			return "", false
		}
		switch t := t.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.StartElement:
			if err := dec.Skip(); err != nil {
				return "", false
			}
		case xml.EndElement:
			return strings.TrimSpace(b.String()), true
		}
	}
}

// lineAt is the line an offset falls on, counted from 1.
func lineAt(data []byte, offset int64) int {
	return 1 + bytes.Count(data[:offset], []byte("\n"))
}
