package cli

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"regexp"
	"strings"

	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
)

// whyMarker opens the reviewer's reasons in an OV artifact's text (CLI-INV-136,
// VD-review-reason-in-text-zigyca). The text after the front matter is covered by the self-digest
// and the .sig, and no parser of the verdict reads it.
const whyMarker = "Why, in the reviewer's words (shown, never counted):"

var whyLineRE = regexp.MustCompile(`^- (O-[A-Za-z0-9._-]+) (NOT_SATISFIED|INCONCLUSIVE): (.+)$`)

// verdictWhyBlock is the text seal appends to an OV artifact: the marker, then one line per
// obligation with a reason on Not kept or Inconclusive, in the verdict's obligation order; "" when
// there is none, so a verdict without reasons keeps today's bytes. A reason that is not one clean line,
// that holds the self-digest's needle, or that could not name exactly one obligation is refused.
func verdictWhyBlock(verdict draftVerdict, obligations []connectorreviews.ObligationOutcome) (string, error) {
	reasons := map[string]string{}
	for _, o := range verdict.Obligations {
		reasons[o.Source+"\x00"+o.RequirementID+"\x00"+o.ArtifactSHA256+"\x00"+o.ObligationID] = strings.TrimSpace(o.Reason)
	}
	var lines []string
	for _, o := range obligations {
		reason := reasons[o.Source+"\x00"+o.RequirementID+"\x00"+o.ArtifactSHA256+"\x00"+o.ObligationID]
		if reason == "" || (o.Outcome != "NOT_SATISFIED" && o.Outcome != "INCONCLUSIVE") {
			continue
		}
		if err := checkReason(reason); err != nil {
			return "", fmt.Errorf("seal: the reason for %s: %w", printableUnit(o.ObligationID), err)
		}
		if strings.Contains(reason, `"artifact_sha256"`) {
			return "", fmt.Errorf("seal: the reason for %s may not contain \"artifact_sha256\"", printableUnit(o.ObligationID))
		}
		for _, other := range obligations {
			if other.ObligationID == o.ObligationID && other.Outcome == o.Outcome && outcomeKey(other) != outcomeKey(o) {
				return "", fmt.Errorf("seal: %s is %s under two revisions of its requirement in one review, so its reason cannot name one; leave the reason empty", printableUnit(o.ObligationID), o.Outcome)
			}
		}
		lines = append(lines, "- "+o.ObligationID+" "+o.Outcome+": "+reason+"\n")
	}
	if len(lines) == 0 {
		return "", nil
	}
	return "\n" + whyMarker + "\n" + strings.Join(lines, ""), nil
}

// whyKey names one obligation of one requirement revision.
func whyKey(requirementID, requirementSHA, obligationID string) string {
	return requirementID + "\x00" + requirementSHA + "\x00" + obligationID
}

// verdictWhy reads the reasons from a parsed OV artifact's bytes: only lines after the marker, each
// naming exactly one obligation the front matter records with that outcome. Anything else is ignored.
// The caller has checked the file's digest and signature.
func verdictWhy(data []byte, v connectorreviews.ObligationVerdict) map[string]string {
	out := map[string]string{}
	text := string(data)
	i := strings.Index(text, "\n"+whyMarker+"\n")
	if i < 0 {
		return out
	}
	// The marker must come after the front matter's closing line.
	if j := strings.Index(text, "\n---\n"); j < 0 || i < j {
		return out
	}
	for _, line := range strings.Split(text[i+len(whyMarker)+2:], "\n") {
		m := whyLineRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		var hit []connectorreviews.ObligationOutcome
		for _, o := range v.Obligations {
			if o.ObligationID == m[1] && o.Outcome == m[2] {
				hit = append(hit, o)
			}
		}
		if len(hit) != 1 {
			continue
		}
		out[whyKey(hit[0].RequirementID, hit[0].ArtifactSHA256, hit[0].ObligationID)] = m[3]
	}
	return out
}

// fillWhy sets each Not kept or Inconclusive promise's Why from the verdict that decided it (a pass
// apart from the pure computePromises): read at root's HEAD (a past moment of the page computes from a
// worktree at that moment), shown only when the file's digest matches the ledger's and its .sig
// verifies with the key HEAD declares for its reviewer.
func fillWhy(ctx context.Context, root, head string, changes []promiseChange) {
	if head == "" {
		head = "HEAD"
	}
	var keys map[string]ed25519.PublicKey // loaded only when a promise needs them
	read := map[string]map[string]string{}
	for i := range changes {
		for j := range changes[i].Promises {
			p := &changes[i].Promises[j]
			if p.verdictPath == "" || (p.State != promiseNotKept && p.State != promiseUnsure) {
				continue
			}
			reasons, seen := read[p.verdictPath+"\x00"+p.verdictSHA]
			if !seen {
				reasons = map[string]string{}
				if data, err := gitBytes(ctx, root, "show", head+":"+p.verdictPath); err == nil {
					if v, err := connectorreviews.ParseObligationVerdict(p.verdictPath, data); err == nil && v.ArtifactSHA256 == p.verdictSHA {
						if keys == nil {
							keys = declaredKeys(ctx, root, head)
						}
						if _, ok := fileSignatureAt(ctx, root, head, p.verdictPath, data, v.DeclaredReviewer, keys); ok {
							reasons = verdictWhy(data, v)
						}
					}
				}
				read[p.verdictPath+"\x00"+p.verdictSHA] = reasons
			}
			p.Why = printableUnit(reasons[p.whyKey])
		}
	}
}

// whySuffix is ": <reason>" when there is one.
func whySuffix(why string) string {
	if why == "" {
		return ""
	}
	return ": " + why
}

// coveredNoteRE is check's FIXFWD note for a commit a whole-change review covers when the review's
// own commit does not pass (fixforward.go: name+" fixes nothing forward: "+short(c,12)+" itself does
// not pass").
var coveredNoteRE = regexp.MustCompile(`^FIXFWD-([0-9a-f]{12})\.json fixes nothing forward: ([0-9a-f]{12}) itself does not pass$`)

// coveringNotes splits a commit's FIXFWD notes into the covering commits (12-character prefixes) of
// whole-change reviews that do not pass, and the other notes (CLI-INV-139).
func coveringNotes(notes []string) (covers, rest []string) {
	for _, n := range notes {
		if m := coveredNoteRE.FindStringSubmatch(n); m != nil && m[1] == m[2] {
			covers = append(covers, m[1])
			continue
		}
		rest = append(rest, n)
	}
	return covers, rest
}

// coveredCommits is every NO REVIEW commit of the report covered by a whole-change review that does
// not pass (CLI-INV-139), mapped to the newest covering commit's 12-character prefix: every FIXFWD
// note on it is such a refusal (any other note means a later review left it out, so it needs its own
// review), and that covering commit's own C1 state is neither PASS nor FIXED FORWARD (the note is never
// withdrawn once a later review fixes the covering commit forward).
func coveredCommits(rep auditReport) map[string]string {
	out := map[string]string{}
	state, order := map[string]string{}, map[string]int{}
	type line struct{ commit, state, reason string }
	var lines []line
	for _, c := range rep.Controls {
		if c.ID != "C1" {
			continue
		}
		for _, e := range c.Evidence {
			st, reason, _ := strings.Cut(e.Text, ": ")
			if len(e.Commit) >= 12 {
				state[e.Commit[:12]] = st
			}
			lines = append(lines, line{e.Commit, st, reason})
		}
	}
	for i, c := range rep.Commits {
		order[short(c.Commit, 12)] = i + 1
	}
	for _, l := range lines {
		if l.state != checkNoReview {
			continue
		}
		_, notes := splitFixfwdNotes(l.reason)
		covers, rest := coveringNotes(notes)
		if len(covers) == 0 || len(rest) > 0 {
			continue
		}
		newest := covers[0]
		for _, p := range covers[1:] {
			if order[p] > order[newest] {
				newest = p
			}
		}
		if st := state[newest]; st == checkPass || st == checkFixedForward {
			continue
		}
		out[l.commit] = newest
	}
	return out
}
