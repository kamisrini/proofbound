package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// P11 contract tests (docs/plans/p11-production-truth-spec.md §11), on git-only fixtures: real
// SSH-signed agent commits, signed verdicts, and records written by the real `record` commands as
// each signer. Every one runs without the integration tag, so `make check` runs it.

const prodDeployer = "release-bot <bot@example.com>"

// prodPolicyJSON is a valid policy for production, with auto_attribute as given.
func prodPolicyJSON(auto bool) string {
	return fmt.Sprintf(`{"schema":"proofbound.outcomes.v1","environments":["production"],"auto_attribute":%v,"deployers":["release-bot[bot]"]}`+"\n", auto)
}

type prodFix struct {
	*laneFix
	keyFile map[string]string
}

// newProdFix is a lane fixture (ag-claude earns after 2) plus an ops- key, a key file for every
// declared key, and the outcome policy committed by a person.
func newProdFix(t *testing.T, policy string) *prodFix {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	f := &prodFix{laneFix: newLaneFix(t, lanePolicy(2, 0)), keyFile: map[string]string{}}
	ops := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{99}, 32))
	f.keys["ops-deploy"] = ops
	uiWrite(t, f.root, pbwarranty.KeysDir+"/ops-deploy.pub", pbwarranty.PubLine(ops.Public().(ed25519.PublicKey)))
	dir := t.TempDir()
	for name, k := range f.keys {
		p := filepath.Join(dir, name+"-key")
		if err := os.WriteFile(p, []byte(hex.EncodeToString(k.Seed())+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		f.keyFile[name] = p
	}
	if policy != "" {
		uiWrite(t, f.root, prodPolicyPath, policy)
	}
	f.commit(lanePersonA, "", "production policy")
	return f
}

// change is an agent commit by Claude, signed by ag-claude, claiming change, editing app/<file>.
func (f *prodFix) change(change, file string) string {
	f.t.Helper()
	f.n++
	appendFile(f.t, f.root, "app/"+file, fmt.Sprintf("line %d\n", f.n))
	return f.commit(laneClaude, "ag-claude", fmt.Sprintf("work %d\n\nIntent: sdd:%s", f.n, change))
}

// record runs `record` as signer and commits the record as ident; it returns the record's name.
func (f *prodFix) record(signer, ident string, args ...string) (string, error) {
	f.t.Helper()
	a, ok := parseRecord(append([]string{"record"}, args...))
	if !ok {
		f.t.Fatalf("record %v does not parse", args)
	}
	f.t.Setenv("PROOFBOUND_KEY", f.keyFile[signer])
	var out bytes.Buffer
	if err := recordWrite(context.Background(), f.root, a, nil, &out); err != nil {
		return "", err
	}
	f.commit(ident, "", "record "+a.kind)
	line := strings.SplitN(out.String(), "\n", 2)[0]
	rel, _, _ := strings.Cut(strings.TrimPrefix(line, "wrote "), ":")
	return strings.TrimSuffix(strings.TrimPrefix(rel, prodDir), ".json"), nil
}

func (f *prodFix) mustRecord(signer, ident string, args ...string) string {
	f.t.Helper()
	name, err := f.record(signer, ident, args...)
	if err != nil {
		f.t.Fatalf("record %v as %s: %v", args, signer, err)
	}
	return name
}

func (f *prodFix) deployed(c string) string {
	return f.mustRecord("ops-deploy", prodDeployer, "outcome", "--kind", "deployed", "--env", "production", "--deployed", c)
}

func (f *prodFix) failed(c string, extra ...string) string {
	return f.mustRecord("ops-deploy", prodDeployer, append([]string{"outcome", "--kind", "deploy_failed", "--env", "production", "--deployed", c}, extra...)...)
}

func (f *prodFix) prod() *prodReport {
	f.t.Helper()
	return computeProductionAt(context.Background(), f.root, uiGit(f.t, f.root, "rev-parse", "HEAD"), nil)
}

func (r *prodReport) outcome(t *testing.T, name string) *prodOutcome {
	t.Helper()
	for _, o := range r.Outcomes {
		if o.Name == name {
			return o
		}
	}
	t.Fatalf("no outcome %s; ignored: %+v", name, r.Ignored)
	return nil
}

func suspectStatus(o *prodOutcome, c string) string {
	for _, s := range o.Suspects {
		if s.Commit == c {
			return s.Status
		}
	}
	return "not a suspect"
}

// shipped is the common start: A deployed fine, then B (both ag-claude's, both kept by bob) fails.
func (f *prodFix) shipped() (a, b, oc string) {
	a = f.change("pay", "pay.go")
	f.keep(a)
	f.deployed(a)
	b = f.change("pay", "pay.go")
	f.keep(b)
	oc = f.failed(b)
	return a, b, oc
}

// TestProductionCore: the range is G..D, B is the open suspect, an independent person's attribution
// breaks it, and a withdrawal restores it (CLI-INV-171).
func TestProductionCore(t *testing.T) {
	f := newProdFix(t, prodPolicyJSON(false))
	a, b, oc := f.shipped()
	rep := f.prod()
	o := rep.outcome(t, oc)
	if !o.Bad || o.Base != a || len(o.Suspects) != 1 || suspectStatus(o, b) != "open" || len(rep.openSuspects(b)) != 1 {
		t.Fatalf("outcome: %+v", o)
	}
	if suspectStatus(o, a) != "not a suspect" {
		t.Fatalf("the deployed base is never a suspect: %+v", o.Suspects)
	}
	at := f.mustRecord("carol", lanePersonA, "attribution", oc, "--to", b, "--reason", "the deploy broke on B's migration")
	rep = f.prod()
	o = rep.outcome(t, oc)
	if len(rep.liveOn(b)) != 1 || suspectStatus(o, b) != "attributed" || len(rep.openSuspects(b)) != 0 {
		t.Fatalf("after the attribution: %+v %+v", rep.Attributions, o.Suspects)
	}
	f.mustRecord("alice", lanePersonA, "withdrawal", at, "--reason", "it was the database, not B")
	rep = f.prod()
	if len(rep.liveOn(b)) != 0 || suspectStatus(rep.outcome(t, oc), b) != "open" {
		t.Fatalf("after the withdrawal: %+v", rep.Attributions)
	}
	// Re-attributing after a withdrawal is a new record (r1 M9): the nonce makes it distinct.
	f.mustRecord("carol", lanePersonA, "attribution", oc, "--to", b, "--reason", "the deploy broke on B's migration")
	if rep = f.prod(); len(rep.liveOn(b)) != 1 {
		t.Fatalf("a re-attribution after a withdrawal is live: %+v ignored %+v", rep.Attributions, rep.Ignored)
	}
}

// TestSignerRules: nobody judges their own work (Law 9): the reviewer of B may attribute but never
// dismiss or withdraw; agents, verifiers and ops- keys never judge (CLI-INV-170).
func TestSignerRules(t *testing.T) {
	f := newProdFix(t, prodPolicyJSON(false))
	_, b, oc := f.shipped()
	for _, tc := range []struct {
		signer string
		args   []string
		want   string
	}{
		{"bob", []string{"dismissal", oc, "--suspect", b, "--reason", "fine"}, "a reviewer of its promises"},
		{"ag-claude", []string{"attribution", oc, "--to", b, "--reason", "x"}, "not a person's key"},
		{"fl-gpt", []string{"dismissal", oc, "--all", "--reason", "x"}, "not a person's key"},
		{"ops-deploy", []string{"attribution", oc, "--to", b, "--reason", "x"}, "not a person's key"},
	} {
		if _, err := f.record(tc.signer, lanePersonA, tc.args...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %v: %v, want refusal containing %q", tc.signer, tc.args[0], err, tc.want)
		}
	}
	// The reviewer may attribute (it is not grading its own review to say the change failed).
	at := f.mustRecord("bob", lanePersonB, "attribution", oc, "--to", b, "--reason", "B failed")
	if _, err := f.record("bob", lanePersonB, "withdrawal", at, "--reason", "undo"); err == nil || !strings.Contains(err.Error(), "a reviewer of its promises") {
		t.Errorf("the reviewer withdrew an attribution on a change it reviewed: %v", err)
	}
	// An agent's commit that names nothing is ignored as a record signer (verified at landing).
	if _, err := f.record("ag-claude", laneClaude, "outcome", "--kind", "incident", "--env", "production", "--deployed", b); err == nil {
		t.Error("an agent's key recorded an outcome")
	}
}
