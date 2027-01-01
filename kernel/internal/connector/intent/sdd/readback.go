package sdd

import (
	"strings"
)

// Promise is one promise of a spec file: its id in the record, its name (OpenSpec's requirement name;
// the bare id for Spec Kit) and its statement.
type Promise struct{ ID, Name, Statement string }

// ReadPromises returns the promises of one spec file of kit, in file order, through the same reader
// and id rule Revisions uses, or the §7 cause that keeps the file from being read. A caller that
// writes a spec file reads it back with this before it trusts what it wrote (P18).
func ReadPromises(kit, text string) ([]Promise, string) {
	var out []Promise
	if kit == KitSpecKit {
		obls, cause, _ := parseSpecKit(text)
		for _, o := range obls {
			out = append(out, Promise{ID: o.ID, Name: strings.TrimPrefix(o.ID, "O-"), Statement: o.Statement})
		}
		return out, cause
	}
	found, unpaired := parseDelta(text)
	if unpaired > 0 {
		return nil, "unpaired-rename"
	}
	obls, cause := openspecObligations(found)
	for i, o := range obls {
		out = append(out, Promise{ID: o.ID, Name: found[i].Name, Statement: o.Statement})
	}
	return out, cause
}

// KitOf is the kit and the changes root a profile's bytes name; ok is false when it is invalid.
func KitOf(raw []byte) (kit, root string, ok bool) {
	pr, err := parseProfile(raw)
	if err != nil {
		return "", "", false
	}
	return pr.Kit, pr.Root, true
}

// Fenced says which lines are in a code fence, by the rule both readers use.
func Fenced(lines []string) []bool { return fenceMask(lines) }

// Uncovered says which rule of a profile keeps a change at changePath, with its promises in specPath, from
// ever being read: "owner" or "sponsor", or "" when both are named (the causes owner-uncovered and
// sponsor-uncovered). An invalid profile names neither.
func Uncovered(raw []byte, changePath, specPath string) string {
	pr, err := parseProfile(raw)
	if err != nil {
		return "owner"
	}
	if _, ok := firstMatch(pr.Owners, specPath); !ok {
		return "owner"
	}
	if _, ok := firstMatch(pr.Sponsors, changePath); !ok {
		return "sponsor"
	}
	return ""
}
