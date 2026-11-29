package sdd_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CLI-INV-95..97 end to end, the demo's case (docs/plans/fix-forward-spec.md §6): A adds the totals
// row and changes pricing.sh outside the area, and is reviewed NEEDS_WORK. A fix that keeps the line
// has it flagged again by the review of the whole change; a fix that removes it passes, A is FIXED
// FORWARD, the check is WARRANTED, the bundle is complete, and A's records are still at HEAD,
// byte-identical. Through cli.Run on the embedded store.
func TestFixForwardEndToEnd(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("PROOFBOUND_KEY", "")
	m := &m3Tenant{t: t, root: t.TempDir()}
	gitIn(t, m.root, "init", "-q", "-b", "main")
	gitIn(t, m.root, "config", "user.name", "owner-a")
	m.mustRun("init", "speckit")
	if err := removeHooks(m.root); err != nil {
		t.Fatal(err)
	}
	m.write("specs/001-export/spec.md", "# Feature: Export\n\n- **FR-001**: System MUST export reports as CSV with a totals row.\n")
	m.write("specs/001-export/tasks.md", "- [ ] T001 Totals row\n")
	m.write("specs/001-export/scope.paths", "src/report.sh\n")
	m.write("src/report.sh", "header\n")
	m.write("src/pricing.sh", "#!/bin/sh\n# The member discount, in percent.\necho 10\n")
	m.declareReviewer()
	base := m.commit("specify 001-export")
	m.write("src/report.sh", "header\ntotals\n")
	m.write("src/pricing.sh", "#!/bin/sh\n# The member discount, in percent.\necho 15\n")
	a := m.commit("add the totals row", "Intent: sdd:001-export")
	m.mustRun("sync", "all")
	m.mustRun("review", "draft", a)
	m.reviewWith(a, "SATISFIED", decideOutOfArea("reject", ""))
	m.commit("review " + a[:12])
	recordsOfA := map[string][]byte{}
	for _, p := range strings.Fields(gitIn(t, m.root, "ls-tree", "-r", "--name-only", "HEAD", "--", "docs/verification/verdicts", "gates")) {
		if strings.Contains(p, a[:12]) {
			data, err := os.ReadFile(filepath.Join(m.root, p))
			if err != nil {
				t.Fatal(err)
			}
			recordsOfA[p] = data
		}
	}
	if len(recordsOfA) < 6 {
		t.Fatalf("A's records: %v", recordsOfA)
	}
	reviewed := gitIn(t, m.root, "rev-parse", "HEAD")
	check := func(want int) string {
		t.Helper()
		code, out := runCLI(t, m.root, "check", base)
		if code != want {
			t.Fatalf("check: exit %d, want %d\n%s", code, want, out)
		}
		return out
	}
	m.mustRun("sync", "all")
	mustContain(t, check(1), "  "+a[:12]+" sdd:001-export BLOCKED  the reviewer recorded NEEDS_WORK")

	// A fix that keeps the rejected line: the review of the whole change flags pricing.sh line 3
	// again, although the fix never touched it.
	m.write("src/report.sh", "header\ntotals: 2\n")
	keep := m.commit("fix the totals row", "Intent: sdd:001-export")
	m.mustRun("sync", "all")
	if code, out := runCLI(t, m.root, "review", "draft", keep); code == 0 || !strings.Contains(out, "pass --base <ref>") {
		t.Fatalf("draft with no base: exit %d\n%s", code, out)
	}
	out := m.mustRun("review", "draft", keep, "--base", base)
	mustContain(t, out, "review of the whole change sdd:001-export from "+base[:12]+": it covers "+a[:12], "outside area src/pricing.sh line 3 (last touched by "+a[:12]+")")
	if err := os.RemoveAll(filepath.Join(m.root, ".proofbound", "drafts", keep)); err != nil {
		t.Fatal(err)
	}
	gitIn(t, m.root, "reset", "-q", "--hard", reviewed)

	// A fix that removes it: the review passes and fixes A forward.
	m.write("src/report.sh", "header\ntotals: 2\n")
	m.write("src/pricing.sh", "#!/bin/sh\n# The member discount, in percent.\necho 10\n")
	fix := m.commit("fix the totals row; put the discount back", "Intent: sdd:001-export")
	m.mustRun("sync", "all")
	out = m.mustRun("review", "draft", fix, "--base", base)
	// The fix removed lines from pricing.sh, which held the rejected line, so every file it changed
	// is decided again (code review F5): report.sh, though inside the area.
	mustContain(t, out, "it covers "+a[:12], "outside area src/report.sh line 2")
	if strings.Contains(out, "src/pricing.sh") && strings.Contains(out, "outside area src/pricing.sh") {
		t.Fatalf("the removed line is still flagged:\n%s", out)
	}
	m.reviewWith(fix, "SATISFIED", decideOutOfArea("accept", "the totals row the spec asks for"))
	m.commit("review " + fix[:12])
	m.mustRun("sync", "all")
	out = check(0)
	mustContain(t, out, "Proofbound: WARRANTED (2 of 2 claiming commits verified, 1 fixed forward)",
		"  "+a[:12]+" sdd:001-export FIXED FORWARD  fixed forward by "+fix[:12]+" (review of the whole change)",
		"  "+fix[:12]+" sdd:001-export PASS  ")
	for p, data := range recordsOfA {
		got, err := os.ReadFile(filepath.Join(m.root, p))
		if err != nil || !bytes.Equal(got, data) || gitIn(t, m.root, "log", "--format=%H", reviewed+"..HEAD", "--", p) != "" {
			t.Fatalf("%s changed after A's review", p)
		}
	}
	// The exporter is a key other than the reviewer's (W-INV-10): the owner's.
	ownerKey := filepath.Join(t.TempDir(), "owner-key")
	t.Setenv("PROOFBOUND_KEY", ownerKey)
	m.mustRun("keys", "init", "--name", "owner-a")
	m.commitKey("owner-a")
	m.mustRun("sync", "all")
	bundle := filepath.Join(t.TempDir(), "release")
	code, bout := runCLI(t, m.root, "warranty", "bundle", base, "-o", bundle)
	if code != 0 || !strings.Contains(bout, "fixed forward "+a[:12]+" claims=sdd:001-export by warranty-"+fix[:12]+".json") || !strings.Contains(bout, "2 of 2 claims verified (1 VALID, 0 UNREVIEWED, 1 FIXED FORWARD)") {
		t.Fatalf("bundle: exit %d\n%s", code, bout)
	}
	code, vout := runCLI(t, m.root, "warranty", "verify", filepath.Join(bundle, "warranty-"+fix[:12]+".json"), "--repo", m.root)
	if code != 0 || !strings.HasPrefix(vout, "VALID ") {
		t.Fatalf("verify: exit %d\n%s", code, vout)
	}
}

// commitKey commits the declaration of name's key, which `keys init` wrote into the work tree.
func (m *m3Tenant) commitKey(name string) {
	m.t.Helper()
	gitIn(m.t, m.root, "add", "-f", "--", ".proofbound/keys/"+name+".pub")
	gitIn(m.t, m.root, "commit", "-q", "-m", "declare "+name+"'s key")
}
