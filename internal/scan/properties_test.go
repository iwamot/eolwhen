package scan

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
)

// files are names an extractor reads, with a file of its kind and what that
// file declares.
var files = map[string]struct {
	body, product, version string
}{
	".python-version":  {"3.9", "python", "3.9"},
	"go.mod":           {"go 1.16", "go", "1.16"},
	"Dockerfile":       {"FROM redis:5", "redis", "5"},
	"compose.yml":      {"services: {db: {image: 'redis:6'}}", "redis", "6"},
	"mise.toml":        {"[tools]\nnode = '18'", "node", "18"},
	".tool-versions":   {"node 20", "node", "20"},
	"Gemfile":          {"gem 'rails', '~> 6.1.0'", "rails", "~> 6.1.0"},
	"composer.json":    {`{"require": {"a/b": "^8.0"}}`, "a/b", "^8.0"},
	"package.json":     {`{"dependencies": {"next": "~13.4.1"}}`, "next", "~13.4.1"},
	"pyproject.toml":   {"[project]\ndependencies = ['django==4.2.0']", "django", "==4.2.0"},
	"requirements.txt": {"django==4.1.0", "django", "==4.1.0"},
	"App.csproj":       {"<P><PropertyGroup><TargetFramework>net6.0</TargetFramework></PropertyGroup></P>", "dotnet", "6.0"},
	"pom.xml":          {"<project><parent><groupId>g</groupId><artifactId>a</artifactId><version>1</version></parent></project>", "g/a", "1"},
}

const jobs = "jobs: {a: {runs-on: macos-13}}"

// TestExtractorForReadsAFileByWhereItIs puts every file at the top and
// further down, and tells which extractor came back by what it reads in one
// of its own files.
func TestExtractorForReadsAFileByWhereItIs(t *testing.T) {
	check := func(path, body, product, version string) {
		t.Helper()
		extract, ok := extractorFor(path)
		if !ok {
			t.Errorf("extractorFor(%q) finds none", path)
			return
		}
		ds, us, skipped := extract(path, []byte(body))
		if len(ds) != 1 || ds[0].Product != product || ds[0].Version != version || ds[0].Source.File != path || us != nil || skipped != "" {
			t.Errorf("extractorFor(%q) reads %+v, %+v, %q; want %s %s", path, ds, us, skipped, product, version)
		}
	}
	for name, f := range files {
		for _, dir := range []string{"", "app/", "a/b/", ".github/workflows/"} {
			check(dir+name, f.body, f.product, f.version)
		}
	}
	for _, name := range []string{"ci.yml", "release.yaml"} {
		check(".github/workflows/"+name, jobs, "github-actions-runner-images", "macos-13")
		for _, dir := range []string{"", ".github/", "app/.github/workflows/", "workflows/"} {
			if extract, ok := extractorFor(dir + name); ok || extract != nil {
				t.Errorf("extractorFor(%q) finds one", dir+name)
			}
		}
	}
	for _, name := range []string{"", "README.md", "main.go", "go.sum", "package-lock.json", "Gemfile.lock", "x.toml"} {
		for _, dir := range []string{"", "app/", ".github/workflows/", "Dockerfile/"} {
			if extract, ok := extractorFor(dir + name); ok && name != "" || (extract != nil) != ok {
				t.Errorf("extractorFor(%q) finds one", dir+name)
			}
		}
	}
}

// TestWholeAddsThatNothingWasSetAside adapts extractors that hand back every
// choice of the two lists.
func TestWholeAddsThatNothingWasSetAside(t *testing.T) {
	for _, ds := range [][]decl.Decl{nil, {}, {{Product: "a"}}} {
		for _, us := range [][]decl.Unreadable{nil, {}, {{Text: "b"}}} {
			for _, file := range []string{"", "a/Gemfile"} {
				var asked []string
				gotDs, gotUs, skipped := whole(func(file string, data []byte) ([]decl.Decl, []decl.Unreadable) {
					asked = append(asked, file, string(data))
					return ds, us
				})(file, []byte("body"))
				if !slices.Equal(gotDs, ds) || !slices.Equal(gotUs, us) || skipped != "" || !slices.Equal(asked, []string{file, "body"}) {
					t.Errorf("whole of %q = %+v, %+v, %q, having asked %q", file, gotDs, gotUs, skipped, asked)
				}
			}
		}
	}
}

// TestUnreadableAtNamesThePathAndTheReason wraps each error in every depth.
func TestUnreadableAtNamesThePathAndTheReason(t *testing.T) {
	for err, reason := range map[error]string{
		fs.ErrPermission: "could not be read: permission denied", fs.ErrNotExist: "could not be read", errors.New("permission denied"): "could not be read",
	} {
		for _, err := range []error{err, &fs.PathError{Op: "open", Path: "x", Err: err}, fmt.Errorf("a: %w", &fs.PathError{Err: err})} {
			for _, root := range []string{"/repo", "/a/b", "app"} {
				for _, rel := range []string{"Gemfile", "a/b/Gemfile", "app"} {
					want := decl.Unreadable{Source: decl.Source{File: rel}, Reason: reason}
					if got := unreadableAt(root, root+string(filepath.Separator)+filepath.FromSlash(rel), err); got != want {
						t.Errorf("unreadableAt(%q, %q, %v) = %+v; want %+v", root, rel, err, got, want)
					}
				}
			}
		}
	}
}

// TestBelowIsThePathFromTheRoot joins a file to every root, the top of the
// disk among them.
func TestBelowIsThePathFromTheRoot(t *testing.T) {
	for _, root := range []string{"/", "/repo", "/a/b", ".", "app"} {
		for _, rel := range []string{"Gemfile", ".github/workflows/ci.yml", "app/Gemfile", "repo"} {
			root := filepath.FromSlash(root)
			path := filepath.Join(root, filepath.FromSlash(rel))
			if root == "." {
				// WalkDir gives what is in the current directory without it.
				path = filepath.FromSlash(rel)
			}
			if got := below(root, path); got != rel {
				t.Errorf("below(%q, %q) = %q; want %q", root, path, got, rel)
			}
		}
	}
}

// TestUnmarkedTakesOffOneMarkAtTheStart puts the mark before, inside and
// after a text.
func TestUnmarkedTakesOffOneMarkAtTheStart(t *testing.T) {
	const mark = "\xef\xbb\xbf"
	for _, text := range []string{"", "FROM a", "a" + mark, "\xef\xbb", "\xff\xfea"} {
		if got := string(unmarked([]byte(text))); got != text {
			t.Errorf("unmarked(%q) = %q; want it whole", text, got)
		}
		for _, text := range []string{text, mark + text} {
			if got := string(unmarked([]byte(mark + text))); got != text {
				t.Errorf("unmarked(%q) = %q; want %q", mark+text, got, text)
			}
		}
	}
}
