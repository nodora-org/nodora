package glob

import (
	"path"
	"strings"

	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/types"
)

func matches() types.Func {
	return types.Func{
		Name:        "matches",
		Description: "Returns true if the subject string matches the glob pattern.",
		Args: []types.ArgSpec{
			{Name: "pattern", Description: "The glob pattern to match against.", Type: types.StringType, Required: true},
			{Name: "subj", Description: "The string to test.", Type: types.StringType, Required: true},
		},
		ReturnType: types.BoolType,
		Fn:         matchesImpl,
		Pure:       true,
	}
}

func matchesImpl(args []core.Value) (core.Value, error) {
	pattern := args[0]
	if pattern.IsUndefined() {
		return core.U(), nil
	}
	subj := args[1]
	if subj.IsUndefined() {
		return core.U(), nil
	}

	patternStr, ok := pattern.AsString()
	if !ok {
		return core.U(), diag.Note("expected string for 'pattern' argument, got %v", pattern.Type())
	}
	subjStr, ok := subj.AsString()
	if !ok {
		return core.U(), diag.Note("expected string for 'subj' argument, got %v", subj.Type())
	}

	matched, err := match(patternStr, subjStr)
	if err != nil {
		return core.U(), diag.Fail("invalid pattern %q: %w", patternStr, err)
	}

	return core.V(matched), nil
}

// Reports whether subj matches pattern. Patterns are split on '/' and
// each segment is matched with path.Match, except a segment that is exactly
// "**", which matches zero or more whole subject segments.
func match(pattern, subj string) (bool, error) {
	pats := strings.Split(pattern, "/")
	for _, p := range pats {
		if p == "**" {
			continue
		}
		// validate every segment up front so a malformed pattern is always
		// reported, even when matching stops before reaching it
		if _, err := path.Match(p, ""); err != nil {
			return false, err
		}
	}
	segs := strings.Split(subj, "/")

	// wildcard matching over segments, with "**" acting as the star. Keeping
	// only the most recent "**" as a backtrack point is sufficient because
	// every other pattern segment consumes exactly one subject segment
	pi, si := 0, 0
	starPi, starSi := -1, 0
	for si < len(segs) {
		if pi < len(pats) && pats[pi] == "**" {
			starPi, starSi = pi, si
			pi++
			continue
		}
		if pi < len(pats) {
			ok, _ := path.Match(pats[pi], segs[si])
			if ok {
				pi++
				si++
				continue
			}
		}
		if starPi < 0 {
			return false, nil
		}
		// let the last "**" absorb one more segment and retry
		starSi++
		pi, si = starPi+1, starSi
	}
	for pi < len(pats) && pats[pi] == "**" {
		pi++
	}
	return pi == len(pats), nil
}
