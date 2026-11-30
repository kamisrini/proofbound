package cli

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// agentNextGolden are the sha256 of /agent/next's JSON for TestAgentNext's fixtures as they were
// before ui-functional-spec 1d (the neutral control of CLI-INV-89).
var agentNextGolden = [4]string{
	"e6de87d4b58d2146f753ca80fd078e1ee440f47b8cacb1c98e563223c94f301a", // no review
	"e402241c7bf2d5fed92254e7ecfe96a52e11e076e6060b5873d5b87b9c8e2c85", // blocked (NEEDS_WORK, fix-forward steps)
	"345ec1925d6bd5881f91902523884db50602f064b9255d8e58722f174c74952f", // no task
	"eb342c212d120a4c1dc391facc8a13ddd3449f77ee3113c4ad9ed3776e3cab4c", // unknown change
}

func goldenHash(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// datedCommit commits everything with a fixed committer date, so a zip time is checkably not now.
func datedCommit(t *testing.T, root, msg, date string) string {
	t.Helper()
	uiGit(t, root, "add", "-A", "-f")
	cmd := exec.Command("git", "-C", root, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-q", "--no-verify", "--allow-empty", "-m", msg)
	cmd.Env = append(repositoryGitEnv(), "GIT_COMMITTER_DATE="+date, "GIT_AUTHOR_DATE="+date)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("commit: %v\n%s", err, out)
	}
	return uiGit(t, root, "rev-parse", "HEAD")
}

// CLI-INV-90: the CSVs round-trip and escape formulas; the evidence pack holds exactly the allowed
// records at the range's head, byte for byte, dated by its committer time, and nothing else.
func TestUIExports(t *testing.T) {
	rep := auditReport{Base: strings.Repeat("b", 40), Head: strings.Repeat("h", 40),
		Commits: []auditCommit{{Commit: strings.Repeat("c", 40), Subject: "=HYPERLINK(\"x\")"}},
		Controls: []auditControl{
			{ID: "C1", Question: "q, with a comma", State: auditHeld, Count: "1 of 1", Basis: "+1 \"quoted\"\nsecond line", Command: "proofbound check bbbb"},
			{ID: "C2", Question: "@sum", State: auditExcepted, Count: "-1", Basis: "\tTab", Command: "\rcr"},
		},
		Exceptions: []auditException{{ID: "gate-cccc", Kind: "gate", Control: "C1", Commit: strings.Repeat("c", 40), Text: `"=HYPERLINK(\"x\")" claims sdd:x but is BLOCKED: gate words`, Outcome: &outcomeView{Outcome: "accepted", By: "-auditor", Verified: true}},
			{ID: "uncovered-cccc", Kind: "uncovered", Control: "C2", Commit: strings.Repeat("c", 40), Text: `"=HYPERLINK(\"x\")" changed code with no spec claim: src/x.sh`}},
	}
	states := map[string]commitStateView{strings.Repeat("c", 40): {Change: "001-x", Causes: []blockCause{{Kind: causeNotKept, Words: "Promise O-1 not kept."}}}}
	controls, err := controlsCSV(rep)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(controls)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	esc := func(s string) string {
		if s != "" && strings.ContainsAny(s[:1], "=+-@\t\r") {
			return "'" + s
		}
		return s
	}
	if strings.Join(rows[0], ",") != "control,question,state,count,basis,command" || len(rows) != 1+len(rep.Controls) {
		t.Fatalf("controls.csv = %q", rows)
	}
	for i, c := range rep.Controls {
		want := []string{esc(c.ID), esc(c.Question), esc(c.State), esc(c.Count), esc(c.Basis), esc(c.Command)}
		for j := range want {
			if rows[i+1][j] != want[j] {
				t.Errorf("controls.csv row %d cell %d = %q, want %q", i+1, j, rows[i+1][j], want[j])
			}
		}
	}
	byID := map[string][]string{}
	for _, r := range rows[1:] {
		byID[r[0]] = r
	}
	if byID["C1"][4] != "'+1 \"quoted\"\nsecond line" || byID["C2"][1] != "'@sum" || byID["C2"][4] != "'\tTab" || byID["C2"][5] != "'\rcr" {
		t.Errorf("formula cells were not escaped: %q", rows)
	}
	exceptions, err := exceptionsCSV(rep, states)
	if err != nil {
		t.Fatal(err)
	}
	rows, err = csv.NewReader(bytes.NewReader(exceptions)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(rows[0], ",") != "exception_id,kind,control,commit,change,subject,cause,outcome,outcome_by" || len(rows) != 3 {
		t.Fatalf("exceptions.csv = %q", rows)
	}
	if got := rows[1]; got[4] != "001-x" || got[5] != `'=HYPERLINK("x")` || got[6] != "Promise O-1 not kept." || got[7] != "accepted" || got[8] != "'-auditor" {
		t.Errorf("exceptions.csv row = %q", got)
	}
	if got := rows[2]; got[6] != "changed code with no spec claim: src/x.sh" || got[7] != "open" {
		t.Errorf("the subject is not its own cell: %q", got)
	}

	// The evidence pack.
	key := uiKey(t)
	root := taskRepo(t)
	uiWrite(t, root, "README.md", "x\n")
	uiWrite(t, root, ".proofbound/keys/reviewer.pub", pbwarranty.PubLine(key.Public().(ed25519.PublicKey)))
	uiWrite(t, root, ".proofbound/keys/signing-key", "a private key committed by mistake\n")
	uiWrite(t, root, ".proofbound/keys/Bad_Name.pub", "ed25519 00\n")
	base := datedCommit(t, root, "start", "2026-01-02T03:04:05Z")
	uiWrite(t, root, "docs/verification/verdicts/OV-"+base[:12]+"-1.md", "a record of a commit outside the period\n")
	uiWrite(t, root, "src/a.sh", "a\n")
	c1 := datedCommit(t, root, "code\n\nIntent: sdd:001-x", "2026-01-03T03:04:05Z")
	c12 := c1[:12]
	for _, p := range []string{"docs/verification/verdicts/OV-" + c12 + "-1.md", "docs/verification/verdicts/OV-" + c12 + "-1.md.sig", "docs/verification/verdicts/RR-" + c12 + "-1.md", "docs/verification/verdicts/AREA-" + c12 + ".json",
		"docs/verification/verdicts/FIXFWD-" + c12 + ".json", "gates/ready-" + c12 + ".yaml", ".proofbound/outcomes/self-review-" + c12 + ".json", ".proofbound/waivers/w-one.json", ".proofbound/waivers/w-other.json",
		"docs/verification/verdicts/notes.md", "gates/other.yaml", ".proofbound/attestations/" + base[:12] + "-" + c1[:12] + ".json"} {
		uiWrite(t, root, p, "bytes of "+p+"\n")
	}
	c2 := datedCommit(t, root, "review", "2026-01-04T03:04:05Z")
	parent := c2
	uiWrite(t, root, "docs/warranties/"+parent[:12]+"/index.json", "{}\n")
	uiWrite(t, root, "docs/warranties/"+parent[:12]+"/w-"+c12+".json", "{}\n")
	head := datedCommit(t, root, "release warranties at "+parent[:12], "2026-01-05T03:04:05Z")
	// Worktree only: never in the pack.
	uiWrite(t, root, ".proofbound/ui.json", `{"token":"x"}`)
	uiWrite(t, root, ".proofbound/keys/extra.pub", "ed25519 00\n")
	prep := auditReport{Base: base, Head: head, Commits: []auditCommit{{Commit: c1}, {Commit: c2}, {Commit: head}},
		Controls: []auditControl{{ID: "C2", Evidence: []auditEvidence{{Commit: c2, Text: "waived by r (waiver w-one, until 2027-01-01): reason"}}}}}
	name, data, err := evidencePack(context.Background(), root, prep, []byte("{\"t\":1}\n"), controls, exceptions)
	if err != nil {
		t.Fatal(err)
	}
	if name != "proofbound-evidence-"+base[:12]+"-"+head[:12]+".zip" {
		t.Errorf("name = %s", name)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".proofbound/keys/reviewer.pub", ".proofbound/outcomes/self-review-" + c12 + ".json", ".proofbound/waivers/w-one.json", "README.txt", "controls.csv",
		"docs/verification/verdicts/AREA-" + c12 + ".json", "docs/verification/verdicts/FIXFWD-" + c12 + ".json", "docs/verification/verdicts/OV-" + c12 + "-1.md", "docs/verification/verdicts/OV-" + c12 + "-1.md.sig", "docs/verification/verdicts/RR-" + c12 + "-1.md",
		"docs/warranties/" + parent[:12] + "/index.json", "docs/warranties/" + parent[:12] + "/w-" + c12 + ".json", "exceptions.csv", "gates/ready-" + c12 + ".yaml", "transcript.json"}
	sort.Strings(want)
	var got []string
	when, _ := time.Parse(time.RFC3339, "2026-01-05T03:04:05Z")
	for _, f := range zr.File {
		got = append(got, f.Name)
		if !f.Modified.Equal(when) {
			t.Errorf("%s modified %s, want the head's committer time %s", f.Name, f.Modified, when)
		}
		rc, _ := f.Open()
		var body bytes.Buffer
		_, _ = body.ReadFrom(rc)
		rc.Close()
		switch f.Name {
		case "README.txt":
			if !strings.Contains(body.String(), "proofbound check "+base[:12]) || !strings.Contains(body.String(), "warranty verify") || strings.Contains(body.String(), ".sig <") {
				t.Errorf("README.txt = %s", body.String())
			}
		case "transcript.json", "controls.csv", "exceptions.csv":
		default:
			if show, err := gitBytes(context.Background(), root, "show", head+":"+f.Name); err != nil || !bytes.Equal(show, body.Bytes()) {
				t.Errorf("%s differs from git show %s:%s", f.Name, head[:12], f.Name)
			}
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("pack entries:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	sc := evidenceScopeOf(context.Background(), root, prep)
	// An attestation is the range's only when it names this base and head (one committed for an
	// earlier head, above, is not); a range's own attestation lands after its head, so it is checked here.
	if !sc.packAllowed(".proofbound/attestations/"+base[:12]+"-"+head[:12]+".json") || sc.packAllowed(".proofbound/attestations/"+base[:12]+"-"+c1[:12]+".json") {
		t.Error("the attestation pattern is not exactly this range's")
	}
	for _, p := range []string{"../x", "/etc/passwd", ".proofbound/keys/signing-key", ".proofbound/keys/x.pub/../signing-key", "docs/verification/verdicts/OV-" + c12 + "-1.md/../../x"} {
		if sc.packAllowed(p) {
			t.Errorf("%s is allowed", p)
		}
	}
}

var offeredRE = regexp.MustCompile(`<a class="button"[^>]*>(Review this|Issue the warranty)</a>`)

var actionButtonRE = regexp.MustCompile(`<button\b[^>]*data-act="(open|attest|attest-sign|sign|issue-preview|issue-confirm|review-[a-z]+)"[^>]*>`)

// CLI-INV-92: one read-only box per page with the remedy for the actor's problem, and no enabled act.
func TestReadOnlyBox(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, root string)
		want  []string
	}{
		{"no key location", func(t *testing.T, root string) {
			t.Setenv("PROOFBOUND_KEY", "")
			t.Setenv("XDG_CONFIG_HOME", "")
			t.Setenv("HOME", "")
		}, []string{"set PROOFBOUND_KEY to a key file outside any repository", "export PROOFBOUND_KEY=", "$HOME is not defined"}},
		{"no key on this machine", func(t *testing.T, root string) {
			t.Setenv("PROOFBOUND_KEY", "")
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		}, []string{"This machine has no signing key", "proofbound keys init --name a", "commit the .pub file it writes"}},
		{"key in the worktree, not committed", func(t *testing.T, root string) {
			key := uiKey(t)
			uiWrite(t, root, ".proofbound/keys/me.pub", pbwarranty.PubLine(key.Public().(ed25519.PublicKey)))
		}, []string{"not committed", "git add .proofbound/keys/me.pub"}},
		{"key not declared", func(t *testing.T, root string) { uiKey(t) }, []string{"This repository does not declare your key", "proofbound keys init --name a", "commit the .pub file it writes"}},
		{"key under two names", func(t *testing.T, root string) {
			key := uiKey(t)
			line := pbwarranty.PubLine(key.Public().(ed25519.PublicKey))
			uiWrite(t, root, ".proofbound/keys/one.pub", line)
			uiWrite(t, root, ".proofbound/keys/two.pub", line)
			uiCommit(t, root, "a", "two names")
		}, []string{"declared under more than one name", ".proofbound/keys/one.pub, .proofbound/keys/two.pub", "git rm .proofbound/keys/two.pub"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := taskRepo(t)
			base := uiCommit(t, root, "a", "start")
			uiWrite(t, root, "src/a.sh", "a\n")
			sha := uiCommit(t, root, "Claude", "code\n\nIntent: sdd:001-x")
			c.setup(t, root)
			head := uiGit(t, root, "rev-parse", "HEAD")
			s := newUIServer(root, "", base, 4242)
			s.drafts = func(ctx context.Context, shas []string) (map[string]draftFile, error) { return map[string]draftFile{}, nil }
			s.compute = func(ctx context.Context, b string) (ledgerView, string, error) {
				return ledgerView{Report: auditReport{Schema: auditSchema, Base: base, Head: head,
					Commits:    []auditCommit{{Commit: sha, Class: classClaimed, Author: "Claude", Agents: []string{"Claude"}}},
					Controls:   []auditControl{{ID: "C1", Evidence: []auditEvidence{{Commit: sha, Text: "NO REVIEW: x"}}}},
					Exceptions: []auditException{{ID: "gate-" + sha[:12], Kind: "gate", Control: "C1", Commit: sha, Text: "x"}}}}, "", nil
			}
			for _, page := range []string{"/audit", "/now", "/change", "/change?claim=001-x", "/review", "/promises", "/agent"} {
				w := uiRequest(s, "GET", page, "127.0.0.1:4242", "", s.token, "")
				body := w.Body.String()
				if w.Code != 200 {
					t.Fatalf("%s: %d %s", page, w.Code, body)
				}
				if n := strings.Count(body, `class="readonly"`); n != 1 {
					t.Errorf("%s: %d read-only boxes", page, n)
				}
				if !strings.Contains(body, "You're viewing as <strong>a</strong>, read-only. You can read everything, and download the transcript, the CSVs and the evidence pack.") {
					t.Errorf("%s: the box does not say what a read-only person can do", page)
				}
				for _, want := range c.want {
					if !strings.Contains(strings.ReplaceAll(body, "&#43;", "+"), want) {
						t.Errorf("%s: the remedy lacks %q", page, want)
					}
				}
				for _, b := range actionButtonRE.FindAllString(body, -1) {
					if !strings.Contains(b, " disabled") || !strings.Contains(b, "title=") {
						t.Errorf("%s: an enabled action, or a disabled one without a reason: %s", page, b)
					}
				}
				if offeredRE.MatchString(body) {
					t.Errorf("%s: a read-only viewer is offered an action", page)
				}
			}
		})
	}
}
