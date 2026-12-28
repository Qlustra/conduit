package layout

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Reporter receives path-level outcomes explicitly recorded by callers.
type Reporter interface {
	Record(Entry)
}

// Entry

// Entry records one path-level outcome supplied by a caller.
type Entry struct {
	Op     Operation
	Path   string
	Result ResultCode
	Err    error
	// HasMemberEvidence distinguishes Refresh membership evidence from an absent value.
	HasMemberEvidence bool
	MemberEvidence    MemberEvidence
}

// IsError reports whether the entry carries an error.
func (e Entry) IsError() bool {
	return e.Err != nil
}

// IsSkipped reports whether the result represents a visited-but-not-applied
// outcome.
func (e Entry) IsSkipped() bool {
	switch e.Result {
	case EffectPreserved, EffectPreservedConflict, EffectPreservedPolicy, EffectPreservedUnverifiable, EnsureSkippedPolicy, LoadPreservedMissing:
		return true
	default:
		return false
	}
}

// IsSuccess reports whether the entry completed without error.
func (e Entry) IsSuccess() bool {
	return e.Err == nil
}

// ResultName returns a stable lowercase name for the result code relative to
// the entry's operation.
func (e Entry) ResultName() string {
	switch e.Result {
	case EffectApplied:
		return "applied"
	case EffectAlreadySatisfied:
		return "already_satisfied"
	case EffectPreserved:
		return "preserved"
	case EffectPreservedConflict:
		return "preserved_conflict"
	case EffectPreservedPolicy:
		return "preserved_policy"
	case EffectPreservedUnverifiable:
		return "preserved_unverifiable"
	case EffectFailed:
		return "failed"
	}
	switch e.Op {
	case OpEnsure:
		switch e.Result {
		case EnsureEnsured:
			return "ensured"
		case EnsureSkippedPolicy:
			return "skipped_policy"
		case EnsureFailed:
			return "failed"
		}
	case OpLoad:
		switch e.Result {
		case LoadMissing:
			return "missing"
		case LoadTraversed:
			return "traversed"
		case LoadPreservedMissing:
			return "preserved_missing"
		}
	case OpValidate:
		switch e.Result {
		case ValidateOK:
			return "ok"
		case ValidateFailed:
			return "failed"
		}
	case OpRefresh:
		switch e.Result {
		case LoadMissing:
			return "missing"
		case LoadTraversed:
			return "traversed"
		case LoadPreservedMissing:
			return "preserved_missing"
		case RefreshRetained:
			return "retained"
		case RefreshMarked:
			return "marked"
		case RefreshPruned:
			return "pruned"
		case RefreshAdopted:
			return "adopted"
		case RefreshMemberFailure:
			return "member_failed"
		}
	}

	return "unknown"
}

// Report

// Report collects Entry values recorded by callers.
//
// A Report is safe for concurrent Record calls.
type Report struct {
	mu      sync.RWMutex
	entries []Entry
}

type reportTreeNode struct {
	name     string
	path     string
	children []*reportTreeNode
	entries  []Entry
	index    map[string]*reportTreeNode
}

// Record appends one entry to the report.
func (r *Report) Record(entry Entry) {
	if r == nil {
		return
	}

	r.mu.Lock()
	r.entries = append(r.entries, entry)
	r.mu.Unlock()
}

// Entries returns a snapshot copy of the currently recorded entries.
func (r *Report) Entries() []Entry {
	if r == nil {
		return nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	entries := make([]Entry, len(r.entries))
	copy(entries, r.entries)
	return entries
}

// Len returns the number of recorded entries.
func (r *Report) Len() int {
	if r == nil {
		return 0
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.entries)
}

// HasErrors reports whether any recorded entry carries an error.
func (r *Report) HasErrors() bool {
	if r == nil {
		return false
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, entry := range r.entries {
		if entry.IsError() {
			return true
		}
	}

	return false
}

// Filter returns a snapshot of recorded entries for which keep returns true.
func (r *Report) Filter(keep func(Entry) bool) []Entry {
	if r == nil {
		return nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	entries := make([]Entry, 0, len(r.entries))
	for _, entry := range r.entries {
		if keep(entry) {
			entries = append(entries, entry)
		}
	}

	return entries
}

// Sort reorders the recorded entries in place using less.
func (r *Report) Sort(less func(a Entry, b Entry) bool) {
	if r == nil {
		return
	}

	r.mu.Lock()
	sort.Slice(r.entries, func(i int, j int) bool {
		return less(r.entries[i], r.entries[j])
	})
	r.mu.Unlock()
}

// SortByPath sorts the recorded entries by path, then operation, then result.
func (r *Report) SortByPath() {
	r.Sort(func(a Entry, b Entry) bool {
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Op != b.Op {
			return a.Op < b.Op
		}
		return a.Result < b.Result
	})
}

// RenderTree renders the recorded entries as a path-oriented tree.
//
// Entries are sorted by path, operation, and result before rendering.
func (r *Report) RenderTree() string {
	entries := r.Entries()
	if len(entries) == 0 {
		return ""
	}

	sort.Slice(entries, func(i int, j int) bool {
		if entries[i].Path != entries[j].Path {
			return entries[i].Path < entries[j].Path
		}
		if entries[i].Op != entries[j].Op {
			return entries[i].Op < entries[j].Op
		}
		return entries[i].Result < entries[j].Result
	})

	root := &reportTreeNode{index: make(map[string]*reportTreeNode)}

	for _, entry := range entries {
		parts := splitReportPath(entry.Path)
		cur := root
		full := ""
		for _, part := range parts {
			if full == "" {
				full = part
			} else {
				full = filepath.Join(full, part)
			}

			child, ok := cur.index[part]
			if !ok {
				child = &reportTreeNode{name: part, path: full, index: make(map[string]*reportTreeNode)}
				cur.index[part] = child
				cur.children = append(cur.children, child)
			}
			cur = child
		}
		cur.entries = append(cur.entries, entry)
	}

	var lines []string
	renderRoot := reportRenderRoot(root)
	if renderRoot == root {
		renderReportNode(root, "", &lines)
	} else {
		renderReportNode(&reportTreeNode{children: []*reportTreeNode{renderRoot}}, "", &lines)
	}
	return strings.Join(lines, "\n")
}

func splitReportPath(path string) []string {
	clean := filepath.Clean(path)
	volume := filepath.VolumeName(clean)
	rest := strings.TrimPrefix(clean, volume)
	rest = strings.TrimPrefix(rest, string(filepath.Separator))

	parts := make([]string, 0, strings.Count(rest, string(filepath.Separator))+1)
	if volume != "" {
		parts = append(parts, volume)
	} else if filepath.IsAbs(clean) {
		parts = append(parts, string(filepath.Separator))
	}

	if rest == "" || rest == "." {
		return parts
	}

	for _, part := range strings.Split(rest, string(filepath.Separator)) {
		if part == "" || part == "." {
			continue
		}
		parts = append(parts, part)
	}

	return parts
}

func reportRenderRoot(root *reportTreeNode) *reportTreeNode {
	if root == nil {
		return nil
	}

	cur := root
	for len(cur.entries) == 0 && len(cur.children) == 1 && len(cur.children[0].entries) == 0 {
		cur = cur.children[0]
	}

	return cur
}

func renderReportNode(n *reportTreeNode, prefix string, lines *[]string) {
	if n == nil {
		return
	}

	sort.Slice(n.children, func(i int, j int) bool {
		return n.children[i].name < n.children[j].name
	})

	for i, child := range n.children {
		lastChild := i == len(n.children)-1
		connector := "|- "
		nextPrefix := prefix + "|  "
		if lastChild {
			connector = "`- "
			nextPrefix = prefix + "   "
		}

		line := prefix + connector + child.name
		for _, entry := range child.entries {
			line += " [" + entry.Op.String() + ":" + entry.ResultName() + "]"
		}
		*lines = append(*lines, line)
		renderReportNode(child, nextPrefix, lines)
	}
}

// Operation identifies which deep traversal operation produced a report entry
// or root result.
type Operation uint8

const (
	// OpEnsure identifies a node-level Ensure operation.
	OpEnsure Operation = iota + 1

	// OpLoad identifies a load operation.
	OpLoad

	// OpValidate identifies validation.
	OpValidate Operation = 6
	// Operation names identify report entries; a name alone does not imply an
	// implemented deep driver.
	OpStatus         Operation = 7
	OpRefresh        Operation = 8
	OpSave           Operation = 9
	OpSeed           Operation = 10
	OpClear          Operation = 11
	OpEmpty          Operation = 12
	OpReset          Operation = 13
	OpRender         Operation = 14
	OpAcceptBaseline Operation = 15
)

// String returns the lowercase operation name used in reports.
func (op Operation) String() string {
	switch op {
	case OpEnsure:
		return "ensure"
	case OpLoad:
		return "load"
	case OpValidate:
		return "validate"
	case OpStatus:
		return "status"
	case OpRefresh:
		return "refresh"
	case OpSave:
		return "save"
	case OpAcceptBaseline:
		return "accept_baseline"
	case OpSeed:
		return "seed"
	case OpClear:
		return "clear"
	case OpEmpty:
		return "empty"
	case OpReset:
		return "reset"
	case OpRender:
		return "render"
	default:
		return "unknown"
	}
}

// ResultCode is an operation-specific outcome code returned by deep
// traversal operations and recorded in reports.
//
// Interpret a ResultCode together with the Operation that produced it.
type ResultCode uint8

// IsIncomplete reports whether r represents a failed or policy-preserved
// outcome that leaves an operation's intended effect incomplete.
func (r ResultCode) IsIncomplete() bool {
	switch r {
	case EffectFailed, EnsureFailed, ValidateFailed, RefreshMemberFailure,
		EffectPreserved, EffectPreservedPolicy, EffectPreservedConflict,
		EffectPreservedUnverifiable, LoadPreservedMissing:
		return true
	default:
		return false
	}
}

// Completion describes effect fulfillment separately from execution error.
// A completion accompanying a non-nil error is not a successful outcome.
type Completion uint8

const (
	CompletionComplete Completion = iota + 1
	CompletionIncomplete
)

// General effect results can be reported for any operation. Preserved denotes
// an intended effect declined by policy, not an execution failure.
const (
	EffectApplied ResultCode = iota + 96
	EffectAlreadySatisfied
	EffectPreserved
	EffectFailed
	EffectPreservedConflict
	EffectPreservedPolicy
	EffectPreservedUnverifiable
)

const (
	// EnsureEnsured reports that the visited node was ensured successfully.
	EnsureEnsured ResultCode = iota + 1

	// EnsureSkippedPolicy reports that ensure was skipped by the current ensure
	// policy.
	EnsureSkippedPolicy

	// EnsureFailed reports that ensure failed.
	EnsureFailed
)

const (
	// LoadMissing reports that the target was observed missing on disk.
	LoadMissing ResultCode = 17

	// LoadTraversed reports that traversal continued through a container node.
	LoadTraversed ResultCode = 18

	// LoadPreservedMissing reports that a local Load retained a missing source's content.
	LoadPreservedMissing ResultCode = 21
)

const (
	RefreshRetained ResultCode = iota + 32
	RefreshMarked
	RefreshPruned
	RefreshAdopted
	RefreshMemberFailure
)

const (
	// ValidateOK reports that validation completed successfully for the visited
	// node.
	ValidateOK ResultCode = 80

	// ValidateFailed reports that validation failed.
	ValidateFailed ResultCode = 83
)
