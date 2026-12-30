package ruby

import "testing"

// The versions are those the README of ruby/setup-ruby gives.
func TestRead(t *testing.T) {
	for _, tt := range []struct{ s, engine, version, reason string }{
		{"3.3", "ruby", "3.3", ""},
		{"3.3.1", "ruby", "3.3.1", ""},
		{"ruby-3.3", "ruby", "3.3", ""},
		{"ruby-3.4.0-preview1", "ruby", "3.4.0-preview1", ""},
		{"jruby-9.4", "jruby", "9.4", ""},
		{"truffleruby-24.0", "truffleruby", "24.0", ""},
		{"truffleruby+graalvm-24.0", "truffleruby+graalvm", "24.0", ""},
		{"ruby", "ruby", "", "names the newest stable release, not a version"},
		{"jruby", "jruby", "", "names the newest stable release, not a version"},
		{"truffleruby", "truffleruby", "", "names the newest stable release, not a version"},
		{"truffleruby+graalvm", "truffleruby+graalvm", "", "names the newest stable release, not a version"},
		{"head", "ruby", "head", "names a development build, not a version"},
		{"debug", "ruby", "debug", "names a development build, not a version"},
		{"asan", "ruby", "asan", "names a development build, not a version"},
		{"mingw", "ruby", "mingw", "names a development build, not a version"},
		{"mswin", "ruby", "mswin", "names a development build, not a version"},
		{"ucrt", "ruby", "ucrt", "names a development build, not a version"},
		{"ruby-head", "ruby", "head", "names a development build, not a version"},
		{"ruby-debug", "ruby", "debug", "names a development build, not a version"},
		{"jruby-head", "jruby", "head", "names a development build, not a version"},
		{"truffleruby+graalvm-head", "truffleruby+graalvm", "head", "names a development build, not a version"},
		// Only the reference implementation has the other builds.
		{"jruby-debug", "jruby", "debug", ""},
		{".ruby-version", "ruby", ".ruby-version", "defers to the file it names"},
		{".tool-versions", "ruby", ".tool-versions", "defers to the file it names"},
		{"mise.toml", "ruby", "mise.toml", "defers to the file it names"},
		// A name this does not know is left whole.
		{"mruby-3.3", "ruby", "mruby-3.3", ""},
		{"rbx-5.0", "ruby", "rbx-5.0", ""},
		{"ruby-", "ruby", "", ""},
		{"", "ruby", "", ""},
	} {
		if engine, version, reason := Read(tt.s); engine != tt.engine || version != tt.version || reason != tt.reason {
			t.Errorf("Read(%q) = %q, %q, %q, want %q, %q, %q", tt.s, engine, version, reason, tt.engine, tt.version, tt.reason)
		}
	}
}
