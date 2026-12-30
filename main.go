// Command eolwhen reads the version declarations in a directory and says
// which of them have gone out of support, and which are about to.
package main

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"time"

	"github.com/iwamot/eolwhen/internal/catalog"
	"github.com/iwamot/eolwhen/internal/scan"
)

var version = devVersion

const helpText = `eolwhen — say which of a directory's declared versions are out of support.

Usage:
  eolwhen [options] [DIR]

Examples:
  eolwhen
  eolwhen ../some-neglected-checkout
  eolwhen --within 90d

DIR defaults to the current directory. It does not have to be a git
repository. It is searched to the bottom, skipping directories that hold
somebody else's code (node_modules, vendor, .venv and the like), and one
directory is read per run.

Declarations are read from the runtime version files (.python-version,
.nvmrc, .ruby-version, go.mod, ...), the tool lists (mise.toml,
.tool-versions), the FROM lines of Dockerfiles and the images of Compose
services, the frameworks named in Gemfile, composer.json, package.json,
pyproject.toml, requirements.txt and pom.xml, the target framework of .NET
project files, and the runners, images and setup-* versions of GitHub
workflows, then matched against endoflife.date. How each kind of line is
read:
https://github.com/iwamot/eolwhen/blob/main/docs/reading.md

Options:
  --within DUR    only show what expires within DUR (1d, 36h, 2w); what has
                  already expired is always shown
  --json          print JSON instead of the table, one entry per declaration
  --verbose       also say how each printed row was reached, and name what
                  got no row: software endoflife.date does not track, cycles
                  it has not dated yet, lines that follow the newest
                  release, and files that were read nothing from
  -h, --help      show this help
  -v, --version   show the version
  --instructions  print the paragraph for an agent's instruction file

Output:
  One row per release cycle: the days until support ends (0 on the day it
  ends, negative after), the date, the software and its release cycle, and
  every place it was declared, as Dockerfile:2,22,34. A row whose support
  has ended also names, before the places, the oldest newer cycle still
  supported, as → 3.11. Rows go to stdout; everything else is an
  ` + "`eolwhen:`" + ` line on stderr. The exit code answers for the rows that
  were printed, so --within narrows what it covers too.

Exit codes:
  0  nothing to report, including a directory with no declarations
  1  something is already out of support
  2  nothing has expired, but something will
  3  usage error: fix the flags or the directory
  4  endoflife.date could not be read: check the network, then retry
`

// instructionsText is the paragraph an agent needs in order to use eolwhen:
// what it answers, what the argument is, and what each exit code means for
// what to do next. README.md quotes it verbatim.
const instructionsText = "To find out whether the runtimes, base images and frameworks a directory declares are still supported, use `eolwhen` instead of reading version files and checking dates by hand: `eolwhen` for the current directory, or `eolwhen DIR` for another one. It reads the version declarations in that one directory, matches them against endoflife.date, and prints one row per release cycle with the days until support ends, 0 on the day it ends and negative after, followed by every place that cycle was declared — a file is named once with its lines behind it, as `Dockerfile:2,22,34`, and `--json` has one entry per declaration instead. A row whose support has ended also names, before the places, the oldest newer cycle still supported, as `→ 3.11`, which is the least the line has to move; `--json` carries it as `upgrade`, null where there is none. Add `--within 90d` to hide what expires further out than that; what has already expired is always shown, and the exit code then answers only for the rows that were printed. Exit 1 means something is already out of support and exit 2 means something will be, so both are answers and neither is a failure; exit 0 means no row was printed, and the single `eolwhen:` line says why — most often that nothing declared has an end-of-life date yet, which is nothing to do; exit 3 is a usage error and exit 4 means endoflife.date could not be read, which is worth one retry. Only rows go to stdout, so awk can read the first three columns; lines it could not read, and anything else the answer needs said in words, are `eolwhen:` lines on stderr; a line that follows the newest release on purpose, such as `ubuntu-latest`, is not one of them and only `--verbose` names it. A recognized file that does not parse is read as nothing at all, whole rather than in part; when there is no row the `eolwhen:` line counts those files, `--verbose` names each one with a short reason and `--json` carries them in `skipped`, so an empty answer always says whether it is a complete one. A row says what to change and not how it was reached, so `--verbose` explains each printed row — the version read from the line, how the name was answered, whether the date is that cycle's own, and the product's endoflife.date page — and `--json` carries the same as the `version`, `matched`, `dated` and `link` fields of each entry; `dated` is `predates` where the declared version is older than every cycle endoflife.date tracks, the date then being the day the oldest one ended rather than a day published for what was declared. Every row is about a version a file declares rather than about what is running: a `go 1.16` in a go.mod is the oldest Go that module promises to work with, and the build may fetch a newer toolchain.\n"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	a, err := parseArgs(argv)
	if err != nil {
		return write(failed(err.Error(), exitUsage), stdout, stderr)
	}
	build, _ := debug.ReadBuildInfo()
	if text := infoText(a, resolveVersion(version, build)); text != "" {
		return write(output{stdout: text, code: exitNone}, stdout, stderr)
	}
	isDir, err := isDirectory(a.dir)
	if reason := refusal(a.dir, isDir, err); reason != "" {
		return write(failed(reason, exitUsage), stdout, stderr)
	}

	found, err := scan.Dir(a.dir)
	if err != nil {
		return write(failed(err.Error(), exitUsage), stdout, stderr)
	}
	var c catalog.Catalog
	if needsCatalog(found.Declared, found.Unreadable) {
		c, err = catalog.Fetch()
		if err != nil {
			return write(failed(err.Error(), exitCatalog), stdout, stderr)
		}
	}
	return write(answer(a, c, found.Declared, found.Unreadable, found.Skipped, time.Now()), stdout, stderr)
}

func isDirectory(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

func write(o output, stdout, stderr io.Writer) int {
	fmt.Fprint(stderr, o.stderr)
	fmt.Fprint(stdout, o.stdout)
	return o.code
}
