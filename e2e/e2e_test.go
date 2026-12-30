// Package e2e runs the compiled eolwhen the way a reader does: it builds the
// program and looks at what it prints and the code it exits with. TestAnswer
// asks endoflife.date itself.
package e2e

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var binPath string

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "eolwhen-e2e-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "TestMain: mkdir:", err)
		os.Exit(2)
	}
	binPath = filepath.Join(tmp, "eolwhen")
	out, buildErr := exec.Command("go", "build", "-o", binPath, "..").CombinedOutput()
	if buildErr != nil {
		fmt.Fprintf(os.Stderr, "TestMain: go build failed: %v\n%s", buildErr, out)
		os.RemoveAll(tmp)
		os.Exit(2)
	}
	code := m.Run()
	os.RemoveAll(tmp)
	os.Exit(code)
}

type result struct {
	stdout   string
	stderr   string
	exitCode int
}

// run gives up after a time longer than the minute the program allows its
// request, so that a server that never answers is reported in the program's
// own words.
func run(t *testing.T, args ...string) result {
	t.Helper()
	const limit = 90 * time.Second
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, binPath, args...)
	var so, se bytes.Buffer
	cmd.Stdout = &so
	cmd.Stderr = &se
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("%v did not finish within %s", args, limit)
	}
	if _, exited := errors.AsType[*exec.ExitError](err); err != nil && !exited {
		t.Fatalf("run: %v", err)
	}
	return result{stdout: so.String(), stderr: se.String(), exitCode: cmd.ProcessState.ExitCode()}
}

// TestAboutEolwhen asks for each text about the program itself.
func TestAboutEolwhen(t *testing.T) {
	for flag, start := range map[string]string{"--help": "eolwhen — ", "--version": "", "--instructions": "To find out whether"} {
		r := run(t, flag)
		if r.exitCode != 0 || strings.TrimSpace(r.stdout) == "" || !strings.HasPrefix(r.stdout, start) || r.stderr != "" {
			t.Errorf("%s = %+v", flag, r)
		}
	}
}

// write puts a file in dir, making the directories above it.
func write(t *testing.T, dir, name, body string) {
	t.Helper()
	full := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestAnswer runs the program over a directory with a Dockerfile on Python
// 3.8, whose support ended on 2024-10-07, and a file in a directory that is
// not read, and asks the real endoflife.date. Nothing is fake. That date is
// past and does not move, so a failure means that eolwhen no longer reads the
// catalog or the Dockerfile, or, with exit code 4, that endoflife.date could
// not be read twice in a row.
func TestAnswer(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "app/Dockerfile", "FROM python:3.8\n")
	write(t, dir, "node_modules/a/.nvmrc", "10\n")
	r := run(t, dir)
	if r.exitCode == 4 {
		t.Logf("endoflife.date could not be read, trying once more: %s", r.stderr)
		r = run(t, dir)
	}
	// The days since, in front, and the version to move to, before the place,
	// change as time passes.
	if r.exitCode != 1 || strings.Count(r.stdout, "\n") != 1 ||
		!strings.Contains(r.stdout, "  2024-10-07  python 3.8  ") ||
		!strings.HasSuffix(r.stdout, "  app/Dockerfile:1\n") || r.stderr != "" {
		t.Errorf("python:3.8 = %+v", r)
	}
}

// TestUnansweredLookup stands in for a network that is down with a proxy
// nobody listens at. A run that could not look anything up must not pass for
// one that found nothing to report.
func TestUnansweredLookup(t *testing.T) {
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HTTPS_PROXY", "http://"+closed.Addr().String())
	dir := t.TempDir()
	write(t, dir, "Dockerfile", "FROM python:3.8\n")
	r := run(t, dir)
	if r.exitCode != 4 || r.stdout != "" || strings.Count(r.stderr, "\n") != 1 ||
		!strings.HasPrefix(r.stderr, "eolwhen: ") || !strings.HasSuffix(r.stderr, "; check the network, then retry\n") {
		t.Errorf("without a network = %+v", r)
	}
}
