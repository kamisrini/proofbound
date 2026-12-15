package cli

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// How check counts a lock verdict (spec §4, CLI-INV-184): an fl-signed OV on x is a lock verdict
// when x's LOCK record is at HEAD (r2 H1); it counts only when rules 1–6 hold, worked out again here.

const askAPersonLock = "; ask a person to review it"

// lockRouted reports whether x's fl- verdicts are lock verdicts: its LOCK record is at HEAD.
func (s *signedRange) lockRouted(ctx context.Context, x string) bool {
	return s.headEntry(ctx, lockRecordPath(x)) != ""
}

// lockRowReason is "" when the lock verdict row counts: its bytes at HEAD with the row's digest, its
// signature by a key declared at the base and at HEAD, a lock verdict id, then lockReason.
func (s *signedRange) lockRowReason(ctx context.Context, x string, r reviewRow) string {
	file := printableUnit(r.path)
	oid := s.headEntry(ctx, r.path)
	data := s.blob(ctx, oid)
	if oid == "" || data == nil || connectorreviews.ArtifactSHA256(data) != r.digest {
		return "review record not at HEAD: " + file + "; commit the review records with the pull request"
	}
	name := pbwarranty.KeyName(r.reviewer)
	if !lockVerdictIDRE.MatchString(strings.TrimSuffix(path.Base(r.path), ".md")) {
		return "an fl- verdict beside a LOCK record that is not a lock verdict: " + file + askAPersonLock
	}
	sigOID := s.headEntry(ctx, r.path+".sig")
	if sigOID == "" {
		return "lock verdict not signed: " + file + askAPersonLock
	}
	pub, err := pbwarranty.CheckArtifactSig(data, s.blob(ctx, sigOID))
	if err != nil || s.headKeys[name] == nil || !pub.Equal(s.headKeys[name]) {
		return "lock verdict signature does not verify: " + file + askAPersonLock
	}
	if s.baseKeys[name] == nil || !s.baseKeys[name].Equal(s.headKeys[name]) {
		return "verifier key not declared at the base: " + printableUnit(name) + askAPersonLock
	}
	return s.lockReason(ctx, x, name)
}

// lockLinePrefix starts check's words for a commit a behavior lock accepted.
const lockLinePrefix = "reviewed by behavior lock "

// lockReason is rules 1–5 for x's lock verdicts by verifier, memoized; on success it also sets the
// check's words for x.
func (s *signedRange) lockReason(ctx context.Context, x, verifier string) string {
	if s.lockJudged == nil {
		s.lockJudged, s.lockLine = map[string]string{}, map[string]string{}
	}
	k := x + "\x00" + verifier
	if why, ok := s.lockJudged[k]; ok {
		return why
	}
	why, line := s.judgeLock(ctx, x, verifier)
	if why != "" {
		why = "lock verdict does not count: " + why + askAPersonLock
	} else {
		s.lockLine[x] = line
	}
	s.lockJudged[k] = why
	return why
}

// judgeLock is lockReason's rule: "" and the check's words when the lock verdicts on x count.
func (s *signedRange) judgeLock(ctx context.Context, x, verifier string) (string, string) {
	root := s.root
	if s.headEntry(ctx, fastLaneRecordPath(x)) != "" {
		return "both a LOCK record and a fast-lane record name " + short(x, 12) + "; a commit has one or the other", ""
	}
	rel := lockRecordPath(x)
	fields, err := verifyRecord(s.blob(ctx, s.headEntry(ctx, rel)), lockReviewSchema, s.headKeys)
	switch {
	case err != nil:
		return rel + " does not verify: " + err.Error(), ""
	case fields["commit"] != x:
		return rel + " judges another commit", ""
	case fields["by"] != verifier:
		return rel + " is signed by " + printableUnit(fields["by"]) + ", not by the verdicts' key " + verifier, ""
	}
	// Write-once (r2 M9): a LOCK record changed in this range blocks.
	for _, c := range s.changed {
		if c.path == rel && len(c.blobs) > 1 {
			return rel + " was rewritten in this range; a LOCK record is written once", ""
		}
	}
	j := lockRules(ctx, root, s.ledger, x, s.base)
	if j.Why != "" {
		return j.Why, ""
	}
	var locks []lockResult
	if json.Unmarshal([]byte(fields["locks"]), &locks) != nil || len(locks) != len(j.Locks) {
		return rel + " does not name every behavior lock that applies (" + strings.Join(lockNames(j.Locks), ", ") + ")", ""
	}
	var words []string
	for i, l := range j.Locks {
		r := locks[i]
		switch {
		case r.Name != l.Name || r.FrozenSHA256 != l.FrozenSHA:
			return rel + "'s lock " + printableUnit(r.Name) + " is not the lock at " + short(j.Parent, 12) + " (its frozen inputs differ)", ""
		case r.Result != lockHeld:
			return "behavior lock " + l.Name + " " + strings.ToLower(printableUnit(r.Result)) + ": " + printableUnit(r.Reason), ""
		case !containsString(l.File.Verifiers, verifier):
			return "behavior lock " + l.Name + " does not list " + verifier + " as a verifier", ""
		}
		if why := lockResultProblem(r, l.File); why != "" {
			return rel + "'s lock " + l.Name + " " + why, ""
		}
		valid := r.Mutants.Caught + r.Mutants.NotCaught
		words = append(words, fmt.Sprintf("%s (held, power %d/%d = %d%% ≥ %d%%", l.Name, r.Mutants.Caught, valid, r.PowerPercent, r.FloorPercent))
	}
	if fields["tree"] != j.Tree {
		return rel + " judged other code than " + short(x, 12) + " holds", ""
	}
	pub := s.headKeys[verifier]
	seed, err := hex.DecodeString(fields["seed"])
	if err != nil || len(seed) != ed25519.SignatureSize || !ed25519.Verify(pub, lockSeedMessage(j.Tree, j.Locks), seed) {
		return rel + "'s seed is not " + verifier + "'s signature over this code", ""
	}
	var targets []string
	for _, t := range j.Targets {
		targets = append(targets, t.key())
	}
	sample, err := hex.DecodeString(fields["sample"])
	if err != nil || !ed25519.Verify(pub, lockSampleMessage(lockAgents(ctx, root, s.head, x), targets, lockNames(j.Locks), j.Accepted), sample) {
		return rel + "'s spot-check signature does not verify", ""
	}
	var owners []string
	if s.ledger != nil {
		if ts, err := reviewTargets(ctx, s.ledger, x); err == nil {
			for _, t := range ts {
				owners = append(owners, t.owners...)
			}
		}
	}
	if role := s.commitRoles(ctx, x, owners)[verifier]; role != "" {
		return verifier + " is " + rolePhrase(role) + " of " + short(x, 12), ""
	}
	wf, err := lockWorkflow(j.Locks)
	if err != nil {
		return err.Error(), ""
	}
	if blob := newLockTrust(ctx, root, s.base, j.Parent).blobAt(ctx, root, j.Parent, wf); fields["workflow"] != wf || blob == "" || fields["workflow_blob"] != blob {
		return "the workflow " + wf + " " + rel + " names is not a person's version at " + short(j.Parent, 12), ""
	}
	sealedIn := strings.TrimSpace(firstLine(gitOutput(ctx, root, "log", "--diff-filter=A", "--format=%H", s.head, "--", rel)))
	if len(sealedIn) != 40 || !sealOnlyRecords(ctx, root, sealedIn, x) {
		return "the commit that added " + rel + " holds more than review records and the readiness gate", ""
	}
	return "", lockLinePrefix + strings.Join(words, "), ") + "), signed " + verifier + ")"
}

// lockAcceptedOrSeal reports whether c is a commit a lock accepts at HEAD, or the commit that sealed
// one: P9's "nothing came after the seal" lets both through (r2 M2).
func (s *signedRange) lockAcceptedOrSeal(ctx context.Context, c string) bool {
	if s.lockUnits == nil {
		s.lockUnits, s.lockSeals = map[string]bool{}, map[string]bool{}
		for _, r := range lockRecordsAt(ctx, s.root, s.head) {
			if !r.allHeld() || s.lockReason(ctx, r.commit, r.by) != "" {
				continue
			}
			s.lockUnits[r.commit] = true
			s.lockSeals[r.sealedIn] = true
		}
	}
	return s.lockUnits[c] || s.lockSeals[c]
}
