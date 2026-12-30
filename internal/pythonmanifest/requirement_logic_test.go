package pythonmanifest

import "testing"

// The forms are those of PEP 508.
func TestRequirement(t *testing.T) {
	for _, tt := range []struct {
		line, name, specifier string
		ok                    bool
	}{
		{"django==4.2.1", "django", "==4.2.1", true},
		{" zope.interface >= 5 , < 6 ", "zope.interface", ">= 5 , < 6", true},
		{"django", "django", "", true},
		{"requests [security,tests] >= 2.8.1", "requests", ">= 2.8.1", true},
		{"requests[security]", "requests", "", true},
		{"django==4.2 ; python_version >= '3.9'", "django", "==4.2", true},
		{"pip @ https://github.com/pypa/pip/archive/1.3.1.zip", "pip", "", true},
		{"django (==4.2)", "django", "==4.2", true},
		{"django (==4.2", "django", "(==4.2", true},
		{"requests[security", "", "", false},
		{"==4.2", "", "", false},
		{"[x]==4.2", "", "", false},
		{"; python_version >= '3.9'", "", "", false},
		{"@ https://example.com", "", "", false},
		{"é==1", "", "", false},
		{"", "", "", false},
	} {
		if name, specifier, ok := requirement(tt.line); name != tt.name || specifier != tt.specifier || ok != tt.ok {
			t.Errorf("requirement(%q) = %q, %q, %v, want %q, %q, %v", tt.line, name, specifier, ok, tt.name, tt.specifier, tt.ok)
		}
	}
}

func TestNameRune(t *testing.T) {
	for _, tt := range []struct {
		r    rune
		want bool
	}{
		{'a', true}, {'z', true}, {'A', true}, {'Z', true}, {'0', true}, {'9', true}, {'-', true}, {'_', true}, {'.', true},
		{'`', false}, {'{', false}, {'@', false}, {'[', false}, {'/', false}, {':', false}, {' ', false}, {'é', false}, {0, false}, {-1, false},
	} {
		if got := nameRune(tt.r); got != tt.want {
			t.Errorf("nameRune(%q) = %v, want %v", tt.r, got, tt.want)
		}
	}
}
