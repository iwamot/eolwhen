package runtimefile

import (
	"reflect"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/span"
)

func TestImplementation(t *testing.T) {
	for _, tt := range []struct {
		f                              File
		text, product, version, reason string
	}{
		{File{Product: "python", Engine: "python"}, "pypy3.10", "pypy", "3.10", ""},
		{File{Product: "ruby", Engine: "ruby"}, "jruby-9.4", "jruby", "9.4", ""},
		{File{Product: "ruby", Engine: "ruby"}, "ruby-head", "ruby", "head", "names a development build, not a version"},
		{File{Product: "nodejs"}, "jruby-9.4", "nodejs", "jruby-9.4", ""},
		{File{Product: "nodejs"}, "", "nodejs", "", ""},
	} {
		if product, version, reason := tt.f.implementation(tt.text); product != tt.product || version != tt.version || reason != tt.reason {
			t.Errorf("%+v.implementation(%q) = %q, %q, %q, want %q, %q, %q", tt.f, tt.text, product, version, reason, tt.product, tt.version, tt.reason)
		}
	}
}

func TestLookup(t *testing.T) {
	for _, tt := range []struct {
		file string
		want int
		ok   bool
	}{
		{".python-version", 0, true},
		{"go.mod", 7, true},
		{".java-version", 0, false},
		{"", 0, false},
	} {
		if got, ok := lookup(tt.file); got != tt.want || ok != tt.ok {
			t.Errorf("lookup(%q) = %d, %v, want %d, %v", tt.file, got, ok, tt.want, tt.ok)
		}
	}
}

func TestProduct(t *testing.T) {
	for _, tt := range []struct {
		file, want string
		ok         bool
	}{
		{".python-version", "python", true},
		{".nvmrc", "nodejs", true},
		{".node-version", "nodejs", true},
		{".ruby-version", "ruby", true},
		{".php-version", "php", true},
		{".go-version", "go", true},
		{".terraform-version", "terraform", true},
		{"go.mod", "go", true},
		{"go.sum", "", false},
		{".java-version", "", false},
		{"", "", false},
	} {
		if got, ok := Product(tt.file); got != tt.want || ok != tt.ok {
			t.Errorf("Product(%q) = %q, %v, want %q, %v", tt.file, got, ok, tt.want, tt.ok)
		}
	}
}

func TestExtract(t *testing.T) {
	for _, tt := range []struct {
		path string
		data []byte
		ds   []decl.Decl
		us   []decl.Unreadable
	}{
		{"web/.nvmrc", []byte("# note\nregistry=https://example.com\nv20.11.0\n"), []decl.Decl{{Product: "nodejs", Version: "20.11.0", Source: decl.Source{File: "web/.nvmrc", Line: 3}}}, nil},
		{"go.mod", []byte("module x\n\ngo 1.21\n"), []decl.Decl{{Product: "go", Version: "1.21", Source: decl.Source{File: "go.mod", Line: 3}}}, nil},
		{".ruby-version", []byte("3.3"), []decl.Decl{{Product: "ruby", Version: "3.3", Source: decl.Source{File: ".ruby-version", Line: 1}}}, nil},
		{".php-version", []byte("system\n"), nil, []decl.Unreadable{{Product: "php", Text: "system", Reason: "defers to whatever is installed", Moving: true, Source: decl.Source{File: ".php-version", Line: 1}}}},
		{".java-version", []byte("17\n"), nil, nil},
		{".nvmrc", nil, nil, nil},
		{"", nil, nil, nil},
	} {
		if ds, us := Extract(tt.path, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("Extract(%q, %q) = %+v, %+v, want %+v, %+v", tt.path, tt.data, ds, us, tt.ds, tt.us)
		}
	}
}

func TestVersionLines(t *testing.T) {
	for _, tt := range []struct {
		path string
		f    File
		data []byte
		ds   []decl.Decl
		us   []decl.Unreadable
	}{
		{"f", File{Product: "python", Engine: "python"}, []byte("\ufeff3.12\r\n\r\npypy3.10 # note\r\nx\r\n"),
			[]decl.Decl{{Product: "python", Version: "3.12", Source: decl.Source{File: "f", Line: 1}}, {Product: "pypy", Version: "3.10", Source: decl.Source{File: "f", Line: 3}}},
			[]decl.Unreadable{{Product: "python", Text: "x", Reason: "is not a version", Source: decl.Source{File: "f", Line: 4}}}},
		{"f", File{Product: "php"}, nil, nil, nil},
	} {
		if ds, us := versionLines(tt.path, tt.f, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("versionLines(%q, %+v, %q) = %+v, %+v, want %+v, %+v", tt.path, tt.f, tt.data, ds, us, tt.ds, tt.us)
		}
	}
}

func TestVersionLine(t *testing.T) {
	for _, tt := range []struct {
		src  decl.Source
		f    File
		line string
		ds   []decl.Decl
		us   []decl.Unreadable
	}{
		{decl.Source{File: "f", Line: 1}, File{Product: "nodejs"}, "22", []decl.Decl{{Product: "nodejs", Version: "22", Source: decl.Source{File: "f", Line: 1}}}, nil},
		{decl.Source{File: "f", Line: 1}, File{Product: "python", Ranges: true}, ">=3.11,<3.12", []decl.Decl{{Product: "python", Version: ">=3.11,<3.12", Allows: span.Span{From: "3.11", Below: "3.12"}, Source: decl.Source{File: "f", Line: 1}}}, nil},
		{decl.Source{File: "f", Line: 1}, File{Product: "python", Ranges: true}, ">=3.11", nil, []decl.Unreadable{{Product: "python", Text: ">=3.11", Reason: "names no single version here, so whatever the host has decides which one", Moving: true, Source: decl.Source{File: "f", Line: 1}}}},
		{decl.Source{File: "f", Line: 1}, File{Product: "nodejs"}, ">=20", nil, []decl.Unreadable{{Product: "nodejs", Text: ">=20", Reason: "is not a version", Source: decl.Source{File: "f", Line: 1}}}},
		{decl.Source{}, File{Product: "nodejs", Settings: true}, "a=b", nil, nil},
		{decl.Source{File: "f", Line: 1}, File{Product: "nodejs"}, "a=b", nil, []decl.Unreadable{{Product: "nodejs", Text: "a=b", Reason: "is not a version", Source: decl.Source{File: "f", Line: 1}}}},
		{decl.Source{}, File{Product: "nodejs"}, "", nil, nil},
	} {
		if ds, us := versionLine(tt.src, tt.f, tt.line); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("versionLine(%+v, %+v, %q) = %+v, %+v, want %+v, %+v", tt.src, tt.f, tt.line, ds, us, tt.ds, tt.us)
		}
	}
}

func TestVersionWord(t *testing.T) {
	for _, tt := range []struct {
		src  decl.Source
		f    File
		line string
		ds   []decl.Decl
		us   []decl.Unreadable
	}{
		{decl.Source{File: "f", Line: 1}, File{Product: "nodejs", Prefixes: []string{"node-"}}, "node-v20.1  21", []decl.Decl{{Product: "nodejs", Version: "20.1", Source: decl.Source{File: "f", Line: 1}}}, nil},
		{decl.Source{File: "f", Line: 1}, File{Product: "nodejs"}, "lts/hydrogen", []decl.Decl{{Product: "nodejs", Version: "hydrogen", Source: decl.Source{File: "f", Line: 1}}}, nil},
		{decl.Source{File: "f", Line: 1}, File{Product: "nodejs"}, "hydrogen", nil, []decl.Unreadable{{Product: "nodejs", Text: "hydrogen", Reason: "is not a version", Source: decl.Source{File: "f", Line: 1}}}},
		{decl.Source{File: "f", Line: 1}, File{Product: "nodejs"}, "lts/*", nil, []decl.Unreadable{{Product: "nodejs", Text: "lts/*", Reason: "names a moving target, not a version", Moving: true, Source: decl.Source{File: "f", Line: 1}}}},
		{decl.Source{File: "f", Line: 1}, File{Product: "ruby", Engine: "ruby"}, "jruby-head", nil, []decl.Unreadable{{Product: "jruby", Text: "head", Reason: "names a development build, not a version", Moving: true, Source: decl.Source{File: "f", Line: 1}}}},
		{decl.Source{}, File{Product: "nodejs"}, "", nil, []decl.Unreadable{{Product: "nodejs", Reason: "is not a version"}}},
	} {
		if ds, us := versionWord(tt.src, tt.f, tt.line); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("versionWord(%+v, %+v, %q) = %+v, %+v, want %+v, %+v", tt.src, tt.f, tt.line, ds, us, tt.ds, tt.us)
		}
	}
}

func TestGoMod(t *testing.T) {
	for _, tt := range []struct {
		file string
		data []byte
		ds   []decl.Decl
		us   []decl.Unreadable
	}{
		{"go.mod", []byte("module x\r\n\r\ngo 1.21.3\r\ntoolchain go1.22.0\r\n"), []decl.Decl{{Product: "go", Version: "1.21.3", Source: decl.Source{File: "go.mod", Line: 3}}}, nil},
		{"go.mod", []byte("go x\n"), nil, []decl.Unreadable{{Product: "go", Text: "x", Reason: "is not a version", Source: decl.Source{File: "go.mod", Line: 1}}}},
		{"go.mod", []byte("module x\n"), nil, nil},
		{"go.mod", nil, nil, nil},
	} {
		if ds, us := goMod(tt.file, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("goMod(%q, %q) = %+v, %+v, want %+v, %+v", tt.file, tt.data, ds, us, tt.ds, tt.us)
		}
	}
}

// The lines are ones the go command reads.
func TestGoDirective(t *testing.T) {
	for _, tt := range []struct {
		lines   []string
		version string
		line    int
		ok      bool
	}{
		{[]string{"module x", "", "go 1.21"}, "1.21", 3, true},
		{[]string{"go\t 1.21 // note"}, "1.21", 1, true},
		{[]string{"  go 1.21rc1\r"}, "1.21rc1", 1, true},
		{[]string{"// go 1.1", "module go", "toolchain go1.22.0", "go 1.20", "go 1.21"}, "1.20", 4, true},
		{[]string{"go"}, "", 0, false},
		{[]string{"go1.21 x"}, "", 0, false},
		{nil, "", 0, false},
	} {
		if version, line, ok := goDirective(tt.lines); version != tt.version || line != tt.line || ok != tt.ok {
			t.Errorf("goDirective(%q) = %q, %d, %v, want %q, %d, %v", tt.lines, version, line, ok, tt.version, tt.line, tt.ok)
		}
	}
}

func TestContent(t *testing.T) {
	for _, tt := range []struct{ line, want string }{
		{" 3.12 # note\r", "3.12"},
		{"3.12#note", "3.12"},
		{"# note", ""},
		{"  ", ""},
		{"", ""},
	} {
		if got := content(tt.line); got != tt.want {
			t.Errorf("content(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func TestSetting(t *testing.T) {
	for _, tt := range []struct {
		line string
		want bool
	}{
		{"a=b", true}, {"a=", true}, {"=20", false}, {"20", false}, {"", false},
	} {
		if got := setting(tt.line); got != tt.want {
			t.Errorf("setting(%q) = %v, want %v", tt.line, got, tt.want)
		}
	}
}

func TestNormalize(t *testing.T) {
	for _, tt := range []struct {
		line     string
		prefixes []string
		want     string
	}{
		{"node-v20.1", []string{"node-", "nodejs-"}, "20.1"},
		{"nodejs-20.1", []string{"node-", "nodejs-"}, "20.1"},
		{"node-20.1", nil, "node-20.1"},
		{"lts/hydrogen", nil, "hydrogen"},
		{"v20", nil, "20"},
		{"vv20", nil, "v20"},
		{"node-node-20", []string{"node-"}, "node-20"},
		{"", []string{"node-"}, ""},
	} {
		if got := normalize(tt.line, tt.prefixes); got != tt.want {
			t.Errorf("normalize(%q, %q) = %q, want %q", tt.line, tt.prefixes, got, tt.want)
		}
	}
}

func TestCodename(t *testing.T) {
	for _, tt := range []struct {
		s    string
		want bool
	}{
		{"hydrogen", true}, {"az", true}, {"latest", false}, {"*", false}, {"-1", false}, {"Hydrogen", false}, {"a{", false}, {"a`", false}, {"", false},
	} {
		if got := codename(tt.s); got != tt.want {
			t.Errorf("codename(%q) = %v, want %v", tt.s, got, tt.want)
		}
	}
}

func TestLooksLikeVersion(t *testing.T) {
	for _, tt := range []struct {
		s    string
		want bool
	}{
		{"0", true}, {"9.x", true}, {"v9", false}, {"/", false}, {":", false}, {"", false},
	} {
		if got := looksLikeVersion(tt.s); got != tt.want {
			t.Errorf("looksLikeVersion(%q) = %v, want %v", tt.s, got, tt.want)
		}
	}
}

func TestReason(t *testing.T) {
	for _, tt := range []struct {
		text, want string
		moving     bool
	}{
		{"lts/*", "names a moving target, not a version", true},
		{"lts", "names a moving target, not a version", true},
		{"node", "names a moving target, not a version", true},
		{"latest", "names a moving target, not a version", true},
		{"stable", "names a moving target, not a version", true},
		{"latest:^1.5", "names the newest release matching a pattern, not a version", true},
		{"min-required", "defers to what the configuration requires", true},
		{"system", "defers to whatever is installed", true},
		{"iojs", "is not a version", false},
		{"", "is not a version", false},
	} {
		if got, moving := reason(tt.text); got != tt.want || moving != tt.moving {
			t.Errorf("reason(%q) = %q, %v, want %q, %v", tt.text, got, moving, tt.want, tt.moving)
		}
	}
}
