package recipe

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
	"github.com/qlustra/conduit/scope"
	"github.com/qlustra/sail"
)

// ErrBrokenBoundary is returned by Detect when a candidate root contains a
// marker path whose physical entry has the wrong filesystem kind or cannot be
// inspected due to an OS or path-safety error. During DetectWalkUpward, Detect
// stops at that nearer broken boundary instead of silently escaping to an
// enclosing parent directory.
var ErrBrokenBoundary = errors.New("broken layout detection boundary")

// DetectSearch selects whether Detect inspects only the supplied root or walks
// upward through parent directories.
type DetectSearch uint8

const (
	// DetectExact inspects only the supplied root directory (default).
	DetectExact DetectSearch = iota
	// DetectWalkUpward starts at root and walks parent directories until a match
	// or a broken marker boundary is encountered.
	DetectWalkUpward
)

// DetectMatch selects how multiple marker signals combine at one candidate root.
type DetectMatch uint8

const (
	// DetectAny matches when at least one marker is present with the right kind
	// and no marker is broken (default).
	DetectAny DetectMatch = iota
	// DetectAll matches only when every declared marker is present with the right
	// kind.
	DetectAll
)

// DetectOptions configures Detect.
type DetectOptions struct {
	// Context supplies PathSafetyPolicy (required; zero is invalid) and
	// optional Scope filter.
	Context layout.Context
	Search  DetectSearch
	Match   DetectMatch

	// CeilingDirs lists exclusive outer boundary directories for
	// DetectWalkUpward. Upward traversal stops cleanly before inspecting any
	// ceiling directory. Non-existent ceilings are permitted (supporting
	// portable deny lists), while existing ceilings must be real directories
	// (symlink leaves and non-directories are always rejected, and ceiling
	// ancestors honor Context.PathSafetyPolicy). On platforms where temp paths
	// contain symlinks (such as macOS /tmp or /var), canonicalize them with
	// filepath.EvalSymlinks before passing them as ceilings.
	//
	// Setting CeilingDirs with DetectExact or starting root equal to a ceiling
	// directory returns an error.
	CeilingDirs []string

	// DiscoverAcrossFilesystem controls whether DetectWalkUpward may climb
	// across filesystem/mount boundaries (st_dev changes on Unix). When false
	// (default), upward search stops cleanly before entering a parent on a
	// different filesystem, matching Git's discovery boundary.
	//
	// Setting DiscoverAcrossFilesystem with DetectExact returns an error.
	DiscoverAcrossFilesystem bool
}

// MarkerSignal records the physical presence/kind inspection of one marker
// declared with the conduit:"...,marker" qualifier.
type MarkerSignal struct {
	DeclaredPath string
	Path         string
	ExpectedKind string
	DiskState    layout.DiskState
	WrongKind    bool
	Err          error
}

// DetectOutcome reports the result of Detect.
type DetectOutcome struct {
	Matched        bool
	Root           string
	BrokenBoundary bool
	Signals        []MarkerSignal
}

type markerDecl struct {
	relPath string
	kind    grammar.EntryKind
}

// Detect checks whether root (or an enclosing ancestor under DetectWalkUpward)
// matches layout L by inspecting Carriers carrying the marker qualifier
// (e.g. conduit:"dir,marker", conduit:"file,marker", conduit:"format,marker").
//
// Detect strictly inspects physical disk presence and filesystem entry kind:
// it never opens files, decodes content, or invokes any Validator. A malformed
// file at a valid marker kind matches cleanly because presence is distinct from
// content health.
func Detect[L any](root string, opts DetectOptions) (DetectOutcome, error) {
	if strings.TrimSpace(root) == "" {
		return DetectOutcome{}, fmt.Errorf("detect: root path is required")
	}
	if opts.Search != DetectExact && opts.Search != DetectWalkUpward {
		return DetectOutcome{}, fmt.Errorf("detect: invalid search policy %d", opts.Search)
	}
	if opts.Match != DetectAny && opts.Match != DetectAll {
		return DetectOutcome{}, fmt.Errorf("detect: invalid match policy %d", opts.Match)
	}
	if opts.Search == DetectExact {
		if len(opts.CeilingDirs) > 0 {
			return DetectOutcome{}, fmt.Errorf("detect: CeilingDirs is only valid with DetectWalkUpward")
		}
		if opts.DiscoverAcrossFilesystem {
			return DetectOutcome{}, fmt.Errorf("detect: DiscoverAcrossFilesystem is only valid with DetectWalkUpward")
		}
	}
	if err := opts.Context.Scope.Validate(); err != nil {
		return DetectOutcome{}, fmt.Errorf("detect: %w", err)
	}
	safety := opts.Context.PathSafetyPolicy
	if err := safety.Validate(); err != nil {
		return DetectOutcome{}, fmt.Errorf("detect: %w", err)
	}

	markers, err := collectMarkers[L](opts.Context.Scope)
	if err != nil {
		return DetectOutcome{}, fmt.Errorf("detect: %w", err)
	}
	if len(markers) == 0 {
		var zero L
		return DetectOutcome{}, fmt.Errorf("detect: layout %T declares no marker carriers", zero)
	}

	candidate := filepath.Clean(root)
	var ceilings map[string]struct{}
	var fsBoundary deviceTracker
	if opts.Search == DetectWalkUpward {
		abs, err := filepath.Abs(candidate)
		if err != nil {
			return DetectOutcome{}, fmt.Errorf("detect: resolve root %q: %w", root, err)
		}
		candidate = abs
		ceilings, err = resolveCeilingDirs(candidate, opts.CeilingDirs, safety)
		if err != nil {
			return DetectOutcome{}, err
		}
		if !opts.DiscoverAcrossFilesystem {
			if _, err := fsBoundary.step(candidate); err != nil {
				return DetectOutcome{}, fmt.Errorf("detect: %w", err)
			}
		}
	}

	for {
		outcome, err := inspectCandidate(candidate, markers, safety, opts.Match)
		if err != nil || outcome.Matched || opts.Search == DetectExact {
			return outcome, err
		}
		parent := filepath.Dir(candidate)
		if parent == candidate {
			return DetectOutcome{Matched: false}, nil
		}
		if _, hitCeiling := ceilings[parent]; hitCeiling {
			return DetectOutcome{Matched: false}, nil
		}
		if !opts.DiscoverAcrossFilesystem {
			crossed, err := fsBoundary.step(parent)
			if err != nil {
				return DetectOutcome{}, fmt.Errorf("detect: %w", err)
			}
			if crossed {
				return DetectOutcome{Matched: false}, nil
			}
		}
		candidate = parent
	}
}

func resolveCeilingDirs(startRoot string, rawCeilings []string, safety policy.PathSafety) (map[string]struct{}, error) {
	if len(rawCeilings) == 0 {
		return nil, nil
	}
	ceilings := make(map[string]struct{}, len(rawCeilings))
	for _, raw := range rawCeilings {
		if strings.TrimSpace(raw) == "" {
			return nil, fmt.Errorf("detect: ceiling directory must not be empty")
		}
		abs, err := filepath.Abs(filepath.Clean(raw))
		if err != nil {
			return nil, fmt.Errorf("detect: resolve ceiling %q: %w", raw, err)
		}
		if _, err := fsys.Inspect(abs, fsys.KindDir, safety); err != nil {
			return nil, fmt.Errorf("detect: invalid ceiling directory %q: %w", raw, err)
		}
		if abs == startRoot {
			return nil, fmt.Errorf("detect: starting root %q cannot be a ceiling directory", startRoot)
		}
		ceilings[abs] = struct{}{}
	}
	return ceilings, nil
}

type markerPrefix struct {
	rel       string
	ancestors []scope.Tags
}

func collectMarkers[L any](sel scope.Selector) ([]markerDecl, error) {
	nav, err := grammar.Navigator()
	if err != nil {
		return nil, fmt.Errorf("compile grammar: %w", err)
	}
	model, err := grammar.Build[L]()
	if err != nil {
		return nil, fmt.Errorf("populate grammar: %w", err)
	}

	var markers []markerDecl
	var surveyErr error
	err = nav.Survey(model, sail.ChartOrder, markerPrefix{rel: "."},
		sail.Select[*grammar.Junction]().Encounter(func(_ sail.Encounter, p markerPrefix, token *grammar.Junction) markerPrefix {
			if surveyErr != nil {
				return p
			}
			if !token.Path.Present() {
				surveyErr = fmt.Errorf("path feature is required")
				return p
			}
			declared := token.Path.Get()
			if err := fsys.ValidateDeclaredRelativePath(declared); err != nil {
				surveyErr = err
				return p
			}
			tags, err := grammar.ParseScope(token.Scope)
			if err != nil {
				surveyErr = err
				return p
			}
			if err := grammar.ValidateJunctionSteward(token); err != nil {
				surveyErr = err
				return p
			}
			joined := filepath.Clean(filepath.Join(p.rel, declared))
			if !withinRelativeRoot(joined) {
				surveyErr = fmt.Errorf("path %q escapes layout root", declared)
				return p
			}
			nextAnc := make([]scope.Tags, len(p.ancestors)+1)
			copy(nextAnc, p.ancestors)
			nextAnc[len(p.ancestors)] = tags
			return markerPrefix{rel: joined, ancestors: nextAnc}
		}),
		sail.Select[grammar.Carrier]().Encounter(func(_ sail.Encounter, p markerPrefix, token grammar.Carrier) markerPrefix {
			if surveyErr != nil {
				return p
			}
			pathFeat := token.PathFeature()
			if !pathFeat.Present() {
				surveyErr = fmt.Errorf("path feature is required")
				return p
			}
			declared := pathFeat.Get()
			if err := fsys.ValidateDeclaredRelativePath(declared); err != nil {
				surveyErr = err
				return p
			}
			tags, err := grammar.ParseScope(token.ScopeFeature())
			if err != nil {
				surveyErr = err
				return p
			}
			if _, err := grammar.ParseSteward(token); err != nil {
				surveyErr = err
				return p
			}
			joined := filepath.Clean(filepath.Join(p.rel, declared))
			if !withinRelativeRoot(joined) {
				surveyErr = fmt.Errorf("path %q escapes layout root", declared)
				return p
			}
			if !token.MarkerQualifier().Present() {
				return p
			}
			if !sel.IsZero() && !sel.Matches(p.ancestors, tags) {
				return p
			}
			markers = append(markers, markerDecl{
				relPath: joined,
				kind:    token.EntryKind(),
			})
			return p
		}),
	)
	if err != nil {
		return nil, err
	}
	if surveyErr != nil {
		return nil, surveyErr
	}
	return markers, nil
}

func inspectCandidate(root string, markers []markerDecl, safety policy.PathSafety, match DetectMatch) (DetectOutcome, error) {
	signals := make([]MarkerSignal, 0, len(markers))
	matchedCount := 0
	var firstBroken error

	for _, m := range markers {
		full := filepath.Join(root, m.relPath)
		sig := inspectMarker(m.relPath, full, m.kind, safety)
		signals = append(signals, sig)
		if sig.Err != nil {
			if firstBroken == nil {
				firstBroken = sig.Err
			}
			continue
		}
		if sig.DiskState == layout.DiskPresent {
			matchedCount++
		}
	}

	if firstBroken != nil {
		return DetectOutcome{
			Matched:        false,
			Root:           root,
			BrokenBoundary: true,
			Signals:        signals,
		}, fmt.Errorf("detect: %w at %s: %w", ErrBrokenBoundary, root, firstBroken)
	}

	matched := false
	switch match {
	case DetectAny:
		matched = matchedCount > 0
	case DetectAll:
		matched = matchedCount == len(markers)
	}
	outRoot := ""
	if matched {
		outRoot = root
	}
	return DetectOutcome{
		Matched: matched,
		Root:    outRoot,
		Signals: signals,
	}, nil
}

func inspectMarker(relPath, fullPath string, kind grammar.EntryKind, safety policy.PathSafety) MarkerSignal {
	sig := MarkerSignal{
		DeclaredPath: relPath,
		Path:         fullPath,
		ExpectedKind: kind.String(),
		DiskState:    layout.DiskUnknown,
	}
	if err := fsys.GuardParents(fullPath, safety); err != nil {
		sig.Err = err
		return sig
	}
	info, err := os.Lstat(fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			sig.DiskState = layout.DiskMissing
			return sig
		}
		sig.Err = err
		return sig
	}
	sig.DiskState = layout.DiskPresent
	if !entryKindMatches(kind, info.Mode()) {
		sig.WrongKind = true
		sig.Err = fmt.Errorf("marker %s has wrong kind (expected %s)", fullPath, kind)
		return sig
	}
	return sig
}

func entryKindMatches(kind grammar.EntryKind, mode os.FileMode) bool {
	switch kind {
	case grammar.EntryDir:
		return mode&os.ModeSymlink == 0 && mode.IsDir()
	case grammar.EntryFile:
		return mode&os.ModeSymlink == 0 && mode.IsRegular()
	case grammar.EntryLink:
		return mode&os.ModeSymlink != 0
	default:
		return false
	}
}

func withinRelativeRoot(cleaned string) bool {
	return cleaned != ".." && !filepath.IsAbs(cleaned) && !strings.HasPrefix(cleaned, ".."+string(os.PathSeparator))
}
