// Package workflow reads GitHub Actions workflows: the runner each job asks
// for, the images it runs its steps in and beside, and the language versions
// the setup-* actions are told to install.
//
// Each is a place where the declaration decides the software without
// anything having to be guessed from the text. A runner label is a cycle name
// in endoflife.date's runner-image product, an image is read as a Compose
// service's is, and an action name says which runtime its version input is
// about.
package workflow

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/image"
	"github.com/iwamot/eolwhen/internal/python"
	"github.com/iwamot/eolwhen/internal/ruby"
	"github.com/iwamot/eolwhen/internal/semver"
	"github.com/iwamot/eolwhen/internal/span"
	"github.com/iwamot/eolwhen/internal/yamlfile"
)

// Runners is the product whose release cycles are the runner labels
// themselves, so `runs-on: macos-13` needs no translation at all.
const Runners = "github-actions-runner-images"

// setup is an action that installs a runtime: the input that carries its
// version, and what says which software that is a version of.
type setup struct {
	Input   string
	Beside  string
	Product string
	Names   string
	Channel string
	syntax
}

// setups are the actions that install a runtime, with the input that carries
// its version. Each is listed because it was checked: an action named
// setup-something is not on its own a promise about what it installs.
//
// One of them names no software by itself. There is no such thing as a
// version of Java on its own — endoflife.date tracks nine builds of it, each
// with a calendar of its own — so setup-java says which in an input beside
// the version, and Names carries where to read the software rather than
// Product carrying it.
//
// Two others name their software in the version itself. setup-ruby installs
// JRuby and TruffleRuby as readily as Ruby, written jruby-9.4 where Ruby is
// 3.3, and setup-python installs PyPy and GraalPy, so Engine reads which
// implementation a version is of before the version is read.
//
// Beside is a second input that carries versions of the same software, which
// setup-dotnet has for the runtimes it installs without their SDK.
//
// Channel is the input that says which line the word latest is the newest
// of, which setup-dotnet has and the others do not.
//
// What an action takes for a version beside a version is its own as well,
// and syntax says what that is for each, as its documentation gives it.
var setups = map[string]setup{
	"actions/setup-node": {Input: "node-version", Product: "node", syntax: syntax{
		// The name of a long-term line is written as nvm writes it.
		Own:    regexp.MustCompile(`^lts/([a-z]+)$`),
		Moving: regexp.MustCompile(`^(?:current|node|lts/-[0-9]+)$`),
		Range:  npmRange,
	}},
	"actions/setup-python": {Input: "python-version", Product: "python", syntax: syntax{Engine: "python", Range: npmRange}},
	"actions/setup-go": {Input: "go-version", Product: "go", syntax: syntax{
		// go1.21rc2 is how Go itself writes 1.21.0-rc.2.
		Own:    regexp.MustCompile(`^(?:go)?([0-9]+(?:\.[0-9]+)*)(?:(?:beta|rc)[0-9]+)?$`),
		Moving: regexp.MustCompile(`^oldstable$`),
		Range:  npmRange,
	}},
	// setup-dotnet lets a range through and documents none. What it installs
	// for one is not the newest version in it, so none is read as one.
	"actions/setup-dotnet": {Input: "dotnet-version", Beside: "dotnet-runtime", Product: "dotnet", Channel: "dotnet-channel", syntax: syntax{
		Moving: regexp.MustCompile(`^(?:lts|sts)$`),
		Range:  unreadRange,
	}},
	"actions/setup-java": {Input: "java-version", Names: "distribution", syntax: syntax{Range: npmRange}},
	"ruby/setup-ruby":    {Input: "ruby-version", Product: "ruby", syntax: syntax{Engine: "ruby"}},
	"shivammathur/setup-php": {Input: "php-version", Product: "php", syntax: syntax{
		Moving: regexp.MustCompile(`^(?:highest|lowest|nightly|master|pre-installed)$`),
	}},
}

// syntax is what one action takes for a version beside the forms they all
// take: a version, one left unfinished, and the words for the newest release.
//
// Engine is the runtime whose implementations a version may be of, and is
// empty where there is one alone. Own matches the versions written the way
// the runtime writes its own, the version to look up being its group. Moving
// matches the words the action has for a release that moves. Range is what
// the action makes of a range of versions.
type syntax struct {
	Engine string
	Own    *regexp.Regexp
	Moving *regexp.Regexp
	Range  ranges
}

// ranges is what an action makes of a range of versions: it takes none,
// installs the newest version in it as npm's semver package reads it, or
// does not say what it installs.
type ranges int

const (
	noRange ranges = iota
	npmRange
	unreadRange
)

// implementation reads which implementation of the runtime a version is of,
// and what was written for that implementation's version. product is what the
// version is of where there is one alone. reason is empty when the version is
// left to read, and otherwise says why there is none.
func (s syntax) implementation(product, text string) (of, version, reason string) {
	switch s.Engine {
	case "python":
		return python.Read(text)
	case "ruby":
		return ruby.Read(text)
	}
	return product, text, ""
}

// admits is what a range of versions admits, ok being false for one that
// names no one stretch, or whose reading the action does not say.
func (s syntax) admits(text string) (admits span.Span, ok bool) {
	if s.Range != npmRange {
		return span.Span{}, false
	}
	return semver.Allows(fromRelease(text))
}

// distributions are the builds of Java the catalog answers to under another
// name than the one setup-java writes. It answers to most of them already —
// temurin is eclipse-temurin and corretto is amazon-corretto by upstream's
// own aliases — so what is here is the ones it has no alias for, and graalvm,
// which is Oracle GraalVM to setup-java and GraalVM Community to the catalog.
// The value is a closed vocabulary the action defines, which is what makes
// translating it a reading rather than a guess.
//
// A distribution this does not name is handed on as it was written, and
// whether anything is known about it is the catalog's to say.
var distributions = map[string]string{
	"graalvm":           "oracle-graalvm",
	"graalvm-community": "graalvm-ce",
	"microsoft":         "microsoft-build-of-openjdk",
	"oracle":            "oracle-jdk",
}

// families are the runner images GitHub hosts. A label outside them names
// somebody's own machine, whatever they liked to call it.
var families = []string{"ubuntu", "macos", "windows", "xcode"}

// machines are what GitHub writes after the label of an image to ask for
// another machine to run it on: macos-15-xlarge is macOS 15 on more cores,
// and macos-15-intel on another processor. Only the images that run on a Mac
// have them. A larger runner of Ubuntu or Windows is named by whoever set it
// up, so nothing after one of those says what it is.
var machines = map[string][]string{
	"macos": {"-large", "-xlarge", "-intel"},
	"xcode": {"-xlarge"},
}

// imageOf is a label without the machine it asks for, which is the label of
// the image: what goes out of support is macos-15, whatever it runs on.
func imageOf(label string) string {
	family, _, _ := strings.Cut(label, "-")
	for _, machine := range machines[family] {
		if rest, ok := strings.CutSuffix(label, machine); ok {
			return rest
		}
	}
	return label
}

// hosted reports whether a label is spelled the way one of GitHub's images
// is: a family, then either a version or the word latest. A custom pool is
// free to start with the same word — ubuntu-x64-small, ubuntu-slim are real
// ones — so the family alone does not settle it, and reading those as
// versions would fill the output with labels that are not versions.
func hosted(label string) bool {
	for _, f := range families {
		rest, ok := strings.CutPrefix(label, f+"-")
		if !ok {
			continue
		}
		return rest == "latest" || (rest != "" && rest[0] >= '0' && rest[0] <= '9')
	}
	return false
}

// catalogLabel spells a label the way endoflife.date names the cycle. GitHub
// writes ubuntu-24.04-arm and windows-11-arm; the catalog writes them with
// the architecture in full.
func catalogLabel(label string) string {
	if rest, ok := strings.CutSuffix(label, "-arm"); ok {
		return rest + "-arm64"
	}
	return label
}

// Matches reports whether a path is a workflow. The directory is part of the
// answer: a YAML file is only a workflow because of where it sits.
func Matches(path string) bool {
	if !strings.HasPrefix(path, ".github/workflows/") {
		return false
	}
	return strings.HasSuffix(path, ".yml") || strings.HasSuffix(path, ".yaml")
}

// Extract reads one workflow, job by job.
//
// Reading it as jobs rather than as every mapping in the file is what lets a
// `${{ matrix.python-version }}` be answered: the versions it stands for are
// in the same job's strategy.matrix, and a matrix is only the one job's.
func Extract(file string, data []byte) ([]decl.Decl, []decl.Unreadable, string) {
	roots, skipped := yamlfile.Parse(data)
	if skipped != "" {
		return nil, nil, skipped
	}
	var parts []found
	for _, root := range roots {
		parts = append(parts, document(root))
	}
	all := join(parts...).in(file)
	return all.ds, all.us, ""
}

// found is what a part of a workflow declares, and the lines of it that
// could not be read, each in the order written. A source in it has the line
// alone until in names the file.
type found struct {
	ds []decl.Decl
	us []decl.Unreadable
}

func declared(e yamlfile.Entry, product, version string) found {
	return found{ds: []decl.Decl{{Product: product, Version: version, Source: decl.Source{Line: e.Line}}}}
}

// unread is a line that could not be read. product is the software the line
// is about when the step names it apart from the version, as a setup-*
// action does, so that a line about software the catalog does not track is
// set aside like any other declaration of it; a runner label names its own.
func unread(e yamlfile.Entry, product, text, reason string, moving bool) found {
	return found{us: []decl.Unreadable{{Source: decl.Source{Line: e.Line}, Product: product, Text: text, Reason: reason, Moving: moving}}}
}

func join(parts ...found) found {
	var out found
	for _, p := range parts {
		out.ds = append(out.ds, p.ds...)
		out.us = append(out.us, p.us...)
	}
	return out
}

// in is what was found as declarations of the file, each of them once. Two
// steps reading the same matrix key point at the same lines of the matrix,
// and one line written once is one declaration however many steps read it.
func (f found) in(file string) found {
	var out found
	declared := map[decl.Decl]bool{}
	for _, d := range f.ds {
		d.Source.File = file
		if !declared[d] {
			declared[d] = true
			out.ds = append(out.ds, d)
		}
	}
	reported := map[decl.Unreadable]bool{}
	for _, u := range f.us {
		u.Source.File = file
		if !reported[u] {
			reported[u] = true
			out.us = append(out.us, u)
		}
	}
	return out
}

// document reads the jobs of one YAML document.
func document(root []yamlfile.Entry) found {
	jobs, ok := yamlfile.Find(root, "jobs")
	if !ok {
		return found{}
	}
	byID, ok := jobs.Mapping()
	if !ok {
		return found{}
	}
	workflow := env(nil).with(root)
	var parts []found
	for _, e := range byID {
		parts = append(parts, job(e, workflow))
	}
	return join(parts...)
}

// job reads one job: the runner it asks for, the images of its container and
// services, and the steps it runs, with the job's matrix in hand, and each
// step with the env: it sees.
func job(e yamlfile.Entry, workflow env) found {
	entries, ok := e.Mapping()
	if !ok {
		return found{}
	}
	m := matrixOf(entries)
	var parts []found
	if e, ok := yamlfile.Find(entries, "runs-on"); ok {
		parts = append(parts, runsOn(e, m))
	}
	if e, ok := yamlfile.Find(entries, "container"); ok {
		parts = append(parts, container(e, m))
	}
	if e, ok := yamlfile.Find(entries, "services"); ok {
		parts = append(parts, services(e, m))
	}
	if e, ok := yamlfile.Find(entries, "steps"); ok {
		parts = append(parts, steps(e, m, workflow.with(entries)))
	}
	return join(parts...)
}

// matrix is the values a job's strategy.matrix lists under each key, as the
// entries they were written as, so that a version read through one is
// reported at the line it was written on. That line is the one to go and
// change: a matrix is where a project says which versions it supports.
type matrix map[string][]yamlfile.Entry

// matrixOf reads a job's strategy.matrix.
//
// A key holds the list of values the job runs over. include: holds whole
// combinations rather than values, and each of them may name a version the
// list does not, so what it says under a key is read as another value of it.
// exclude: takes combinations away; a version it names is still one the file
// declares elsewhere, so nothing is read from it.
func matrixOf(job []yamlfile.Entry) matrix {
	strategy, ok := yamlfile.Find(job, "strategy")
	if !ok {
		return nil
	}
	entries, ok := strategy.Mapping()
	if !ok {
		return nil
	}
	e, ok := yamlfile.Find(entries, "matrix")
	if !ok {
		return nil
	}
	keys, ok := e.Mapping()
	if !ok {
		// A matrix built by an expression — fromJSON of a job's output —
		// lists nothing here to read.
		return nil
	}
	return listed(keys)
}

// listed is the values under each key of a matrix.
func listed(keys []yamlfile.Entry) matrix {
	m := matrix{}
	for _, key := range keys {
		values, _ := key.Sequence()
		switch {
		case key.Key == "exclude" || key.Kind != yamlfile.List:
		case key.Key == "include":
			for _, v := range pairs(values) {
				m[v.Key] = append(m[v.Key], v)
			}
		default:
			m[key.Key] = append(m[key.Key], values...)
		}
	}
	return m
}

// pairs is what each of the combinations says under each of its keys.
func pairs(combinations []yamlfile.Entry) []yamlfile.Entry {
	var out []yamlfile.Entry
	for _, combination := range combinations {
		under, _ := combination.Mapping()
		out = append(out, under...)
	}
	return out
}

// reMatrixValue matches a value that is one matrix key and nothing else,
// which is the shape a version or a runner label is written in when the
// matrix carries it. An expression doing anything more than that — joining
// a label together, choosing between two — is left to be reported: what it
// works out to is the workflow's to decide at run time.
var reMatrixValue = regexp.MustCompile(`^\$\{\{\s*matrix\.([A-Za-z_][A-Za-z0-9_-]*)\s*\}\}$`)

// lookup reads a field that may stand for a matrix key. named says the field
// is one and nothing else; listed says the matrix has values under it, which
// a matrix built by an expression, or one belonging to another job, does not.
// The key is looked up lowercased, because that is how every key of the file
// was read.
func (m matrix) lookup(text string) (vs []yamlfile.Entry, named, listed bool) {
	key := reMatrixValue.FindStringSubmatch(text)
	if key == nil {
		return nil, false, false
	}
	vs, listed = m[strings.ToLower(key[1])]
	return vs, true, listed
}

// env is the variables an env: block in scope sets, as the entries they were
// written as. A version kept in one — NODE_VERSION: 20 at the top of the
// workflow, given to setup-node as ${{ env.NODE_VERSION }} — is declared at
// that line, which is the one to go and change, the way a matrix's is.
//
// A step sees its own env:, then its job's, then the workflow's, the nearer
// one winning, which is how GitHub Actions resolves the same name set twice.
// An env: written as an expression sets names nobody can know here, and may
// replace any of the ones above it, so below it nothing is known.
type env map[string]yamlfile.Entry

// with is the env a scope sees: this one, with what the scope's own env:
// sets laid over it.
func (e env) with(scope []yamlfile.Entry) env {
	block, ok := yamlfile.Find(scope, "env")
	if !ok {
		return e
	}
	vars, ok := block.Mapping()
	if !ok {
		return env{}
	}
	out := make(env, len(e)+len(vars))
	maps.Copy(out, e)
	for _, v := range vars {
		out[v.Key] = v
	}
	return out
}

// reEnvValue matches a value that is one env variable and nothing else, as
// reMatrixValue does a matrix key.
var reEnvValue = regexp.MustCompile(`^\$\{\{\s*env\.([A-Za-z_][A-Za-z0-9_]*)\s*\}\}$`)

// lookup reads a field that may stand for an env variable, answering as
// matrix.lookup does: named says the field is one and nothing else, and
// listed says an env: in scope sets it. The name is looked up lowercased,
// as a matrix key is.
func (e env) lookup(text string) (vs []yamlfile.Entry, named, listed bool) {
	name := reEnvValue.FindStringSubmatch(text)
	if name == nil {
		return nil, false, false
	}
	v, listed := e[strings.ToLower(name[1])]
	if !listed {
		return nil, true, false
	}
	return []yamlfile.Entry{v}, true, true
}

// runsOn reads the runner labels a job asks for. The field takes one label,
// a list of them, or a group with its labels spelled out, and each shape is
// read to the depth it has: a group holds labels, a list holds labels, and
// there it ends. A field that names itself is then a list whose one item is
// not a label, rather than a descent with nothing to stop it.
func runsOn(e yamlfile.Entry, m matrix) found {
	entries, ok := e.Mapping()
	if !ok {
		return labels(e, m)
	}
	of, ok := yamlfile.Find(entries, "labels")
	if !ok {
		return found{}
	}
	return labels(of, m)
}

// labels reads either one label or a list of them. What a list holds is
// labels, and nothing deeper.
func labels(e yamlfile.Entry, m matrix) found {
	items, ok := e.Sequence()
	if !ok {
		return label(e, m)
	}
	var parts []found
	for _, item := range items {
		parts = append(parts, label(item, m))
	}
	return join(parts...)
}

func label(e yamlfile.Entry, m matrix) found {
	text, ok := e.Scalar()
	if !ok {
		return found{}
	}
	if vs, named, listed := m.lookup(text); named && listed {
		// The matrix lists the labels this field stands for, and each is
		// read where it was written. What a matrix holds is a label itself,
		// so the matrix is done with.
		var parts []found
		for _, v := range vs {
			parts = append(parts, label(v, nil))
		}
		return join(parts...)
	}
	img := imageOf(text)
	switch {
	case strings.Contains(text, "${{"):
		return unread(e, "", oneLine(text), "takes its runner from an expression", false)
	case !hosted(img):
		// A self-hosted or custom label names a machine, not a version, so
		// there was never a date to look for.
		return found{}
	case strings.HasSuffix(img, "-latest"):
		return unread(e, "", text, "names latest, not a version", true)
	default:
		return declared(e, Runners, catalogLabel(img))
	}
}

// services reads the image of each service a job runs beside its steps.
func services(e yamlfile.Entry, m matrix) found {
	byID, ok := e.Mapping()
	if !ok {
		return found{}
	}
	var parts []found
	for _, svc := range byID {
		parts = append(parts, container(svc, m))
	}
	return join(parts...)
}

// container reads the image of a job's container or of one of its services.
// A container may be written as the image alone or as a mapping holding it
// in image:, and a service only as the mapping.
func container(e yamlfile.Entry, m matrix) found {
	entries, ok := e.Mapping()
	if !ok {
		return reference(e, m)
	}
	img, ok := yamlfile.Find(entries, "image")
	if !ok {
		return found{}
	}
	return reference(img, m)
}

// reference reads one image reference. A reference that is one matrix key is
// read through the values the matrix lists, each where it was written, as a
// runner label is.
func reference(e yamlfile.Entry, m matrix) found {
	ref, ok := e.Scalar()
	// An empty image is how a workflow leaves a container or a service out,
	// often through a matrix value, so there is nothing to look up.
	if !ok || ref == "" || image.Skip(ref) {
		return found{}
	}
	if vs, named, listed := m.lookup(ref); named {
		if !listed {
			return unread(e, "", oneLine(ref), "takes its image from an expression", false)
		}
		var parts []found
		for _, v := range vs {
			parts = append(parts, reference(v, nil))
		}
		return join(parts...)
	}
	ns, u, ok := image.Read(ref)
	if !ok {
		return unread(e, u.Product, oneLine(u.Text), u.Reason, u.Moving)
	}
	var parts []found
	for _, n := range ns {
		parts = append(parts, declared(e, n.Product, n.Version))
	}
	return join(parts...)
}

// steps reads the steps of a job, each with the variables the job sees and
// its own over them.
func steps(e yamlfile.Entry, m matrix, vars env) found {
	items, ok := e.Sequence()
	if !ok {
		return found{}
	}
	var parts []found
	for _, item := range ungrouped(items) {
		if entries, ok := item.Mapping(); ok {
			parts = append(parts, step(entries, m, vars.with(entries)))
		}
	}
	return join(parts...)
}

// ungrouped is the items of a list of steps, each group that runs at once
// followed by the steps its parallel: holds. A group holds steps and no group
// of its own, so nothing deeper is opened.
func ungrouped(items []yamlfile.Entry) []yamlfile.Entry {
	var out []yamlfile.Entry
	for _, item := range items {
		out = append(out, item)
		entries, _ := item.Mapping()
		group, _ := yamlfile.Find(entries, "parallel")
		grouped, _ := group.Sequence()
		out = append(out, grouped...)
	}
	return out
}

// step reads the version a setup-* action is told to install. The action name
// decides the runtime, and where the action installs more than one
// implementation of it, the version says which; anything else with a with:
// block is left alone.
func step(entries []yamlfile.Entry, m matrix, vars env) found {
	action, with, ok := setupOf(entries)
	if !ok {
		return found{}
	}
	product, unnamed := action.software(with)
	if product == "" {
		return unnamed
	}
	var parts []found
	for _, e := range with {
		if action.reads(e.Key, with) {
			parts = append(parts, input(e, product, action.syntax, m, vars))
		}
	}
	return join(parts...)
}

// reads reports whether an input says a version the action installs. The
// channel says one only where the word latest is asked for.
func (s setup) reads(key string, with []yamlfile.Entry) bool {
	switch key {
	case "":
		return false
	case s.Input, s.Beside:
		return true
	case s.Channel:
		return asksForLatest(with, s.Input) || asksForLatest(with, s.Beside)
	}
	return false
}

// setupOf is the setup-* action a step uses, and what it is given. ok is
// false for any other step, and for one that gives the action nothing. GitHub
// finds an action whatever the case its name is written in.
func setupOf(step []yamlfile.Entry) (action setup, with []yamlfile.Entry, ok bool) {
	usesEntry, _ := yamlfile.Find(step, "uses")
	uses, _ := usesEntry.Scalar()
	name, _, _ := strings.Cut(uses, "@")
	action, known := setups[strings.ToLower(name)]
	withEntry, _ := yamlfile.Find(step, "with")
	with, given := withEntry.Mapping()
	if !known || !given {
		return setup{}, nil, false
	}
	return action, with, true
}

// software is what the action installs: its own product, or the one its input
// names. product is empty where that cannot be told, unnamed being what there
// is to say about it.
func (s setup) software(with []yamlfile.Entry) (product string, unnamed found) {
	if s.Names == "" {
		return s.Product, found{}
	}
	return installs(with, s.Names)
}

// asksForLatest reports whether one of the versions an input holds is the
// word latest. The channel beside it is about that word and no other: a step
// asking for a version has its channel ignored.
func asksForLatest(with []yamlfile.Entry, input string) bool {
	e, ok := yamlfile.Find(with, input)
	if !ok {
		return false
	}
	text, _ := e.Scalar()
	return slices.ContainsFunc(strings.Fields(text), func(v string) bool { return strings.EqualFold(v, "latest") })
}

// input reads a version input: the versions written in it, or, where it
// stands for a matrix key or an env variable, the ones written there.
func input(e yamlfile.Entry, product string, s syntax, m matrix, vars env) found {
	raw, ok := e.Scalar()
	if !ok {
		return found{}
	}
	vs, named, listed := m.lookup(strings.TrimSpace(raw))
	if !named {
		vs, named, listed = vars.lookup(strings.TrimSpace(raw))
	}
	if !named {
		return versions(e, product, s)
	}
	if !listed {
		return unread(e, product, oneLine(raw), "takes its version from an expression", false)
	}
	var parts []found
	for _, v := range vs {
		parts = append(parts, versions(v, product, s))
	}
	return join(parts...)
}

// versions reads the versions a value holds. It may be a block of them, one
// per line, which is how a workflow installs several at once.
func versions(e yamlfile.Entry, product string, s syntax) found {
	text, ok := e.Scalar()
	if !ok {
		return found{}
	}
	var parts []found
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			parts = append(parts, oneVersion(e, line, product, s))
		}
	}
	return join(parts...)
}

// oneVersion reads one version of the value e.
func oneVersion(e yamlfile.Entry, text, product string, s syntax) found {
	product, text, unnamed := s.implementation(product, text)
	if unnamed != "" {
		return unread(e, product, oneLine(text), unnamed, true)
	}
	v, admits, reason, moving := s.version(text)
	if reason != "" {
		return unread(e, product, oneLine(text), reason, moving)
	}
	out := declared(e, product, v)
	out.ds[0].Allows = admits
	return out
}

// installs reads the input that says which software a step installs, which
// is setup-java's distribution and nothing else so far. A build of Java is
// what has a calendar; which one it is is not a thing to work out from the
// version beside it.
//
// A step that does not say is left without a word: no product, and nothing
// found. setup-java requires the input, so a step missing it does not run,
// and there is nothing to report about a step that never was. An expression
// is reported like any other this file cannot work out.
func installs(with []yamlfile.Entry, input string) (product string, unnamed found) {
	e, ok := yamlfile.Find(with, input)
	if !ok {
		return "", found{}
	}
	name, ok := e.Scalar()
	if !ok {
		return "", found{}
	}
	if strings.Contains(name, "${{") {
		return "", unread(e, "", oneLine(name), "takes its distribution from an expression", false)
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if product, ok := distributions[name]; ok {
		return product, found{}
	}
	return name, found{}
}

// version turns a setup-* version input into a version, or into a range with
// what it admits, or says why it is neither. A trailing wildcard segment is
// dropped, since 20.x and 1.21.x name the cycle and leave the patch to the
// action. An input that is nothing but a wildcard, or one of the words for
// the newest release, is a moving target rather than a version left unread,
// and so is a range that names no one stretch of versions: what the action
// finds in it is the newest there is on the day.
func (s syntax) version(text string) (v string, admits span.Span, reason string, moving bool) {
	if strings.Contains(text, "${{") {
		return "", span.Span{}, "takes its version from an expression", false
	}
	word := strings.ToLower(text)
	if newest.MatchString(word) || s.Moving != nil && s.Moving.MatchString(word) {
		return "", span.Span{}, "names a moving target, not a version", true
	}
	if s.Own != nil {
		if own := s.Own.FindStringSubmatch(word); own != nil {
			return own[1], span.Span{}, "", false
		}
	}
	v = strings.TrimPrefix(text, "v")
	for {
		base, last, found := cutLast(v)
		if !found || !slices.Contains(wildcards, last) {
			break
		}
		v = base
	}
	switch {
	case slices.Contains(wildcards, v):
		return "", span.Span{}, "names a moving target, not a version", true
	case v != "" && v[0] >= '0' && v[0] <= '9' && !strings.ContainsAny(v, rangeMarks):
		return rePreview.ReplaceAllString(v, "$1"), span.Span{}, "", false
	case s.Range == noRange || !semver.Is(text):
		return "", span.Span{}, "is not a version", false
	}
	if admits, ok := s.admits(text); ok {
		return text, admits, "", false
	}
	return "", span.Span{}, "names a range of versions, so the action decides which one", true
}

// newest are the words for the newest release, whichever action is given
// one: some take one and some another, and none of them means anything else.
var newest = regexp.MustCompile(`^(?:latest|stable|lts|lts/\*)$`)

// wildcards are the ways a segment that is free to be anything is written.
var wildcards = []string{"x", "X", "*"}

// rangeMarks are what a range is written with and a version is not.
const rangeMarks = " \t^~<>=|"

// rePreview matches a line of versions with the build of it that is asked
// for: 15-ea is Java 15 before its release, and 24-nightly the newest build
// of Node.js 24. Each is supported for as long as the line it is built from.
var rePreview = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)-.*$`)

// reFloor matches a preview at the lower end of a range, with what is in
// front of it.
var reFloor = regexp.MustCompile(`^((?:\^|~|>=|>|=)?\s*v?[0-9]+\.[0-9]+\.[0-9]+)-[0-9A-Za-z.-]+`)

// fromRelease is a range with the preview it starts at read as the release
// that one leads to: 3.13.0-alpha - 3.13 starts within 3.13, as 3.13.0 - 3.13
// does. One a range stops at is left, and the range with it: whether 3.13 is
// in <3.13.0-rc.1 turns on whether previews are asked for.
func fromRelease(text string) string { return reFloor.ReplaceAllString(text, "$1") }

// oneLine folds a value onto one line, cutting it if it is long.
//
// An expression may run over several lines — a runs-on: choosing between
// runners does — and a complaint spanning lines breaks the promise that
// every line of stderr starts with the program's name. Folding rather than
// taking the first line keeps something readable: an expression often opens
// with nothing but ${{. The whole of it is still in the file it came from.
func oneLine(s string) string {
	folded := strings.Join(strings.Fields(s), " ")
	if len([]rune(folded)) <= oneLineLimit {
		return folded
	}
	return string([]rune(folded)[:oneLineLimit]) + " …"
}

// oneLineLimit is where a folded value is cut. Wide enough for an expression
// to say which inputs it reads, short enough to leave room for the reason
// beside it.
const oneLineLimit = 60

func cutLast(s string) (base, last string, found bool) {
	i := strings.LastIndex(s, ".")
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+1:], true
}
