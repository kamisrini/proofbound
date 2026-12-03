package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kamisrini/proofbound/kernel/internal/store"

	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// TestAcceptanceSetting is CLI-INV-116: values, slices, read at the base and HEAD, the stricter wins,
// an agent's edit ignored, an invalid HEAD fails closed, an invalid base repaired by the PR.
func TestAcceptanceSetting(t *testing.T) {
	ctx := context.Background()
	for raw, want := range map[string]string{
		`{"default":"off"}`:                                    "",
		`{"default":"maybe"}`:                                  "default must be",
		`{"specs":{"001-x--us1":"required"}}`:                  "is not a change name",
		`{"specs":{"001-x":"sometimes"}}`:                      "must be off, optional or required",
		`{"default":"off","specs":{"001-x":"required"},"x":1}`: "expected shape",
	} {
		_, err := parseAcceptanceConfig([]byte(raw))
		if (want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v, want %q", raw, err, want)
		}
	}
	cfg, _ := parseAcceptanceConfig([]byte(`{"default":"optional","specs":{"001-x":"required"}}`))
	if cfg.level("001-x--us1") != accRequired || cfg.level("002-y") != accOptional {
		t.Fatalf("levels: %q %q", cfg.level("001-x--us1"), cfg.level("002-y"))
	}

	root := taskRepo(t)
	uiWrite(t, root, acceptanceConfigPath, `{"specs":{"001-x":"required"}}`+"\n")
	base := uiCommit(t, root, "owner", "require acceptance")
	if l, p := acceptanceLevel(ctx, root, base, base, "001-x"); l != accRequired || p != "" {
		t.Fatalf("at the base: %q %q", l, p)
	}
	// Lowered inside the range: the base's stricter value holds.
	uiWrite(t, root, acceptanceConfigPath, `{"specs":{"001-x":"off"}}`+"\n")
	low := uiCommit(t, root, "owner", "lower it in the PR")
	if l, _ := acceptanceLevel(ctx, root, base, low, "001-x"); l != accRequired {
		t.Fatalf("lowered in the range: %q, want required", l)
	}
	// An agent's version is ignored: the person's applies (`low` says off for 001-x).
	uiWrite(t, root, acceptanceConfigPath, `{"specs":{"001-x":"required"}}`+"\n")
	uiCommit(t, root, "Claude", "agent turns it on")
	if raw, found, skipped := personVersionAt(ctx, root, "HEAD", acceptanceConfigPath); !found || !skipped || !strings.Contains(string(raw), `"off"`) {
		t.Fatalf("person's version: %q %v %v", raw, found, skipped)
	}
	// Invalid at HEAD: fails closed. Invalid at the base, valid at HEAD: HEAD's value.
	uiWrite(t, root, acceptanceConfigPath, `{"default":"nope"}`+"\n")
	bad := uiCommit(t, root, "owner", "break it")
	if l, p := acceptanceLevel(ctx, root, base, bad, "001-x"); l != accRequired || !strings.Contains(p, "acceptance setting invalid") {
		t.Fatalf("invalid at HEAD: %q %q", l, p)
	}
	uiWrite(t, root, acceptanceConfigPath, `{"specs":{"001-x":"optional"}}`+"\n")
	fixed := uiCommit(t, root, "owner", "repair it")
	if l, p := acceptanceLevel(ctx, root, bad, fixed, "001-x"); l != accOptional || p != "" {
		t.Fatalf("invalid at the base, repaired: %q %q", l, p)
	}
}

// TestAcceptanceCommentsAndCauses is CLI-INV-118's comment rule and CLI-INV-87/88's words.
func TestAcceptanceCommentsAndCauses(t *testing.T) {
	if checkAccComment(accAccepted, "") != nil || checkAccComment(accNotWhatIMeant, "") == nil || checkAccComment(accCantTell, " ") == nil ||
		checkAccComment(accNotWhatIMeant, strings.Repeat("x", 301)) == nil || checkAccComment(accCantTell, "a\nb") == nil || checkAccComment("MAYBE", "x") == nil {
		t.Fatal("comment rules")
	}
	for reason, kind := range map[string]string{
		"acceptance missing: a spec owner signs it on the Acceptance page": causeAccWaiting,
		"not accepted: FR-002 Not what I meant: bids in cents":             causeAccNotMeant,
		"not accepted: FR-002 Can't tell: show me a demo":                  causeAccCantTell,
		"acceptance reverted in this range":                                causeAccProblem,
	} {
		cs := changeCauses(causeInput{State: checkBlocked, Reason: reason})
		if len(cs) != 1 || cs[0].Kind != kind || c1Label(cs) == "Review status unreadable" {
			t.Errorf("%q: %+v", reason, cs)
		}
	}
	step := nextStep("001-x", []stepCommit{{Commit: auditCommit{Commit: strings.Repeat("a", 40)}, State: checkBlocked, Causes: []blockCause{{Kind: causeAccWaiting}}, Label: "Waiting for the spec owner's acceptance"}},
		nil, []string{"Bob Owner"}, stepViewer{Name: pbwarranty.KeyName("Bob Owner"), Usable: true}, stepPeriod{Base: "b"})
	if step.Action != "Accept this" || !strings.Contains(step.Link, "/accept") {
		t.Fatalf("an owner's next step: %+v", step)
	}
	step = nextStep("001-x", []stepCommit{{Commit: auditCommit{Commit: strings.Repeat("a", 40)}, State: checkBlocked, Causes: []blockCause{{Kind: causeAccWaiting}}, Label: "Waiting for the spec owner's acceptance"}},
		nil, []string{"Bob Owner"}, stepViewer{Name: "alice", Usable: true}, stepPeriod{Base: "b"})
	if step.Action != "" || step.Words != "Waiting for the spec owner's acceptance" {
		t.Fatalf("another person's next step: %+v", step)
	}
}

// TestCitedAcceptance is CLI-INV-120's verify rule for a cited ACC record.
func TestCitedAcceptance(t *testing.T) {
	b := pbwarranty.Body{ChangeName: "001-x", Requirements: []connectorintent.Requirement{{RequirementID: "BR-x", DeclaredOwner: "Bob Owner"}},
		ChangeIntent: connectorintent.ChangeIntent{Targets: []connectorintent.Reference{{RecordID: "BR-x", ArtifactSHA256: "s1", ObligationIDs: []string{"O-FR-001"}}}}}
	rec := func(by, change, decision, sha string) []byte {
		ds := `[{"requirement_id":"BR-x","requirement_sha256":"` + sha + `","obligation_id":"O-FR-001","decision":"` + decision + `","comment":""}]`
		return []byte(`{"by":"` + by + `","change":"` + change + `","decisions":` + quoteJSON(ds) + `}`)
	}
	if why := citedAcceptanceProblem(rec("bob-owner", "001-x", accAccepted, "s1"), b); why != "" {
		t.Fatalf("a good acceptance: %q", why)
	}
	for _, c := range []struct {
		data []byte
		want string
	}{
		{rec("alice", "001-x", accAccepted, "s1"), "not by a spec owner"},
		{rec("bob-owner", "002-y", accAccepted, "s1"), "another change"},
		{rec("bob-owner", "001-x", accCantTell, "s1"), "does not accept FR-001"},
		{rec("bob-owner", "001-x", accAccepted, "s2"), "does not accept FR-001"},
	} {
		if why := citedAcceptanceProblem(c.data, b); !strings.Contains(why, c.want) {
			t.Errorf("%s: %q, want %q", c.data, why, c.want)
		}
	}
}

func quoteJSON(s string) string {
	b, _ := canonicalJSON(s)
	return string(b)
}

// TestNewestOfTheChange is CLI-INV-118's N: every other claiming commit is its ancestor; two merged
// branches have none.
func TestNewestOfTheChange(t *testing.T) {
	ctx := context.Background()
	root, _ := ffRepo(t)
	uiWrite(t, root, "src/cart/a.go", "1\n")
	a := uiCommit(t, root, "owner", claim("A", "cart"))
	uiWrite(t, root, "src/cart/a.go", "2\n")
	b := uiCommit(t, root, "owner", claim("B", "cart"))
	lines := []checkLine{{commit: a}, {commit: b}}
	if n := newestOf(ctx, root, lines, []int{0, 1}); n != b {
		t.Fatalf("linear: %q, want B", n)
	}
	uiGit(t, root, "checkout", "-q", "-b", "side", a)
	uiWrite(t, root, "src/cart/s.go", "s\n")
	s := uiCommit(t, root, "owner", claim("S", "cart"))
	lines = []checkLine{{commit: a}, {commit: b}, {commit: s}}
	if n := newestOf(ctx, root, lines, []int{0, 1, 2}); n != "" {
		t.Fatalf("two branches: %q, want none", n)
	}
}

// accSign writes and commits an ACC record for n signed by name's key (the Acceptance page's write).
func accSign(t *testing.T, f *ffFixture, ledger *store.Store, n, change, by string, decide func(accTarget) (string, string)) string {
	t.Helper()
	ctx := context.Background()
	targets, intentSHA, err := acceptanceTargets(ctx, ledger, n)
	if err != nil || len(targets) == 0 {
		t.Fatalf("targets of %s: %v %v", n[:12], targets, err)
	}
	var ds []accDecision
	for _, tg := range targets {
		d, c := decide(tg)
		ds = append(ds, accDecision{RequirementID: tg.RequirementID, RequirementSHA256: tg.RequirementSHA, ObligationID: tg.ObligationID, Decision: d, Comment: c})
	}
	data, err := accRecordBytes(n, change, intentSHA, by, ds, f.keys[by], "2026-12-02T12:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	fixtureWrite(t, f.root, accRecordPath(n), data)
	return ffCommit(t, f.root, by, "acceptance "+n[:12])
}

// TestAcceptanceEndToEnd is CLI-INV-118..120 with a ledger: a required change is BLOCKED until its
// spec owner accepts it; Not what I meant blocks with the comment; a revert of the earlier acceptance
// blocks; a non-owner's acceptance does not count; export cites the acceptance and verify names the
// acceptor.
func TestAcceptanceEndToEnd(t *testing.T) {
	ctx := context.Background()
	f, _ := ffSmall(t)
	r := f.root
	f.newKey(t, "project-owner")
	fixtureWrite(t, r, pbwarranty.KeysDir+"/project-owner.pub", []byte(f.pub("project-owner")))
	fixtureWrite(t, r, acceptanceConfigPath, []byte(`{"specs":{"001-export":"required"}}`+"\n"))
	base := ffCommit(t, r, "owner-a", "require acceptance; declare the owner's key")
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\nA\n"))
	a := ffCommit(t, r, "owner-a", "A\n\nIntent: sdd:001-export")
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, r, ledger)
	// The Acceptance page's status lines from the ledger (CLI-INV-124, code review MED-1).
	accPage := func() acceptPage {
		t.Helper()
		syncFixture(t, r, ledger)
		p, err := (&uiServer{root: r}).acceptDataWith(ctx, ledger, uiView{Report: auditReport{Base: base}}, "001-export")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := accPage(); p.Review != "The technical review is separate and still needed." || !strings.HasPrefix(p.Tests, "This project declares no tests") {
		t.Fatalf("before the review: %q / %q", p.Review, p.Tests)
	}
	if out, err := ffDraft(t, r, ledger, a, "", ffDecide("alice", "SATISFIED", "accept")); err != nil {
		t.Fatalf("draft: %v\n%s", err, out)
	}
	if out, err := f.ffSeal(t, ledger, a, "alice"); err != nil {
		t.Fatalf("seal: %v\n%s", err, out)
	}
	ffCommit(t, r, "alice", "review A")
	if p := accPage(); p.Review != "The technical review is done: a reviewer signed every promise below as Kept." || !strings.HasPrefix(p.Tests, "This project declares no tests") {
		t.Fatalf("after alice's counted review: %q / %q", p.Review, p.Tests)
	}
	check := func(want string) {
		t.Helper()
		syncFixture(t, r, ledger)
		var out bytes.Buffer
		_ = checkRange(ctx, r, ledger, base, false, false, &out)
		if !strings.Contains(out.String(), want) {
			t.Fatalf("check, want %q:\n%s", want, out.String())
		}
	}
	check("acceptance missing: a spec owner signs it on the Acceptance page")

	all := func(d string) func(accTarget) (string, string) {
		return func(accTarget) (string, string) {
			if d == accAccepted {
				return d, ""
			}
			return d, "amounts in cents"
		}
	}
	accSign(t, f, ledger, a, "001-export", "alice", all(accAccepted))
	check("acceptance not by a spec owner")
	accepted := accSign(t, f, ledger, a, "001-export", "project-owner", all(accAccepted))
	check(ffLine(a, "sdd:001-export", checkPass))

	// Export cites the acceptance; verify from the repository names the acceptor.
	t.Setenv("PROOFBOUND_KEY", f.keyPaths["owner-a"])
	wfile := filepath.Join(t.TempDir(), "w.json")
	var w bytes.Buffer
	if err := warrantyExport(ctx, r, ledger, a, wfile, base, &w); err != nil {
		t.Fatalf("export: %v\n%s", err, w.String())
	}
	var v bytes.Buffer
	if code := warrantyVerify(ctx, wfile, r, "", &v); code != 0 || !strings.Contains(v.String(), "accepted_by=project-owner") {
		t.Fatalf("verify (%d): %s", code, v.String())
	}
	// The release bundle says who accepted it too (R2-F21): its line, index.json and VERIFY.md.
	bdir := filepath.Join(t.TempDir(), "release")
	var bb bytes.Buffer
	if err := warrantyBundle(ctx, r, ledger, base, bdir, &bb); err != nil {
		t.Fatalf("bundle: %v\n%s", err, bb.String())
	}
	idx, _ := os.ReadFile(filepath.Join(bdir, "index.json"))
	page, _ := os.ReadFile(filepath.Join(bdir, "VERIFY.md"))
	if !strings.Contains(bb.String(), " VALID reviewers=") || !strings.Contains(bb.String(), " accepted_by=project-owner") ||
		!strings.Contains(string(idx), `"accepted_by":"project-owner"`) || !strings.Contains(string(page), "| Accepted by |") || !strings.Contains(string(page), "| project-owner |") {
		t.Fatalf("the bundle does not name the acceptor (R2-F21):\n%s\n%s\n%s", bb.String(), idx, page)
	}

	accSign(t, f, ledger, a, "001-export", "project-owner", all(accNotWhatIMeant))
	check("not accepted: FR-001 Not what I meant: amounts in cents")
	var x bytes.Buffer
	if err := warrantyExport(ctx, r, ledger, a, filepath.Join(t.TempDir(), "w2.json"), base, &x); err == nil || !strings.Contains(err.Error(), "Not what I meant") {
		t.Fatalf("export of a change not accepted: %v", err)
	}
	// Restoring the earlier, accepted record is a revert.
	ffGit(t, r, "owner-a", "checkout", accepted, "--", accRecordPath(a))
	ffCommit(t, r, "owner-a", "restore the old acceptance")
	check("acceptance reverted in this range")
	ffGit(t, r, "owner-a", "rm", "-q", accRecordPath(a))
	ffCommit(t, r, "owner-a", "delete the acceptance")
	check("acceptance deleted in this range")
}

// TestAcceptanceOwnerAndBase is code review H1 and H2: a profile edited to another owner and restored
// inside the range binds a revision whose owner is not the base's, so that owner's acceptance does not
// count; acceptance applies with a base given by name; the owner who wrote a commit cannot accept it;
// `optional` never blocks.
func TestAcceptanceOwnerAndBase(t *testing.T) {
	ctx := context.Background()
	f, _ := ffSmall(t)
	r := f.root
	for _, name := range []string{"project-owner", "mallory"} {
		f.newKey(t, name)
		fixtureWrite(t, r, pbwarranty.KeysDir+"/"+name+".pub", []byte(f.pub(name)))
	}
	fixtureWrite(t, r, acceptanceConfigPath, []byte(`{"specs":{"001-export":"required"}}`+"\n"))
	base := ffCommit(t, r, "owner-a", "require acceptance; declare keys")
	ffGit(t, r, "owner-a", "tag", "accbase", base)
	profile := ffGit(t, r, "owner-a", "show", "HEAD:.proofbound/sdd-profile.json")
	fixtureWrite(t, r, ".proofbound/sdd-profile.json", []byte(strings.ReplaceAll(profile, `"project-owner"`, `"mallory"`)+"\n"))
	ffCommit(t, r, "owner-a", "owner is mallory for a moment")
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\nB\n"))
	b := ffCommit(t, r, "owner-a", "B\n\nIntent: sdd:001-export")
	fixtureWrite(t, r, ".proofbound/sdd-profile.json", []byte(profile+"\n"))
	restored := ffCommit(t, r, "owner-a", "owner restored")
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, r, ledger)
	if out, err := ffDraft(t, r, ledger, b, "", ffDecide("alice", "SATISFIED", "accept")); err != nil {
		t.Fatalf("draft: %v\n%s", err, out)
	}
	if out, err := f.ffSeal(t, ledger, b, "alice"); err != nil {
		t.Fatalf("seal: %v\n%s", err, out)
	}
	ffCommit(t, r, "alice", "review B")
	accSign(t, f, ledger, b, "001-export", "mallory", func(accTarget) (string, string) { return accAccepted, "" })
	syncFixture(t, r, ledger)
	lines, err := classifiedRange(ctx, r, ledger, base)
	if err != nil {
		t.Fatal(err)
	}
	// By name, never failing open (H2).
	if err := applyAcceptance(ctx, r, ledger, "accbase", lines); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].state != checkBlocked || lines[0].reason != "acceptance owner changed in this range" {
		t.Fatalf("mallory's acceptance of a revision she owned only inside the range: %+v", lines)
	}

	// The owner who wrote a commit of the change cannot accept it.
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\nB\nC\n"))
	c := ffCommit(t, r, "project-owner", "C\n\nIntent: sdd:001-export")
	syncFixture(t, r, ledger)
	if out, err := ffDraft(t, r, ledger, c, "", ffDecide("alice", "SATISFIED", "accept")); err != nil {
		t.Fatalf("draft C: %v\n%s", err, out)
	}
	if out, err := f.ffSeal(t, ledger, c, "alice"); err != nil {
		t.Fatalf("seal C: %v\n%s", err, out)
	}
	ffCommit(t, r, "alice", "review C")
	accSign(t, f, ledger, c, "001-export", "project-owner", func(accTarget) (string, string) { return accAccepted, "" })
	syncFixture(t, r, ledger)
	// Judged from after the owner was restored: the owner is the same at its base and HEAD, and
	// project-owner wrote C.
	lines, err = classifiedRange(ctx, r, ledger, restored)
	if err != nil {
		t.Fatal(err)
	}
	if err := applyAcceptance(ctx, r, ledger, restored, lines); err != nil {
		t.Fatal(err)
	}
	var cl *checkLine
	for i := range lines {
		if lines[i].commit == c {
			cl = &lines[i]
		}
	}
	if cl == nil || cl.state != checkBlocked || !strings.HasPrefix(cl.reason, "acceptance not independent: project-owner is the author") {
		t.Fatalf("the owner who wrote C accepted it: %+v", lines)
	}
}
