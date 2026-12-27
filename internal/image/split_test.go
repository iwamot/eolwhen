package image

import "testing"

// A reference put together from a name, a tag and a digest is taken apart
// into the same three, whatever a variable in one of them holds.
func TestSplitGivesBackWhatAReferenceIsMadeOf(t *testing.T) {
	names := []string{"", "python", "ghcr.io:443/acme/python", "$IMAGE", "${IMAGE:-python:3.12}", "${REGISTRY:-docker.io/}python"}
	tags := []string{"", "3.12-slim", "$VERSION", "${VERSION}", "${VERSION:-3.12}", "${VERSION:-3.12}-${BASE:-slim/x@y}"}
	digests := []string{"", "sha256:abc", "${DIGEST:-sha256:abc}"}
	for _, name := range names {
		for _, tag := range tags {
			for _, digest := range digests {
				ref := name
				if tag != "" {
					ref += ":" + tag
				}
				if digest != "" {
					ref += "@" + digest
				}
				if n, tg, d := split(ref); n != name || tg != tag || d != digest {
					t.Errorf("split(%q) = %q, %q, %q; want %q, %q, %q", ref, n, tg, d, name, tag, digest)
				}
			}
		}
	}
}
