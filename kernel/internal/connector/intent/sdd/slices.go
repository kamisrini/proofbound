package sdd

import (
	"bytes"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Promise slices (docs/plans/promise-unit-spec.md §1, SDD-INV-73..75, VD-promise-unit-of-claim-68jqbw).
// A change folder may hold promises/<slice>.txt, a list of the promise ids one piece of work delivers.
// Each list is its own change, named "<change>--<slice>", whose change intent targets exactly the
// listed obligations of the change's records. Claims, reviews, gates, warranties and drift then work
// on the slice unchanged, because a change intent's targets were always allowed to be a subset.

// SliceSep joins a change name and a slice name in the slice's change name.
const SliceSep = "--"

// PromisesDir is the folder, inside a change folder, that holds the slice files.
const PromisesDir = "promises"

var (
	sliceNameRE = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9]|-[a-z0-9]){0,39}$`)
	promiseIDRE = regexp.MustCompile(`^(?:O-)?([A-Z0-9][A-Z0-9-]{0,29})$`)
)

// SplitSlice splits a slice's change name "<change>--<slice>" at its first separator. ok is false
// when name is not a slice name.
func SplitSlice(name string) (change, slice string, ok bool) {
	i := strings.Index(name, SliceSep)
	if i <= 0 {
		return name, "", false
	}
	change, slice = name[:i], name[i+len(SliceSep):]
	return change, slice, sliceNameRE.MatchString(slice)
}

// ValidSliceName reports whether s may name a slice (lower-case letters, digits and single hyphens).
func ValidSliceName(s string) bool { return sliceNameRE.MatchString(s) }

// ParsePromiseList reads a slice file: one promise id per line (`FR-001` or `O-FR-001`), blank lines
// and lines starting with `#` ignored. It returns the obligation ids (`O-` prefixed, in file order)
// or a §7 cause: slice-unparsed-line, slice-duplicate-promise, slice-empty.
func ParsePromiseList(text string) (ids []string, cause string) {
	seen := map[string]bool{}
	for _, line := range splitLines(text) {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		m := promiseIDRE.FindStringSubmatch(t)
		if m == nil {
			return nil, "slice-unparsed-line"
		}
		id := "O-" + m[1]
		if seen[id] {
			return nil, "slice-duplicate-promise"
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, "slice-empty"
	}
	return ids, ""
}

// addSlices maps the slice files of change n (its change folder dir, the artifacts under it, its
// records) into slice changes. parentCause is the change's own cause ("" when it was built): a slice
// of a change that could not be built cascades.
func (p *Provider) addSlices(st *stateResult, n, dir string, files []Artifact, active bool, prof Artifact, profLine string, pr profile, recs []*record, parentCause string) error {
	for _, a := range files {
		if path.Dir(a.Path) != dir+"/"+PromisesDir || !strings.HasSuffix(a.Path, ".txt") {
			continue
		}
		slice := strings.TrimSuffix(path.Base(a.Path), ".txt")
		name := n + SliceSep + slice
		cr := &changeResult{}
		cause := ""
		switch {
		case !sliceNameRE.MatchString(slice):
			cause = "slice-bad-name"
		case st.changes[name] != nil:
			cause = "slice-name-collision"
		case parentCause != "":
			cause = "cascade"
		case !a.Regular:
			cause = "non-regular-file"
		case !utf8.Valid(a.Bytes):
			cause = "invalid-utf8"
		case bytes.IndexByte(a.Bytes, 0) >= 0:
			cause = "nul-byte"
		}
		var sub []*record
		if cause == "" {
			ids, c := ParsePromiseList(string(a.Bytes))
			cause = c
			want := map[string]bool{}
			for _, id := range ids {
				want[id] = true
			}
			found := map[string]bool{}
			for _, r := range recs {
				var keep []string
				for _, o := range r.obligations {
					if want[o] {
						keep = append(keep, o)
						found[o] = true
					}
				}
				if len(keep) > 0 {
					cp := *r
					cp.obligations = keep
					sub = append(sub, &cp)
				}
			}
			if cause == "" && len(found) != len(want) {
				cause = "slice-unknown-promise"
			}
		}
		if cause == "" {
			rev, c, err := p.buildChange(name, a, active, files, prof, pr, sub)
			if err != nil {
				return err
			}
			cause, cr.rev = c, rev
		}
		if prev := st.changes[name]; prev == nil {
			st.changes[name] = cr
		}
		if cause != "" {
			cr.skip, cr.rev = cause, nil
			st.skips = append(st.skips, unitSkip{"change " + name, cause, digestLines([]string{profLine, lineOf(a)})})
			continue
		}
		st.revisions = append(st.revisions, *cr.rev)
	}
	return nil
}
