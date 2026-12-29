package image

import (
	"slices"
	"strings"
	"testing"
)

// repository is a name as a reference writes it, the software it comes to,
// and whether that is one of Docker's official images.
type repository struct {
	written, product string
	official         bool
}

// repositories spell official images in every way there is to, beside names
// that come close to one and are somebody else's.
func repositories() []repository {
	var out []repository
	for _, name := range []string{"python", "node", "debian", "scratch-like"} {
		for _, prefix := range []string{
			"", "library/", "docker.io/", "docker.io/library/", "index.docker.io/", "index.docker.io/library/",
			"registry-1.docker.io/", "registry-1.docker.io/library/", "public.ecr.aws/docker/library/",
		} {
			out = append(out, repository{prefix + name, name, true})
		}
		for _, prefix := range []string{
			"acme/", "ghcr.io/acme/", "registry.corp:5000/", "localhost:5000/library/", "public.ecr.aws/acme/", "public.ecr.aws/docker/",
			"public.ecr.aws/docker/library/acme/", "ghcr.io/library/", "ghcr.io/", "library.corp/",
		} {
			out = append(out, repository{prefix + name, prefix + name, false})
		}
		// Docker Hub's own host comes off a namespace on it too.
		for _, host := range []string{"docker.io/", "index.docker.io/", "registry-1.docker.io/"} {
			out = append(out, repository{host + "acme/" + name, "acme/" + name, false})
		}
	}
	return out
}

// versions are what a tag may start with: the version of the image's own
// software, or, where that is left out, the distribution under it.
var versions = []struct {
	written, version string
	names            []Named
}{
	{"3.7", "3.7", nil}, {"18.04", "18.04", nil}, {"7", "7", nil}, {"3.9.10", "3.9.10", nil}, {"v2.1", "2.1", nil}, {"v20", "20", nil},
	{"bookworm", "bookworm", []Named{{Version: "bookworm"}}}, {"vivid", "vivid", []Named{{Version: "vivid"}}}, {"fpm", "fpm", []Named{{Version: "fpm"}}},
	{"alpine3.14", "alpine3.14", []Named{{Product: "alpine", Version: "3.14"}}},
}

// segment is a part of an official image's tag, and what it declares of the
// distribution under the image.
type segment struct {
	written string
	names   []Named
}

// segments are parts of a tag that are no version of the image's own.
var segments = []segment{
	{"slim", []Named{{Version: "slim"}}},
	{"bookworm", []Named{{Version: "bookworm"}}},
	{"alpine", []Named{{Version: "alpine"}}},
	{"alpine3.19", []Named{{Product: "alpine", Version: "3.19"}}},
	{"alpine3", []Named{{Product: "alpine", Version: "3"}}},
	{"alpinelinux", []Named{{Version: "alpinelinux"}}},
	{"alpinex3", nil}, {"ltsc2022", nil}, {"jre17", nil}, {"20230624", nil}, {"SLIM", nil}, {"Slim", nil}, {"", nil}, {"a_b", nil},
}

// TestOfficialNameIsOneNameInTheLibrary reads every spelling of a name.
func TestOfficialNameIsOneNameInTheLibrary(t *testing.T) {
	for _, r := range repositories() {
		if got, official := officialName(r.written); got != r.product || official != r.official {
			t.Errorf("officialName(%q) = %q, %v; want %q, %v", r.written, got, official, r.product, r.official)
		}
	}
	for _, name := range []string{"", "library/", "docker.io/", "docker.io/library/"} {
		if got, official := officialName(name); got != "" || official {
			t.Errorf("officialName(%q) = %q, %v; want no name", name, got, official)
		}
	}
}

// TestSplitTakesAReferenceApart joins every name with every tag and digest.
// The colon of a registry's port is no tag's, and neither are those a variable
// holds.
func TestSplitTakesAReferenceApart(t *testing.T) {
	names := []string{"", "$X/python", "registry.corp:5000/a/b", "$IMAGE", "${IMAGE:-python:3.12}", "${REGISTRY:-docker.io/}python"}
	for _, r := range repositories() {
		names = append(names, r.written)
	}
	for _, name := range names {
		for _, tag := range []string{"", "3.7", "3.7-slim", "latest", "$V", "${V}", "${V:-3.12}", "${V:-3.12}-${BASE:-slim/x@y}"} {
			for _, sum := range []string{"", digest, "${DIGEST:-sha256:abc}"} {
				ref := name
				if tag != "" {
					ref += ":" + tag
				}
				if sum != "" {
					ref += "@" + sum
				}
				if gotName, gotTag, gotSum := split(ref); gotName != name || gotTag != tag || gotSum != sum {
					t.Errorf("split(%q) = %q, %q, %q; want %q, %q, %q", ref, gotName, gotTag, gotSum, name, tag, sum)
				}
			}
		}
	}
}

func TestSingleIsANameWithNoSlash(t *testing.T) {
	for _, name := range []string{"", "python", "a.b:c", "acme/python", "/", "python/", "/python"} {
		want := name
		if strings.Contains(name, "/") {
			want = ""
		}
		if got, ok := single(name); got != want || ok != (want != "") {
			t.Errorf("single(%q) = %q, %v; want %q", name, got, ok, want)
		}
	}
}

// TestVersionOfIsWhatIsInFrontOfTheDash writes every version with every
// variant after it.
func TestVersionOfIsWhatIsInFrontOfTheDash(t *testing.T) {
	for _, v := range versions {
		for _, variant := range []string{"", "-slim", "-slim-bookworm", "-20230624", "-", "-v1"} {
			if got := versionOf(v.written + variant); got != v.version {
				t.Errorf("versionOf(%q) = %q; want %q", v.written+variant, got, v.version)
			}
		}
	}
}

// TestWordIsLowercaseLettersAlone puts every byte in a word.
func TestWordIsLowercaseLettersAlone(t *testing.T) {
	for b := range 256 {
		for _, s := range []string{string([]byte{byte(b)}), string([]byte{'a', byte(b), 'z'})} {
			if got, want := word(s), b >= 'a' && b <= 'z'; got != want {
				t.Errorf("word(%q) = %v; want %v", s, got, want)
			}
		}
	}
	if word("") {
		t.Error("word of nothing is true")
	}
}

// TestBaseReadsEverySegment writes up to three segments of a tag, the first
// of which is the version of an image that is a distribution itself.
func TestBaseReadsEverySegment(t *testing.T) {
	parts := slices.Clone(segments)
	for _, v := range []string{"3.7", "18.04", "v2.1", "20230624"} {
		parts = append(parts, segment{v, nil})
	}
	check := func(first segment, rest ...segment) {
		tag := first.written
		var after []Named
		for _, s := range rest {
			tag += "-" + s.written
			after = append(after, s.names...)
		}
		for product, own := range map[string][]Named{"python": first.names, "node": first.names, "buildpack-deps": first.names, "debian": nil, "ubuntu": nil} {
			if got, want := base(product, tag), slices.Concat(own, after); !slices.Equal(got, want) {
				t.Errorf("base(%q, %q) = %+v; want %+v", product, tag, got, want)
			}
		}
	}
	for _, a := range parts {
		check(a)
		for _, b := range parts {
			check(a, b)
			for _, c := range parts {
				check(a, b, c)
			}
		}
	}
}

func TestNumberedStartsWithADigit(t *testing.T) {
	for b := range 256 {
		for _, rest := range []string{"", "a", "1"} {
			s := string([]byte{byte(b)}) + rest
			if got, want := numbered(s), b >= '0' && b <= '9'; got != want {
				t.Errorf("numbered(%q) = %v; want %v", s, got, want)
			}
		}
	}
	if numbered("") {
		t.Error("numbered of nothing is true")
	}
}

const digest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"

// TestReadNamesTheImageAndItsBase writes every name with every version and
// with variants after it, with a digest and without. The segments are
// the official library's convention, and say nothing in a tag of anybody
// else's.
func TestReadNamesTheImageAndItsBase(t *testing.T) {
	variants := []struct {
		written string
		names   []Named
	}{
		{"", nil}, {"-SLIM", nil}, {"-slim-bookworm", []Named{{Version: "slim"}, {Version: "bookworm"}}},
		{"-alpine3.19", []Named{{Product: "alpine", Version: "3.19"}}},
	}
	for _, r := range repositories() {
		for _, v := range versions {
			for _, variant := range variants {
				want := []Named{{Product: r.product, Version: v.version}}
				if r.official {
					if r.product != "debian" {
						want = append(want, v.names...)
					}
					want = append(want, variant.names...)
				}
				for _, pinned := range []string{"", "@" + digest} {
					ref := r.written + ":" + v.written + variant.written + pinned
					ns, u, ok := Read(ref)
					if !ok || u != (Unread{}) || !slices.Equal(ns, want) {
						t.Errorf("Read(%q) = %+v, %+v, %v; want %+v", ref, ns, u, ok, want)
					}
				}
			}
		}
	}
}

// TestReadSaysWhyThereIsNoVersion writes every name with each thing that is
// no version where the version goes, and with a variable in the name.
func TestReadSaysWhyThereIsNoVersion(t *testing.T) {
	const variable = "takes its version from a variable"
	for _, r := range repositories() {
		for rest, want := range map[string]Unread{
			"":                         {Product: r.product, Reason: "names no tag, so it follows latest", Moving: true},
			":latest":                  {Product: r.product, Text: "latest", Reason: "names latest, not a version", Moving: true},
			":latest@" + digest:        {Product: r.product, Text: "latest", Reason: "names latest, not a version", Moving: true},
			"@" + digest:               {Product: r.product, Text: digest, Reason: "is pinned by digest, which does not say which version it is"},
			":${PYTHON_VERSION}":       {Product: r.product, Text: "${PYTHON_VERSION}", Reason: variable},
			":3.$MINOR-slim@" + digest: {Product: r.product, Text: "3.$MINOR-slim", Reason: variable},
		} {
			ns, u, ok := Read(r.written + rest)
			if ok || ns != nil || u != want {
				t.Errorf("Read(%q) = %+v, %+v, %v; want %+v", r.written+rest, ns, u, ok, want)
			}
			for _, ref := range []string{"${REGISTRY}" + r.written + rest, r.written + "$X" + rest, "$X/" + r.written + rest} {
				want := Unread{Text: ref, Reason: "takes its image from a variable, so its contents are not known here"}
				if ns, u, ok := Read(ref); ok || ns != nil || u != want {
					t.Errorf("Read(%q) = %+v, %+v, %v; want %+v", ref, ns, u, ok, want)
				}
			}
		}
	}
	for _, ref := range []string{"", ":3.7", "@" + digest, "library/", "docker.io/", "docker.io/library/:3.7"} {
		if ns, u, ok := Read(ref); ok || ns != nil || u != (Unread{Text: ref, Reason: "names no image"}) {
			t.Errorf("Read(%q) = %+v, %+v, %v; want it to name no image", ref, ns, u, ok)
		}
	}
}

// TestSkipIsScratchAlone holds that the empty image is skipped whatever
// follows its name, and that no other name is.
func TestSkipIsScratchAlone(t *testing.T) {
	for _, rest := range []string{"", ":latest", ":1.0", "@" + digest, ":1.0@" + digest} {
		if !Skip("scratch" + rest) {
			t.Errorf("Skip(%q) = false", "scratch"+rest)
		}
		names := []string{"", "acme/scratch", "scratch/scratch", "Scratch"}
		for _, r := range repositories() {
			names = append(names, r.written)
		}
		for _, name := range names {
			if Skip(name + rest) {
				t.Errorf("Skip(%q) = true", name+rest)
			}
		}
	}
}
