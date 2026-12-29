package ruby

import (
	"slices"
	"testing"
)

const (
	dev    = "names a development build, not a version"
	newest = "names the newest stable release, not a version"
)

// implementations are the names setup-ruby installs, with the words that
// name a development build of each.
var implementations = []struct {
	name   string
	builds []string
}{
	{"ruby", []string{"head", "debug", "asan", "mingw", "mswin", "ucrt"}},
	{"jruby", []string{"head"}},
	{"truffleruby", []string{"head"}},
	{"truffleruby+graalvm", []string{"head"}},
}

// written is everything a version could be given as: numbers, the word for
// every kind of build, and words that are neither.
var written = []string{
	"3.3", "2.6.5", "9.4", "9.4.8.0", "24.1", "3.5.0-preview1", "",
	"head", "debug", "asan", "mingw", "mswin", "ucrt", "foo", "HEAD", "head-1",
}

// TestReadTakesTheImplementationOffTheFront holds that a name and a dash
// are taken off whatever follows them, and that what follows is a
// development build only where that implementation has one of the name.
func TestReadTakesTheImplementationOffTheFront(t *testing.T) {
	for _, impl := range implementations {
		for _, v := range written {
			want := ""
			if slices.Contains(impl.builds, v) {
				want = dev
			}
			in := impl.name + "-" + v
			engine, version, reason := Read(in)
			if engine != impl.name || version != v || reason != want {
				t.Errorf("Read(%q) = %q, %q, %q; want %q, %q, %q", in, engine, version, reason, impl.name, v, want)
			}
		}
	}
}

// TestReadIsTheReferenceImplementationWithoutAName holds that a version
// with no name this knows is Ruby's, kept whole for the caller, another
// word before a dash included.
func TestReadIsTheReferenceImplementationWithoutAName(t *testing.T) {
	for _, prefix := range []string{"", "mruby-", "Ruby-", "graalvm-", "rubyx-"} {
		for _, v := range written {
			in := prefix + v
			want := ""
			if slices.Contains(implementations[0].builds, in) {
				want = dev
			}
			engine, version, reason := Read(in)
			if engine != "ruby" || version != in || reason != want {
				t.Errorf("Read(%q) = %q, %q, %q; want ruby, %q, %q", in, engine, version, reason, in, want)
			}
		}
	}
}

// TestReadOfANameAloneIsTheNewestRelease covers every implementation there
// is.
func TestReadOfANameAloneIsTheNewestRelease(t *testing.T) {
	for _, impl := range implementations {
		engine, version, reason := Read(impl.name)
		if engine != impl.name || version != "" || reason != newest {
			t.Errorf("Read(%q) = %q, %q, %q; want the newest %s", impl.name, engine, version, reason, impl.name)
		}
	}
}

// TestReadLeavesAFileToItself covers the files setup-ruby reads a version
// from, and that a name in front of one makes it no file.
func TestReadLeavesAFileToItself(t *testing.T) {
	for _, file := range []string{".ruby-version", ".tool-versions", "mise.toml"} {
		if engine, version, reason := Read(file); engine != "ruby" || version != file || reason != "defers to the file it names" {
			t.Errorf("Read(%q) = %q, %q, %q", file, engine, version, reason)
		}
		for _, impl := range implementations {
			if engine, version, reason := Read(impl.name + "-" + file); engine != impl.name || version != file || reason != "" {
				t.Errorf("Read(%q) = %q, %q, %q", impl.name+"-"+file, engine, version, reason)
			}
		}
	}
}
