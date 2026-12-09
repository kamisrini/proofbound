package cli

import (
	"context"
	"crypto/ed25519"
	"strings"
	"testing"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// P11 code-round tests (review H1, M1, M2, M4, M5): records written by hand, past every write-time
// refusal of `record`, so each test proves the COUNTING rule, not the command's.

// hand signs fields as signer, writes the record under its digest name, and commits it as ident.
func (f *prodFix) hand(signer, ident string, fields map[string]any) string {
	f.t.Helper()
	key := f.keys[signer]
	fields["by"], fields["key"], fields["nonce"] = signer, pbwarranty.Fingerprint(key.Public().(ed25519.PublicKey)), prodNonce()
	if _, ok := fields["reason"]; !ok {
		fields["reason"] = "by hand"
	}
	data, err := signRecord(fields, key)
	if err != nil {
		f.t.Fatal(err)
	}
	name := prodPrefixRE[fields["schema"].(string)] + "-" + prodBodyDigest12(data)
	uiWrite(f.t, f.root, prodDir+name+".json", string(data))
	uiGit(f.t, f.root, "add", "-f", "--", prodDir+name+".json")
	f.commit(ident, "", "hand record "+name)
	return name
}

func (f *prodFix) handAttribution(signer, ident string, o *prodOutcome, to string) string {
	return f.hand(signer, ident, map[string]any{"schema": prodAttributionSchema, "outcome": o.Digest, "to": to, "promises": jsonList(nil), "outside_range": "false"})
}

func (f *prodFix) handWithdrawal(signer, ident string, a *prodAttribution) string {
	return f.hand(signer, ident, map[string]any{"schema": prodWithdrawalSchema, "target": a.Digest})
}

// personChange is a person's commit (alice) claiming change, editing app/<file>.
func (f *prodFix) personChange(ident, change, file string) string {
	f.t.Helper()
	f.n++
	appendFile(f.t, f.root, "app/"+file, "person line\n")
	return f.commit(ident, "", "person work\n\nIntent: sdd:"+change)
}

func (r *prodReport) attribution(name string) *prodAttribution {
	for _, a := range r.Attributions {
		if a.Name == name {
			return a
		}
	}
	return nil
}

// TestCountingLaw9 (review M5, CLI-INV-170): a role holder's hand-written attribution, dismissal or
// withdrawal never counts, whatever the command would have refused. Calibration: carol's (a
// non-role holder) attribution counts (positive control), so the fixture can tell counted from not.
func TestCountingLaw9(t *testing.T) {
	f := newProdFix(t, prodPolicyJSON(false))
	_, b, oc := f.shipped()
	o := f.prod().outcome(t, oc)
	// bob reviewed b: his dismissal of b does not clear it.
	f.hand("bob", lanePersonB, map[string]any{"schema": prodDismissalSchema, "outcome": o.Digest, "suspect": b, "all": "false"})
	if s := suspectStatus(f.prod().outcome(t, oc), b); s != "open" {
		t.Fatalf("a reviewer's hand-written dismissal cleared its own change: %s", s)
	}
	// carol (no role) attributes: counts. bob's withdrawal of it does not.
	at := f.handAttribution("carol", lanePersonA, o, b)
	rep := f.prod()
	if rep.attribution(at) == nil {
		t.Fatalf("positive control: carol's attribution does not count: %+v ignored %+v", rep.Attributions, rep.Ignored)
	}
	f.handWithdrawal("bob", lanePersonB, rep.attribution(at))
	if f.prod().attribution(at) == nil {
		t.Fatal("a reviewer's hand-written withdrawal killed the attribution on its own change")
	}
	// alice authors a change and attributes the failure on it herself: ignored.
	p := f.personChange(lanePersonA, "pay", "pay.go")
	f.keep(p)
	oc2 := f.failed(p)
	o2 := f.prod().outcome(t, oc2)
	at2 := f.handAttribution("alice", lanePersonA, o2, p)
	if f.prod().attribution(at2) != nil {
		t.Fatal("the maker's hand-written attribution of its own commit counts")
	}
}

// TestSpecOwnersCounted (review M1): with the spec owners known (any surface holding the ledger), a
// spec owner's hand-written withdrawal does not count; without them (git alone) it does.
func TestSpecOwnersCounted(t *testing.T) {
	f := newProdFix(t, prodPolicyJSON(false))
	_, b, oc := f.shipped()
	at := f.handAttribution("carol", lanePersonA, f.prod().outcome(t, oc), b)
	f.handWithdrawal("alice", lanePersonA, f.prod().attribution(at))
	head := uiGit(t, f.root, "rev-parse", "HEAD")
	if computeProductionAt(context.Background(), f.root, head, nil).attribution(at) != nil {
		t.Fatal("control: without owners, alice's withdrawal should count")
	}
	owners := ownersOf(func(c string) []string {
		if c == b {
			return []string{"alice"}
		}
		return nil
	})
	ctx := context.WithValue(context.Background(), prodOwnersKey{}, owners)
	rep := computeProduction(ctx, f.root, head, nil)
	if rep.attribution(at) == nil {
		t.Fatal("a spec owner's withdrawal counted on a surface that knows the owners")
	}
	if why := rep.blockReason(b); !strings.HasPrefix(why, prodReasonPrefix) {
		t.Fatalf("check with the owners known: %q", why)
	}
}

// TestAutoAttribution (§4.3, review M2): an ops- outcome's --blame attributes only when the policy
// says auto_attribute; a person's attributes unless they hold a role anywhere in G..L^1, including
// work landed after D.
func TestAutoAttribution(t *testing.T) {
	for _, auto := range []bool{false, true} {
		f := newProdFix(t, prodPolicyJSON(auto))
		a := f.change("pay", "pay.go")
		f.keep(a)
		f.deployed(a)
		b := f.change("pay", "pay.go")
		f.keep(b)
		oc := f.failed(b, "--blame", b)
		if got := len(f.prod().liveOn(b)) == 1; got != auto {
			t.Errorf("auto_attribute %v: attributed %v", auto, got)
		}
		_ = oc
	}
	run := func(who, ident string, workAfterD bool) bool {
		f := newProdFix(t, prodPolicyJSON(false))
		a := f.change("pay", "pay.go")
		f.keep(a)
		f.deployed(a)
		b := f.change("pay", "pay.go")
		f.keep(b)
		if workAfterD {
			f.personChange(ident, "other", "other.go")
		}
		f.mustRecord(who, ident, "outcome", "--kind", "incident", "--env", "production", "--deployed", b, "--blame", b, "--reason", "pages")
		return len(f.prod().liveOn(b)) == 1
	}
	if !run("carol", "carol <carol@example.com>", false) {
		t.Error("positive control: an independent person's --blame does not attribute")
	}
	if run("carol", "carol <carol@example.com>", true) {
		t.Error("a person who authored work after D (in G..L^1) auto-attributed")
	}
}

// TestPersonBaseOwnCommit (review M4): a person's deploy record naming their own commit never becomes
// the base that drops it from the next failure's range.
func TestPersonBaseOwnCommit(t *testing.T) {
	f := newProdFix(t, prodPolicyJSON(false))
	g0 := f.change("pay", "pay.go")
	f.keep(g0)
	f.deployed(g0)
	p := f.personChange(lanePersonA, "pay", "pay.go")
	f.keep(p)
	// alice signs it; the bot commits it, so alice holds no role in p..b and only G itself is hers.
	f.mustRecord("alice", prodDeployer, "outcome", "--kind", "deployed", "--env", "production", "--deployed", p)
	b := f.change("pay", "pay.go")
	f.keep(b)
	oc := f.failed(b)
	rep := f.prod()
	o := rep.outcome(t, oc)
	if o.Base == p || suspectStatus(o, p) != "open" {
		t.Fatalf("alice's own deploy record dropped her commit from the range: base %s suspects %+v", o.Base, o.Suspects)
	}
	if o.Base != g0 {
		t.Fatalf("the base is the ops- deploy before: %s, want %s", o.Base, g0)
	}
}

// TestProductionExport (review H1, §4.5): warranty export refuses with check's reason, read at X: a
// point before the attribution landed warrants; at or after it, it refuses.
func TestProductionExport(t *testing.T) {
	f := newProdFix(t, prodPolicyJSON(false))
	_, b, oc := f.shipped()
	before := uiGit(t, f.root, "rev-parse", "HEAD")
	f.mustRecord("carol", lanePersonA, "attribution", oc, "--to", b, "--reason", "B broke it")
	ctx := context.Background()
	if why := productionExportReason(ctx, f.root, b); why != "" {
		t.Fatalf("at b itself the attribution has not landed: %q", why)
	}
	rep := computeProduction(ctx, f.root, "HEAD", nil)
	if why := rep.blockReason(b); !strings.HasPrefix(why, prodReasonPrefix) {
		t.Fatalf("at HEAD: %q", why)
	}
	if why := computeProduction(ctx, f.root, before, nil).blockReason(b); why != "" {
		t.Fatalf("before the attribution: %q", why)
	}
}

// TestLaneAtBase (§5, r2 M7): an open suspect at check's base pauses the agent's lane there.
func TestLaneAtBase(t *testing.T) {
	f := newProdFix(t, prodPolicyJSON(false))
	before := uiGit(t, f.root, "rev-parse", "HEAD")
	f.shipped()
	ctx := context.Background()
	if why := productionAtBase(ctx, f.root, before, []string{"ag-claude"}); why != "" {
		t.Fatalf("before any failure: %q", why)
	}
	if why := productionAtBase(ctx, f.root, "HEAD", []string{"ag-claude"}); !strings.Contains(why, "paused") {
		t.Fatalf("an open suspect at the base: %q", why)
	}
}

// TestMisnamedRecord (§2): a valid record under a name that is not its digest's is ignored.
func TestMisnamedRecord(t *testing.T) {
	f := newProdFix(t, prodPolicyJSON(false))
	_, b, oc := f.shipped()
	// A fresh, valid attribution by carol, written under a name that is not its digest's.
	key := f.keys["carol"]
	data, err := signRecord(map[string]any{"schema": prodAttributionSchema, "outcome": f.prod().outcome(t, oc).Digest, "to": b, "promises": jsonList(nil), "outside_range": "false", "by": "carol", "key": pbwarranty.Fingerprint(key.Public().(ed25519.PublicKey)), "nonce": prodNonce(), "reason": "B broke it"}, key)
	if err != nil {
		t.Fatal(err)
	}
	uiWrite(t, f.root, prodDir+"AT-000000000000.json", string(data))
	uiGit(t, f.root, "add", "-f", "--", prodDir+"AT-000000000000.json")
	f.commit(lanePersonA, "", "a record under another name")
	rep := f.prod()
	if len(rep.liveOn(b)) != 0 {
		t.Fatalf("a misnamed copy revived the attribution: %+v", rep.Attributions)
	}
	found := false
	for _, r := range rep.Ignored {
		found = found || strings.Contains(r.Path, "AT-000000000000")
	}
	if !found {
		t.Fatalf("the misnamed copy is not listed as ignored: %+v", rep.Ignored)
	}
}

// TestNoPolicyHandRecord (review M5: TestOutcomePolicy's no-policy case committed nothing): a
// record committed by hand with no person's policy is never counted, and nothing applies.
func TestNoPolicyHandRecord(t *testing.T) {
	f := newProdFix(t, "")
	a := f.change("pay", "pay.go")
	f.keep(a)
	f.hand("ops-deploy", prodDeployer, map[string]any{"schema": prodOutcomeSchema, "kind": prodDeployFailed, "environment": "production", "deployed": a, "blame": a, "promises": jsonList(nil), "source": ""})
	if rep := f.prod(); rep.Active || len(rep.Outcomes) != 0 || f.checked(a).state != checkPass {
		t.Fatalf("a hand record with no policy applied: %+v", rep)
	}
}

// TestDeployerFlag (review M3, §7 r2 H2): an ops- key names who deployed, judged against the person's
// policy; an agent's edit of the checked-out policy adding itself changes nothing.
func TestDeployerFlag(t *testing.T) {
	f := newProdFix(t, prodPolicyJSON(false))
	a := f.change("pay", "pay.go")
	base := []string{"outcome", "--kind", "deployed", "--env", "production", "--deployed", a}
	if _, err := f.record("ops-deploy", prodDeployer, base...); err == nil || !strings.Contains(err.Error(), "--deployer") {
		t.Fatalf("an ops- outcome without --deployer: %v", err)
	}
	uiWrite(t, f.root, prodPolicyPath, strings.Replace(prodPolicyJSON(false), `["release-bot[bot]"]`, `["release-bot[bot]","agent-bot"]`, 1))
	f.commit(laneClaude, "ag-claude", "add myself as a deployer")
	if _, err := f.record("ops-deploy", prodDeployer, append(base, "--deployer", "agent-bot")...); err == nil || !strings.Contains(err.Error(), "not in the person's") {
		t.Fatalf("a deployer an agent added: %v", err)
	}
	f.mustRecord("ops-deploy", prodDeployer, append(base, "--deployer", "release-bot[bot]")...)
	// A person needs no --deployer: they are the witness.
	f.mustRecord("carol", lanePersonA, "outcome", "--kind", "incident", "--env", "production", "--deployed", a, "--reason", "pages")
}
