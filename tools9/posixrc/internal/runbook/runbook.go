// Package runbook is the BASE layer (#30): the declaration of *which plan* to
// run, as opposed to the fiber (#25, the translator), which decides how a
// command is written.  The translator structurally cannot hold the base -- a
// bash-shaped plan survives translation intact and is wrong on Plan 9 -- so the
// base must be DECLARED, not synthesised.
//
// A runbook is a task, expressed once, with native per-OS bindings:
//
//	runbooks/<task>/
//	  skeleton.md     task identity + params + the SUCCESS PREDICATE + oracle kind
//	  linux.sh        native Linux binding
//	  plan9.sh        native Plan 9 binding
//	  cases/          (optional) one regression case per counterexample
//
// The skeleton is SHARED; only the imperatives differ.  The two bindings are
// first-class and native: there is no source/target (unlike the translator).
//
// This package splits the deterministic boundary into two stages, exactly as
// #30 requires:
//
//	D0 : (task, params) -> binding | refusal(4)   dispatch: sound by COVERAGE
//	D1 : binding-commands -> rc    | refusal(3)   translate: sound by CONSTRUCTION
//
// Exit 4 (no runbook for this task) is new and distinct from exit 3 (no
// translation for this construct).  The split matters because the fallbacks
// differ: exit 3 sends the model back to another *translation* (base still
// safe); exit 4 sends it to *proposing a plan* (the base-unsafe path).  Runbook
// coverage therefore delimits where the base is trustworthy -- see Frontier.
package runbook

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// OracleKind is how a runbook's success is verified.  Each runbook DECLARES its
// oracle; D0 carries the declaration (the dispatcher selects the oracle).
type OracleKind string

const (
	// GoalOracle: run the binding, check the success predicate.  The default,
	// and the only option when the two OSes have different object models.
	GoalOracle OracleKind = "goal"
	// DifferentialOracle: the Linux binding is the reference for the Plan 9 one
	// (only for meta-similar tasks; the oracle package adjudicates).
	DifferentialOracle OracleKind = "differential"
)

// Target names a binding target (the OS a binding is native to).
type Target string

const (
	Linux Target = "linux"
	Plan9 Target = "plan9"
)

// Runbook is one task: its skeleton (identity + oracle) plus a path to the
// native bindings on disk.  It is loaded from runbooks/<task>/.
type Runbook struct {
	Task    string     `json:"task"`
	Params  []string   `json:"params,omitempty"`
	Summary string     `json:"summary,omitempty"`
	Oracle  OracleKind `json:"oracle"`
	// Predicate is a one-line, human-readable statement of the success
	// predicate (rule 4: if you cannot state how you will know it worked, stop).
	Predicate string `json:"predicate"`
	// Tier is the #30 series tier (1..3), used to order by base-divergence.
	Tier int `json:"tier,omitempty"`
	// Destructive marks a task whose oracle cannot be auto-run cheaply or safely
	// (e.g. formatting a disk).  Such runbooks are human-authored and NOT
	// auto-generated; the honest "cannot generate" example.
	Destructive bool `json:"destructive,omitempty"`

	// Dir is the on-disk runbook directory (skeleton + bindings + cases).
	Dir string `json:"-"`
}

// BindingPath returns the native binding script for an OS, or "" if absent.
func (r *Runbook) BindingPath(target Target) string {
	if r.Dir == "" {
		return ""
	}
	p := filepath.Join(r.Dir, string(target)+".sh")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

// HasBinding reports whether the runbook has a native binding for an OS.
func (r *Runbook) HasBinding(target Target) bool { return r.BindingPath(target) != "" }

// --- skeleton parsing -------------------------------------------------------

// skeletonFields are the required keys in skeleton.md.  Kept minimal and
// explicit: a runbook that cannot state its oracle or its predicate is not a
// runbook (rule 4).
var requiredFields = []string{"task", "oracle", "predicate", "summary"}

// ParseSkeleton reads a skeleton.md (YAML-ish `key: value` front matter with a
// description body).  It is deliberately tiny and strict -- a malformed
// skeleton is an error, never a guess.
func ParseSkeleton(path string, dir string) (*Runbook, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseSkeletonText(string(b), dir)
}

func parseSkeletonText(text, dir string) (*Runbook, error) {
	rb := &Runbook{Dir: dir}
	seen := map[string]bool{}
	lines := strings.Split(text, "\n")
	for _, ln := range lines {
		// stop at the first blank line: fields are the front matter; the body
		// below is prose for humans.
		if strings.TrimSpace(ln) == "" {
			break
		}
		if strings.HasPrefix(strings.TrimSpace(ln), "#") {
			continue
		}
		k, v, ok := splitField(ln)
		if !ok {
			return nil, fmt.Errorf("skeleton: not a `key: value` line: %q", ln)
		}
		seen[k] = true
		switch k {
		case "task":
			rb.Task = v
		case "summary":
			rb.Summary = v
		case "predicate":
			rb.Predicate = v
		case "oracle":
			switch OracleKind(v) {
			case GoalOracle, DifferentialOracle:
				rb.Oracle = OracleKind(v)
			default:
				return nil, fmt.Errorf("skeleton: oracle must be %q or %q, got %q",
					GoalOracle, DifferentialOracle, v)
			}
		case "tier":
			n := 0
			for _, c := range v {
				if c < '0' || c > '9' {
					return nil, fmt.Errorf("skeleton: tier must be a number, got %q", v)
				}
				n = n*10 + int(c-'0')
			}
			rb.Tier = n
		case "destructive":
			rb.Destructive = (v == "true" || v == "yes")
		case "params":
			for _, p := range strings.Split(v, ",") {
				if p = strings.TrimSpace(p); p != "" {
					rb.Params = append(rb.Params, p)
				}
			}
		default:
			// unknown keys are ignored (forward-compatible), but a known-required
			// key missing below is an error.
		}
	}
	for _, k := range requiredFields {
		if !seen[k] {
			return nil, fmt.Errorf("skeleton: missing required field %q", k)
		}
	}
	if rb.Oracle == "" {
		return nil, fmt.Errorf("skeleton: oracle unset")
	}
	if rb.Predicate == "" {
		return nil, fmt.Errorf("skeleton: predicate empty")
	}
	return rb, nil
}

func splitField(ln string) (string, string, bool) {
	i := strings.Index(ln, ":")
	if i <= 0 {
		return "", "", false
	}
	k := strings.TrimSpace(ln[:i])
	v := strings.TrimSpace(ln[i+1:])
	if k == "" {
		return "", "", false
	}
	return k, v, true
}

// --- the library: load all runbooks -----------------------------------------

// Library is an on-disk runbooks/ tree.
type Library struct {
	Root   string
	byTask map[string]*Runbook
}

// Load reads every runbook under root (root/<task>/skeleton.md).  A malformed
// skeleton fails the whole load: a half-loaded library would silently shrink
// coverage, which is the one number that must be honest.
func Load(root string) (*Library, error) {
	lib := &Library{Root: root, byTask: map[string]*Runbook{}}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		skel := filepath.Join(dir, "skeleton.md")
		if _, err := os.Stat(skel); err != nil {
			continue // a dir without a skeleton is not a runbook
		}
		rb, err := ParseSkeleton(skel, dir)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		if rb.Task == "" {
			rb.Task = e.Name()
		}
		if _, dup := lib.byTask[rb.Task]; dup {
			return nil, fmt.Errorf("duplicate task %q", rb.Task)
		}
		lib.byTask[rb.Task] = rb
	}
	return lib, nil
}

// Get returns the runbook for a task.
func (l *Library) Get(task string) (*Runbook, bool) {
	rb, ok := l.byTask[task]
	return rb, ok
}

// Tasks returns every task name, sorted.
func (l *Library) Tasks() []string {
	out := make([]string, 0, len(l.byTask))
	for t := range l.byTask {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// All returns every runbook, ordered by tier then task.
func (l *Library) All() []*Runbook {
	out := make([]*Runbook, 0, len(l.byTask))
	for _, rb := range l.byTask {
		out = append(out, rb)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tier != out[j].Tier {
			return out[i].Tier < out[j].Tier
		}
		return out[i].Task < out[j].Task
	})
	return out
}

// --- D0: dispatch ------------------------------------------------------------

// DispatchError is D0's refusal (exit 4): there is no runbook for this task.
// It is distinct from the translator's exit 3 (no translation for a construct):
// two holes, two levels.  The distinction is load-bearing -- see the package
// doc -- so D0's refusal is a distinct TYPE, not just a message.
type DispatchError struct {
	Task   string
	Reason string
	// Known lists the tasks the library does hold, so the caller (human or
	// model) sees the covered set -- coverage delimits where the base is safe.
	Known []string
}

func (e *DispatchError) Error() string {
	if e.Reason != "" {
		return e.Reason
	}
	return fmt.Sprintf("no runbook for task %q", e.Task)
}

// ExitCode implements the exit-4 convention: D0 refusals exit 4.
func (e *DispatchError) ExitCode() int { return 4 }

// Binding is what D0 returns: a runbook selected for a task, plus the native
// binding for the requested OS.  The caller EXECUTES it -- it never reads the
// runbook as text and decides to follow it (that is RAG, and it gets
// overridden; see #30).
type Binding struct {
	Runbook *Runbook
	OS      Target
	Path    string // on-disk binding script
}

// Dispatch is D0.  Given a task and an OS, it selects the runbook and its
// native binding, or refuses with *DispatchError (exit 4).  Task matching is
// exact (dispatch, not fuzzy retrieval): a near-miss is a refusal, not a guess.
func (l *Library) Dispatch(task string, target Target) (*Binding, error) {
	rb, ok := l.byTask[task]
	if !ok {
		return nil, &DispatchError{
			Task:   task,
			Reason: fmt.Sprintf("D0: no runbook for task %q", task),
			Known:  l.Tasks(),
		}
	}
	path := rb.BindingPath(target)
	if path == "" {
		return nil, &DispatchError{
			Task:   task,
			Reason: fmt.Sprintf("D0: runbook %q has no %s binding", task, target),
			Known:  l.Tasks(),
		}
	}
	return &Binding{Runbook: rb, OS: target, Path: path}, nil
}

// Frontier is #30's coverage axis: tasks the library does NOT cover, i.e. the
// base-unsafe frontier.  Given a list of tasks the caller cares about, it
// returns those with no runbook -- the ones for which D0 would exit 4 and the
// model would fall back to proposing an uncurated plan.
func (l *Library) Frontier(wanted []string) []string {
	var out []string
	for _, t := range wanted {
		if _, ok := l.byTask[t]; !ok {
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

// TaskNameOK reports whether a task name is a legal library dir name: lower
// case, digits, underscore.  Keeps dispatch exact and unambiguous.
var taskNameRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func TaskNameOK(name string) bool { return taskNameRE.MatchString(name) }
