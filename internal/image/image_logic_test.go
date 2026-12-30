package image

import (
	"slices"
	"testing"
)

func TestSkip(t *testing.T) {
	for _, tt := range []struct {
		ref  string
		want bool
	}{
		{"scratch", true},
		{"scratch:latest", true},
		{"acme/scratch", false},
		{"python:3.12", false},
		{"", false},
	} {
		if got := Skip(tt.ref); got != tt.want {
			t.Errorf("Skip(%q) = %v, want %v", tt.ref, got, tt.want)
		}
	}
}

func TestRead(t *testing.T) {
	for _, tt := range []struct {
		ref  string
		want []Named
		u    Unread
		ok   bool
	}{
		{"python:3.12", []Named{{"python", "3.12"}}, Unread{}, true},
		{"python:3.12-slim-bookworm", []Named{{"python", "3.12"}, {"", "slim"}, {"", "bookworm"}}, Unread{}, true},
		{"docker.io/library/node:20-alpine3.19", []Named{{"node", "20"}, {"alpine", "3.19"}}, Unread{}, true},
		{"debian:bookworm-slim", []Named{{"debian", "bookworm"}, {"", "slim"}}, Unread{}, true},
		{"python:3.12@sha256:abc", []Named{{"python", "3.12"}}, Unread{}, true},
		// Another publisher's tag says nothing of what it stands on.
		{"opensearchproject/opensearch:2.11-bookworm", []Named{{"opensearchproject/opensearch", "2.11"}}, Unread{}, true},
		{"registry.example.com:5000/python:3.12", []Named{{"registry.example.com:5000/python", "3.12"}}, Unread{}, true},
		{"python", nil, Unread{Product: "python", Reason: "names no tag, so it follows latest", Moving: true}, false},
		{"python:", nil, Unread{Product: "python", Reason: "names no tag, so it follows latest", Moving: true}, false},
		{"python:latest", nil, Unread{Product: "python", Text: "latest", Reason: "names latest, not a version", Moving: true}, false},
		{"python@sha256:abc", nil, Unread{Product: "python", Text: "sha256:abc", Reason: "is pinned by digest, which does not say which version it is"}, false},
		{"python:latest@sha256:abc", nil, Unread{Product: "python", Text: "latest", Reason: "names latest, not a version", Moving: true}, false},
		{"python:${VERSION:-3.12}", nil, Unread{Product: "python", Text: "${VERSION:-3.12}", Reason: "takes its version from a variable"}, false},
		{"python:$V@sha256:abc", nil, Unread{Product: "python", Text: "$V", Reason: "takes its version from a variable"}, false},
		{"${IMAGE}:3.12", nil, Unread{Text: "${IMAGE}:3.12", Reason: "takes its image from a variable, so its contents are not known here"}, false},
		{"$IMAGE", nil, Unread{Text: "$IMAGE", Reason: "takes its image from a variable, so its contents are not known here"}, false},
		{":3.12", nil, Unread{Text: ":3.12", Reason: "names no image"}, false},
		{"", nil, Unread{Reason: "names no image"}, false},
	} {
		if got, u, ok := Read(tt.ref); !slices.Equal(got, tt.want) || u != tt.u || ok != tt.ok {
			t.Errorf("Read(%q) = %+v, %+v, %v, want %+v, %+v, %v", tt.ref, got, u, ok, tt.want, tt.u, tt.ok)
		}
	}
}

func TestBase(t *testing.T) {
	for _, tt := range []struct {
		product, tag string
		want         []Named
	}{
		{"python", "3.12-slim-bookworm", []Named{{"", "slim"}, {"", "bookworm"}}},
		{"node", "20-alpine3.19", []Named{{"alpine", "3.19"}}},
		{"node", "20-alpine", []Named{{"", "alpine"}}},
		{"python", "bullseye", []Named{{"", "bullseye"}}},
		{"debian", "bookworm-slim", []Named{{"", "slim"}}},
		{"ubuntu", "noble", nil},
		{"mcr", "ltsc2022-3.0-UBI-ubi9", nil},
		{"python", "3.12", nil},
		{"python", "", nil},
		{"debian", "", nil},
	} {
		if got := base(tt.product, tt.tag); !slices.Equal(got, tt.want) {
			t.Errorf("base(%q, %q) = %+v, want %+v", tt.product, tt.tag, got, tt.want)
		}
	}
}

func TestNumbered(t *testing.T) {
	for _, tt := range []struct {
		s    string
		want bool
	}{
		{"3.19", true}, {"0", true}, {"9x", true}, {"v3", false}, {"/", false}, {":", false}, {"", false},
	} {
		if got := numbered(tt.s); got != tt.want {
			t.Errorf("numbered(%q) = %v, want %v", tt.s, got, tt.want)
		}
	}
}

func TestWord(t *testing.T) {
	for _, tt := range []struct {
		s    string
		want bool
	}{
		{"bookworm", true}, {"az", true}, {"ltsc2022", false}, {"Bookworm", false}, {"book worm", false}, {"a{", false}, {"a`", false}, {"é", false}, {"", false},
	} {
		if got := word(tt.s); got != tt.want {
			t.Errorf("word(%q) = %v, want %v", tt.s, got, tt.want)
		}
	}
}

func TestSplit(t *testing.T) {
	for _, tt := range []struct{ ref, name, tag, digest string }{
		{"python", "python", "", ""},
		{"python:3.12", "python", "3.12", ""},
		{"python:3.12@sha256:abc", "python", "3.12", "sha256:abc"},
		{"python@sha256:abc", "python", "", "sha256:abc"},
		{"localhost:5000/python", "localhost:5000/python", "", ""},
		{"localhost:5000/python:3.12", "localhost:5000/python", "3.12", ""},
		{"python:${VERSION:-3.12}", "python", "${VERSION:-3.12}", ""},
		{"${IMAGE:-a/b:1@c}", "${IMAGE:-a/b:1@c}", "", ""},
		{"${REGISTRY:-x:1/}python:3.12", "${REGISTRY:-x:1/}python", "3.12", ""},
		{"python:${V", "python", "${V", ""},
		{":", "", "", ""},
		{"@", "", "", ""},
		{"", "", "", ""},
	} {
		if name, tag, digest := split(tt.ref); name != tt.name || tag != tt.tag || digest != tt.digest {
			t.Errorf("split(%q) = %q, %q, %q, want %q, %q, %q", tt.ref, name, tag, digest, tt.name, tt.tag, tt.digest)
		}
	}
}

func TestOfficialName(t *testing.T) {
	for _, tt := range []struct {
		name, want string
		official   bool
	}{
		{"python", "python", true},
		{"library/python", "python", true},
		{"docker.io/python", "python", true},
		{"docker.io/library/python", "python", true},
		{"index.docker.io/library/python", "python", true},
		{"registry-1.docker.io/library/python", "python", true},
		{"public.ecr.aws/docker/library/python", "python", true},
		{"public.ecr.aws/docker/library/acme/python", "public.ecr.aws/docker/library/acme/python", false},
		{"public.ecr.aws/acme/python", "public.ecr.aws/acme/python", false},
		{"docker.io/acme/python", "acme/python", false},
		{"ghcr.io/acme/python", "ghcr.io/acme/python", false},
		{"docker.io/", "", false},
		{"library/", "", false},
		{"", "", false},
	} {
		if got, official := officialName(tt.name); got != tt.want || official != tt.official {
			t.Errorf("officialName(%q) = %q, %v, want %q, %v", tt.name, got, official, tt.want, tt.official)
		}
	}
}

func TestSingle(t *testing.T) {
	for _, tt := range []struct {
		name, want string
		ok         bool
	}{
		{"python", "python", true},
		{"acme/python", "", false},
		{"/", "", false},
		{"", "", false},
	} {
		if got, ok := single(tt.name); got != tt.want || ok != tt.ok {
			t.Errorf("single(%q) = %q, %v, want %q, %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

func TestVersionOf(t *testing.T) {
	for _, tt := range []struct{ tag, want string }{
		{"3.9.10-slim-buster", "3.9.10"},
		{"20-bookworm", "20"},
		{"bookworm", "bookworm"},
		{"fpm-bookworm", "fpm"},
		{"v2.1", "2.1"},
		{"v2.1-alpine", "2.1"},
		{"vivid", "vivid"},
		{"v", "v"},
		{"-x", ""},
		{"", ""},
	} {
		if got := versionOf(tt.tag); got != tt.want {
			t.Errorf("versionOf(%q) = %q, want %q", tt.tag, got, tt.want)
		}
	}
}
