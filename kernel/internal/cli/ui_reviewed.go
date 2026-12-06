package cli

import (
	"context"
	"crypto/ed25519"
	"sort"
	"strings"

	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// A reviewed commit can be opened (docs/plans/ui-functional-spec.md 1f, CLI-INV-91): read-only, from
// the records committed at HEAD, never a local draft.

// ovStatus is an obligation verdict's status, "" when it does not parse.
func ovStatus(path string, data []byte) string {
	v, err := connectorreviews.ParseObligationVerdict(path, data)
	if err != nil {
		return ""
	}
	return v.Status
}

type reviewedOutcome struct {
	ID        string `json:"id"`
	Statement string `json:"statement"`
	Outcome   string `json:"outcome"`
	Finding   string `json:"finding,omitempty"`
}

// reviewedFile is one review file at HEAD with who sealed it and whether its signature verifies.
type reviewedFile struct {
	Path      string            `json:"path"`
	Kind      string            `json:"kind"` // verdict, requirement review, area, tests, provenance, agent, fix forward
	By        string            `json:"by"`
	Status    string            `json:"status,omitempty"`
	Signature string            `json:"signature"`
	Verified  bool              `json:"verified"`
	Outcomes  []reviewedOutcome `json:"outcomes,omitempty"`
}

// reviewedView is the read-only view of a reviewed claiming commit.
type reviewedView struct {
	Commit  auditCommit    `json:"commit"`
	Status  string         `json:"status"`
	State   string         `json:"state"`
	Files   []reviewedFile `json:"files"`
	Area    []areaDecision `json:"area"`
	AreaBy  string         `json:"area_by,omitempty"`
	Tests   *testsResult   `json:"tests,omitempty"`
	TestsBy string         `json:"tests_by,omitempty"`
	Lines   []diffLine     `json:"-"`
	Past    []string       `json:"flagged_past_cut,omitempty"`
}

// fileSignature checks a review file's .sig at HEAD against the key HEAD declares for its reviewer.
func fileSignature(ctx context.Context, root, path string, data []byte, reviewer string, keys map[string]ed25519.PublicKey) (string, bool) {
	return fileSignatureAt(ctx, root, "HEAD", path, data, reviewer, keys)
}

// fileSignatureAt is fileSignature at another revision (CLI-INV-136: the view's head).
func fileSignatureAt(ctx context.Context, root, rev, path string, data []byte, reviewer string, keys map[string]ed25519.PublicKey) (string, bool) {
	sig, err := gitBytes(ctx, root, "show", rev+":"+path+".sig")
	if err != nil {
		return "not signed", false
	}
	pub, err := pbwarranty.CheckArtifactSig(data, sig)
	if err != nil {
		return "the signature does not verify", false
	}
	if k := keys[pbwarranty.KeyName(reviewer)]; k == nil || !k.Equal(pub) {
		return "signed, but not by the key this repository declares for " + printableUnit(reviewer), false
	}
	return "verifies against " + printableUnit(reviewer) + "'s declared key", true
}

// recordSignature checks a signed JSON record (the signature is inside it) against HEAD's keys.
func recordSignature(data []byte, keys map[string]ed25519.PublicKey) (map[string]string, string, bool) {
	schema := recordSchema(data)
	if schema == "" {
		return nil, "unreadable", false
	}
	fields, err := verifyRecord(data, schema, keys)
	if err != nil {
		return nil, "does not verify: " + printableUnit(err.Error()), false
	}
	return fields, "verifies against " + printableUnit(fields["by"]) + "'s declared key", true
}

// buildReviewed reads the review of sha from HEAD's records. statements maps an obligation id to its
// words. It is (nil, nil) when HEAD holds no obligation verdict of sha.
func buildReviewed(ctx context.Context, root string, rep auditReport, c auditCommit, state string, statements map[string]string) (*reviewedView, error) {
	sha := c.Commit
	keys := declaredKeys(ctx, root, "HEAD")
	view := &reviewedView{Commit: c, State: state, Files: []reviewedFile{}, Area: []areaDecision{}}
	short12 := sha[:12]
	paths := strings.Split(strings.TrimSpace(gitOutput(ctx, root, "ls-tree", "--name-only", "HEAD", "--", verdictsDir)), "\n")
	sort.Strings(paths)
	for _, p := range paths {
		base := strings.TrimPrefix(p, verdictsDir)
		switch {
		case strings.HasPrefix(base, "OV-"+short12+"-") && strings.HasSuffix(base, ".md"):
			data, err := gitBytes(ctx, root, "show", "HEAD:"+p)
			if err != nil {
				continue
			}
			v, err := connectorreviews.ParseObligationVerdict(p, data)
			if err != nil || v.ReviewedCommit != sha {
				continue
			}
			f := reviewedFile{Path: p, Kind: "verdict", By: printableUnit(v.DeclaredReviewer), Status: v.Status}
			f.Signature, f.Verified = fileSignature(ctx, root, p, data, v.DeclaredReviewer, keys)
			// The reviewer's reasons, only from a verdict whose signature holds (CLI-INV-136).
			why := map[string]string{}
			if f.Verified {
				why = verdictWhy(data, v)
			}
			for _, o := range v.Obligations {
				f.Outcomes = append(f.Outcomes, reviewedOutcome{ID: o.ObligationID, Statement: printableUnit(statements[o.ObligationID]), Outcome: o.Outcome, Finding: printableUnit(why[whyKey(o.RequirementID, o.ArtifactSHA256, o.ObligationID)])})
			}
			if view.Status != "NEEDS_WORK" {
				view.Status = v.Status
			}
			view.Files = append(view.Files, f)
		case strings.HasPrefix(base, "RR-"+short12+"-") && strings.HasSuffix(base, ".md"):
			data, err := gitBytes(ctx, root, "show", "HEAD:"+p)
			if err != nil {
				continue
			}
			r, err := connectorreviews.ParseRequirementReview(p, data)
			if err != nil {
				continue
			}
			f := reviewedFile{Path: p, Kind: "requirement review", By: printableUnit(r.DeclaredReviewer)}
			f.Signature, f.Verified = fileSignature(ctx, root, p, data, r.DeclaredReviewer, keys)
			for _, o := range r.Outcomes {
				f.Outcomes = append(f.Outcomes, reviewedOutcome{ID: o.ObligationID, Statement: printableUnit(statements[o.ObligationID]), Outcome: o.Outcome, Finding: printableUnit(o.Finding)})
			}
			view.Files = append(view.Files, f)
		case base == "AREA-"+short12+".json", base == "TESTS-"+short12+".json", base == "PROV-"+short12+".json", base == "AGENT-"+short12+".json", base == "FIXFWD-"+short12+".json":
			data, err := gitBytes(ctx, root, "show", "HEAD:"+p)
			if err != nil {
				continue
			}
			kind := map[string]string{"AREA": "lines outside the area", "TESTS": "tests", "PROV": "who wrote each line", "AGENT": "agent reviewer's answer", "FIXFWD": "review of the whole change"}[strings.SplitN(base, "-", 2)[0]]
			fields, sig, ok := recordSignature(data, keys)
			f := reviewedFile{Path: p, Kind: kind, By: printableUnit(fields["by"]), Signature: sig, Verified: ok}
			if ok && fields["commit"] != sha {
				f.Signature, f.Verified = "judges another commit", false
			}
			view.Files = append(view.Files, f)
		}
	}
	if view.Status == "" {
		return nil, nil
	}
	flags := lineFlags{}
	if fields, decisions, err := readAreaRecordFields(ctx, root, sha); err == nil {
		view.Area, view.AreaBy = decisions, printableUnit(fields["by"])
		for _, d := range decisions {
			flags.add(d.Path, d.Lines, flagArea+": "+decidedWord(d.Decision))
		}
	}
	if fields, hunks, err := readTestsRecord(ctx, root, sha); err == nil {
		view.Tests = &testsResult{Declared: true, Run: fields["run"], Baseline: fields["baseline"], Whole: fields["whole"], Hunks: hunks}
		view.TestsBy = printableUnit(fields["by"])
		for _, h := range hunks {
			if h.Result != testsCaught {
				flags.add(h.Path, h.Lines, flagTests+": "+decidedWord(h.Decision))
			}
		}
	}
	view.Lines, view.Past = benchDiffUnit(ctx, root, rep.unitFor(ctx, root, sha), flags)
	return view, nil
}

// decidedWord is a sealed decision in a word.
func decidedWord(d string) string {
	switch d {
	case "accept":
		return "accepted"
	case "reject":
		return "rejected"
	}
	return "undecided"
}
