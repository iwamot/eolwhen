package python

import "testing"

// The first are the requests uv documents for a Python version, and then
// those setup-python does.
func TestRead(t *testing.T) {
	for _, tt := range []struct{ s, engine, version, reason string }{
		{"3", "python", "3", ""},
		{"3.12", "python", "3.12", ""},
		{"3.12.3", "python", "3.12.3", ""},
		{"3.13t", "python", "3.13", ""},
		{"3.13+freethreaded", "python", "3.13", ""},
		{"cpython@3.12", "python", "3.12", ""},
		{"cpython3.12", "python", "3.12", ""},
		{"cpython-3.12.3-macos-aarch64-none", "python", "3.12.3", ""},
		{"cpython-3.12-any-any-any", "python", "3.12", ""},
		{"cpython-3.12-linux", "python", "3.12", ""},
		{"cpython-3.12-windows-x86_64-none", "python", "3.12", ""},
		{"python3.12", "python", "3.12", ""},
		{"python-3.12", "python", "3.12", ""},
		{"v3.12", "python", "3.12", ""},
		{"pypy3.10", "pypy", "3.10", ""},
		{"pypy@3.10", "pypy", "3.10", ""},
		{"pypy-3.10", "pypy", "3.10", ""},
		{"graalpy-24.0", "graalpy", "24.0", ""},
		{"3.13t-dev", "python", "3.13", ""},
		{"3.14-dev", "python", "3.14", ""},
		// More than a build is left as it is.
		{"3.13.0rc1", "python", "3.13.0rc1", ""},
		{"3.12-slim", "python", "3.12-slim", ""},
		{"pypy3.10-v7.3.17", "pypy", "3.10-v7.3.17", ""},
		{"3.x", "python", "3.x", ""},
		// No version is in these.
		{"pypy", "python", "pypy", ""},
		{"cpython", "python", "cpython", ""},
		{"miniconda3-latest", "python", "miniconda3-latest", ""},
		{"CPython3.12", "python", "CPython3.12", ""},
		{" 3.12", "python", " 3.12", ""},
		{"", "python", "", ""},
	} {
		if engine, version, reason := Read(tt.s); engine != tt.engine || version != tt.version || reason != tt.reason {
			t.Errorf("Read(%q) = %q, %q, %q, want %q, %q, %q", tt.s, engine, version, reason, tt.engine, tt.version, tt.reason)
		}
	}
}
