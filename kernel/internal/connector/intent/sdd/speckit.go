package sdd

import (
	"bytes"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/kamisrini/proofbound/kernel/internal/connector/intent"
)

// Spec Kit mapping (docs/plans/R2-speckit-spec.md §3, SDD-INV-69..71). A feature is a directory
// directly under the profile's root; its spec.md is one requirement record; the feature has a
// change intent once its sibling (tasks.md) exists. There is no archive.

// A promise line is a top-level bullet whose bold part is the id, optionally with a parenthesised
// label and a colon inside or after the bold: `- **FR-001**: …`, `* **FR-020 (R1)**: …`,
// `- **SC-002:** …`. The label stays in the statement. (SDD-INV-69, amended by
// docs/plans/promise-unit-spec.md §2.)
var (
	specKitObligationRE = regexp.MustCompile(`^[-*] \*\*((?:FR|SC|NFR)-[0-9]+)(?: \(([^()*]+)\))?:?\*\*:? (.+)$`)
	// specKitShapeRE is any line that looks like a promise: a bullet (any indent) whose bold part
	// starts with FR, SC or NFR and a number, in any case (`**SC Account**` or `**NFR**s` is not one). One that specKitObligationRE does not read is named
	// (promise-unparsed), never dropped.
	specKitShapeRE = regexp.MustCompile(`(?i)^\s*[-*+]\s+\*\*\s*(?:FR|SC|NFR)\s*[-_ ]?\s*[0-9]`)
)

// SpecKitUnparsed returns the 1-based numbers of the lines that look like promises but are not read
// as one (for `task start`, which names them before any work starts).
func SpecKitUnparsed(text string) []int {
	lines := splitLines(text)
	mask := fenceMask(lines)
	var out []int
	for i, line := range lines {
		if !mask[i] && specKitShapeRE.MatchString(line) && !specKitObligationRE.MatchString(line) {
			out = append(out, i+1)
		}
	}
	return out
}

// SpecKitPromiseIDs returns the obligation ids a feature spec declares, in file order, or the §7
// cause that keeps it from being a record.
func SpecKitPromiseIDs(text string) ([]string, string) {
	obls, cause, unit := parseSpecKit(text)
	if !unit {
		return nil, "no-promises"
	}
	var ids []string
	for _, o := range obls {
		ids = append(ids, o.ID)
	}
	return ids, cause
}

// parseSpecKit reads the obligation lines of a feature spec outside code fences. A promise's
// statement is its line plus every following indented, non-blank line that is not itself
// promise-shaped (a wrapped requirement is read whole). unit is false when the spec has no
// obligation line (it is then not a record unit); cause is a §7 cause or "".
func parseSpecKit(text string) (obls []intent.Obligation, cause string, unit bool) {
	lines := splitLines(text)
	mask := fenceMask(lines)
	seen := map[string]bool{}
	for i, line := range lines {
		if mask[i] {
			continue
		}
		m := specKitObligationRE.FindStringSubmatch(line)
		if m == nil {
			if specKitShapeRE.MatchString(line) {
				return nil, "promise-unparsed", true
			}
			continue
		}
		unit = true
		parts := []string{jsTrim(m[3])}
		for j := i + 1; j < len(lines) && !mask[j]; j++ {
			next := lines[j]
			if strings.TrimSpace(next) == "" || (next[0] != ' ' && next[0] != '\t') || specKitShapeRE.MatchString(next) {
				break
			}
			parts = append(parts, jsTrim(next))
		}
		statement := strings.Join(parts, " ")
		if m[2] != "" && !blank(parts[0]) {
			statement = "(" + jsTrim(m[2]) + ") " + statement
		}
		id := "O-" + m[1]
		switch {
		case blank(statement):
			cause = "statement-blank"
		case seen[id]:
			cause = "obligation-collision"
		}
		if cause != "" {
			return nil, cause, true
		}
		seen[id] = true
		obls = append(obls, intent.Obligation{ID: id, Statement: statement, State: "active"})
	}
	return obls, "", unit
}

func (p *Provider) mapSpecKit(st *stateResult, arts []Artifact, prof Artifact, profLine string, pr profile) (*stateResult, error) {
	byPath := map[string]Artifact{}
	children := map[string][]Artifact{}
	for _, a := range arts[1:] {
		byPath[a.Path] = a
		children[path.Dir(a.Path)] = append(children[path.Dir(a.Path)], a)
	}
	rootEntry, ok := byPath[pr.Root]
	if !ok {
		return st, nil
	}
	if rootEntry.Mode != "040000" {
		st.stateSkip = "non-regular-file"
		st.skips = append(st.skips, unitSkip{"profile", "non-regular-file", digestLines([]string{profLine, lineOf(rootEntry)})})
		return st, nil
	}
	under := func(dir string) []Artifact {
		var out []Artifact
		for _, a := range arts[1:] {
			if len(a.Path) > len(dir) && a.Path[:len(dir)+1] == dir+"/" {
				out = append(out, a)
			}
		}
		return out
	}
	unitDigest := func(e Artifact) string {
		lines := []string{profLine, lineOf(e)}
		for _, a := range under(e.Path) {
			lines = append(lines, lineOf(a))
		}
		return digestLines(lines)
	}
	for _, fe := range children[pr.Root] {
		name := path.Base(fe.Path)
		if !isChangeEntryMode(fe.Mode) || !inDomain(name) {
			continue // regular files under the root are not features
		}
		if strings.Contains(name, SliceSep) {
			// "--" names a promise slice (SDD-INV-74, review M2); checked before the name is registered.
			st.skips = append(st.skips, unitSkip{"change " + name, "name-reserved", unitDigest(fe)})
			continue
		}
		cr := &changeResult{}
		st.changes[name] = cr
		fail := func(cause string) {
			cr.skip, cr.rev = cause, nil
			st.skips = append(st.skips, unitSkip{"change " + name, cause, unitDigest(fe)})
		}
		if !utf8.ValidString(name) {
			fail("invalid-utf8")
			continue
		}
		if fe.Mode != "040000" {
			fail("non-regular-file")
			continue
		}
		if _, err := slug(name); err != nil {
			fail("slug-too-short")
			continue
		}
		var rec *record
		if spec, ok := byPath[fe.Path+"/spec.md"]; ok {
			r := &record{change: name, key: name, unitPath: spec.Path, posLine: lineOf(spec)}
			switch {
			case !spec.Regular:
				r.skip, rec = "non-regular-file", r
			case !utf8.ValidString(spec.Path) || !utf8.Valid(spec.Bytes):
				r.skip, rec = "invalid-utf8", r
			case bytes.IndexByte(spec.Bytes, 0) >= 0:
				r.skip, rec = "nul-byte", r
			default:
				obls, cause, unit := parseSpecKit(string(spec.Bytes))
				if unit {
					rec = r
					r.skip = cause
					if cause == "" {
						if err := p.buildRecord(name, spec, prof, pr, obls, true, &r.skip, &r.rev, &r.obligations); err != nil {
							return nil, err
						}
					}
				}
			}
		}
		if rec != nil {
			if rec.skip != "" {
				st.skips = append(st.skips, unitSkip{"requirement " + rec.unitPath, rec.skip, digestLines([]string{profLine, rec.posLine})})
			} else {
				st.revisions = append(st.revisions, *rec.rev)
			}
		}
		sibling, planned := byPath[fe.Path+"/"+pr.Sibling]
		switch {
		case !planned || rec == nil:
			cr.absent = true // no sibling (not planned) or no requirement: no change intent
			continue
		case !sibling.Regular:
			fail("non-regular-file")
			continue
		case rec.skip != "":
			fail("cascade")
			if err := p.addSlices(st, name, fe.Path, under(fe.Path), true, prof, profLine, pr, nil, "cascade"); err != nil {
				return nil, err
			}
			continue
		}
		rev, cause, err := p.buildChange(name, fe, true, under(fe.Path), prof, pr, []*record{rec})
		if err != nil {
			return nil, err
		}
		if cause != "" {
			fail(cause)
		} else {
			cr.rev = rev
			st.revisions = append(st.revisions, *rev)
		}
		if err := p.addSlices(st, name, fe.Path, under(fe.Path), true, prof, profLine, pr, []*record{rec}, cause); err != nil {
			return nil, err
		}
	}
	return finishState(st), nil
}
