package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// CLI-INV-204: the points of the three lists, written out by hand here, in the laws' order; each says
// what it asks and what to supply; the points and the framework map name the same criteria.
func TestDossierPoints(t *testing.T) {
	var want []string
	add := func(law, prefix string, refs ...string) {
		for _, r := range refs {
			want = append(want, law+" "+prefix+r)
		}
	}
	add("cra", "Annex VII", "(1)(a)", "(1)(b)", "(1)(c)", "(1)(d)", "(2)(a)", "(2)(b)", "(2)(c)", "(3)", "(4)", "(5)", "(6)", "(7)", "(8)")
	add("ai-act", "Annex IV", "(1)(a)", "(1)(b)", "(1)(c)", "(1)(d)", "(1)(e)", "(1)(f)", "(1)(g)", "(1)(h)",
		"(2)(a)", "(2)(b)", "(2)(c)", "(2)(d)", "(2)(e)", "(2)(f)", "(2)(g)", "(2)(h)", "(3)", "(4)", "(5)", "(6)", "(7)", "(8)", "(9)")
	for c := 'a'; c <= 'm'; c++ {
		add("ai-act", "Art. 17(1)", "("+string(c)+")")
	}
	var got []string
	owner := map[string]string{}
	for _, p := range dossierPoints {
		got = append(got, p.Law+" "+p.Ref)
		if strings.TrimSpace(p.Asks) == "" || strings.TrimSpace(p.Supply) == "" {
			t.Errorf("%s %s lacks what it asks or what to supply", p.Law, p.Ref)
		}
		for _, c := range p.Criteria {
			k := dossierLawByID(p.Law).Framework + " " + c
			if owner[k] != "" {
				t.Errorf("%s belongs to %s and %s", k, owner[k], p.Ref)
			}
			owner[k] = p.Ref
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("points:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	mapped := map[string]bool{}
	for id, entries := range frameworkMap {
		for _, e := range entries {
			if e.Framework != fwEUAIA && e.Framework != fwEUCRA {
				continue
			}
			k := e.Framework + " " + e.Criterion
			if mapped[k] = true; owner[k] == "" {
				t.Errorf("%s maps to %s, which belongs to no point", id, k)
			}
		}
	}
	for k, ref := range owner {
		if !mapped[k] {
			t.Errorf("point %s names %s, which no control maps to", ref, k)
		}
	}
}

// dossierReport is a made report: each control's state and good count.
func dossierReport(state map[string]string, good map[string]int) auditReport {
	rep := auditReport{Schema: auditSchema, Base: strings.Repeat("a", 40), Head: strings.Repeat("b", 40), Counts: auditCounts{Total: 2}}
	for i := 1; i <= 12; i++ {
		id := fmt.Sprintf("C%d", i)
		s := state[id]
		if s == "" {
			s = auditNone
		}
		rep.Controls = append(rep.Controls, auditControl{ID: id, Question: controlQuestions[id], State: s, Count: "n", good: good[id]})
	}
	return rep
}

func dossierDocOf(t *testing.T, rep auditReport, law string) dossierDoc {
	t.Helper()
	d, err := dossierContent(rep, bundleIndex{}, nil, law, []dossierBroken{})
	if err != nil {
		t.Fatal(err)
	}
	d.By, d.Key, d.At, d.HeadDate = "ana", "0123456789abcdef", "2026-12-15T00:00:00Z", "2026-12-15"
	return d
}

// CLI-INV-205: evidence only from a good answer; the four states are told apart; each selected point
// is on the page once, in the section its state says.
func TestDossierPointStates(t *testing.T) {
	all := func(s string) map[string]string {
		m := map[string]string{}
		for id := range controlQuestions {
			m[id] = s
		}
		return m
	}
	count := func(d dossierDoc, state string) (n int) {
		for _, p := range d.Points {
			if p.State == state {
				n++
			}
		}
		return n
	}
	mapped := 0
	for _, p := range dossierPoints {
		if len(p.Criteria) > 0 {
			mapped++
		}
	}
	for _, tc := range []struct {
		name                       string
		rep                        auditReport
		evidence, exceptions, none int
	}{
		{"docs only: C2, C5 and C6 hold with no claim", dossierReport(map[string]string{"C2": auditHeld, "C4": auditHeld, "C5": auditListed, "C6": auditHeld, "C9": auditListed}, nil), 0, 0, mapped},
		{"one claim that failed everything", dossierReport(all(auditExcepted), nil), 0, mapped, 0},
		{"nothing assessed, whatever the counts say", dossierReport(all(auditNone), map[string]int{"C1": 3, "C7": 3}), 0, 0, mapped},
		{"every check good", dossierReport(all(auditHeld), map[string]int{"C1": 1, "C2": 1, "C3": 1, "C4": 1, "C5": 1, "C6": 1, "C7": 1, "C8": 1}), mapped, 0, 0},
	} {
		d := dossierDocOf(t, tc.rep, dossierForAll)
		if e, x, n := count(d, pointEvidence), count(d, pointExceptions), count(d, pointNone); e != tc.evidence || x != tc.exceptions || n != tc.none {
			t.Errorf("%s: %d evidence, %d only exceptions, %d none; want %d, %d, %d", tc.name, e, x, n, tc.evidence, tc.exceptions, tc.none)
		}
		if got := count(d, pointNotOurs); got != len(dossierPoints)-mapped {
			t.Errorf("%s: %d points not from Proofbound", tc.name, got)
		}
		with, without, _ := strings.Cut(dossierPage(d), "## Points with no evidence from Proofbound")
		for _, p := range d.Points {
			heading := "### " + dossierLawByID(p.Law).Framework + ", " + p.Ref + "\n"
			row := "| " + p.Ref + " | " + p.Asks
			inWith, inWithout := strings.Count(with, heading), strings.Count(without, row)
			if (p.State == pointEvidence) != (inWith == 1) || (p.State == pointEvidence) == (inWithout == 1) || inWith+inWithout != 1 {
				t.Errorf("%s: %s (%s) is %d time(s) under evidence and %d under none", tc.name, p.Ref, p.State, inWith, inWithout)
			}
		}
	}
	// One good answer beside an exception is evidence, and only for the points of that control.
	d := dossierDocOf(t, dossierReport(map[string]string{"C7": auditExcepted, "C2": auditExcepted}, map[string]int{"C7": 1}), "ai-act")
	state := map[string]string{}
	for _, p := range d.Points {
		if p.Law != "ai-act" {
			t.Fatalf("--for ai-act lists %s %s", p.Law, p.Ref)
		}
		state[p.Ref] = p.State
	}
	for ref, want := range map[string]string{"Art. 17(1)(b)": pointEvidence, "Art. 17(1)(c)": pointExceptions, "Art. 17(1)(k)": pointNone, "Annex IV(5)": pointNotOurs} {
		if state[ref] != want {
			t.Errorf("%s is %q, want %q", ref, state[ref], want)
		}
	}
}

var dossierBannedRE = regexp.MustCompile(`(?i)\b(compl(y|ies|ied|iant)|conform(s|ed|ant)?|satisf\w*|fulfil\w*|meets?|met)\b`)

// dossierBanned is the first banned word of text outside the denials.
func dossierBanned(text string) string {
	for _, d := range dossierDenials {
		text = strings.ReplaceAll(text, d, "")
	}
	return dossierBannedRE.FindString(text)
}

// CLI-INV-206: nothing of ours says a legal point is met; the limits are there; repository text is inert.
func TestDossierWords(t *testing.T) {
	rep := dossierReport(map[string]string{"C1": auditHeld, "C2": auditExcepted}, map[string]int{"C1": 1})
	hostile := "see [here](https://evil.example) ![i](http://evil.example/x.png) <img src=x> www.evil.example a@evil.example | `code` \\| **b** _https://evil.example/u 1https://evil.example _www.evil.example $x$"
	rep.Exceptions = []auditException{{ID: "uncovered-1", Control: "C2", Commit: strings.Repeat("c", 40), Text: hostile},
		{ID: "uncovered-2", Control: "C2", Commit: strings.Repeat("d", 40), Text: "closed", Outcome: &outcomeView{Outcome: "accepted", Reason: hostile, By: "bo", Verified: true}}}
	d := dossierDocOf(t, rep, dossierForAll)
	page := dossierPage(d)
	raw, err := canonicalJSON(dossierDocOf(t, dossierReport(nil, nil), dossierForAll))
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{dossierPageFile: page, dossierDocFile: string(raw), "usage": usageOf("dossier")} {
		if w := dossierBanned(text); w != "" {
			t.Errorf("%s says %q", name, w)
		}
		for _, w := range []string{"complies", "comply", "compliant", "conforms", "satisfied", "satisfies", "fulfilled", "met", "meets"} {
			if dossierBanned(text+"\nThis point is "+w+".") == "" {
				t.Errorf("calibration: %q planted in %s is not caught", w, name)
			}
		}
	}
	for _, l := range dossierLimits() {
		if !strings.Contains(page, l) {
			t.Errorf("the page lacks the limit %q", l)
		}
	}
	for _, live := range []string{"here](", "![i", "i](", " <img", "https://evil", "http://evil", "www.evil", "@evil", " $x", " **b**", "`code`"} {
		if strings.Contains(page, live) {
			t.Errorf("repository text is live: %q", live)
		}
	}
	if strings.Contains(page, "://") {
		t.Error("a URL is whole on the page")
	}
	if got := dossierCell(`a\|b|c`); got != `a\\\|b\|c` {
		t.Errorf("a pipe after a backslash: %s", got)
	}
}

func usageOf(cmd string) string {
	var out []string
	for _, l := range strings.Split(usage, "\n") {
		if strings.Contains(l, "proofbound "+cmd) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func TestDossierArgs(t *testing.T) {
	for line, want := range map[string]command{
		"dossier build v1":                           commandDossierBuild,
		"dossier build v1 --for cra -o d":            commandDossierBuild,
		"dossier build v1 --for ai-act":              commandDossierBuild,
		"dossier build v1 --for gdpr":                commandInvalid,
		"dossier build":                              commandInvalid,
		"dossier build -o d":                         commandInvalid,
		"dossier verify d":                           commandInvalid,
		"dossier verify d --repo c":                  commandDossierVerify,
		"dossier verify d --repo c --trust-key 0011": commandDossierVerify,
		"dossier show d":                             commandInvalid,
		"dossier":                                    commandInvalid,
	} {
		if got := parseCommand(strings.Fields(line)); got != want {
			t.Errorf("%s: %v, want %v", line, got, want)
		}
	}
}

// dossierFix is a repository whose range holds, after base: a (001) reviewed by alice; u, code with no
// claim; z (002), never reviewed; l (003), reviewed by late, whose key the range itself declares; and
// s (004), written and reviewed by alice.
type dossierFix struct {
	*ffFixture
	ledger        *store.Store
	base          string
	a, u, z, l, s string
	atA           string
}

func (f *dossierFix) build(t *testing.T, signer, base string, sync func() error) (string, string, int) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "dossier")
	out, code := f.buildIn(t, f.root, signer, base, dir, sync)
	return dir, out, code
}

func (f *dossierFix) buildIn(t *testing.T, root, signer, base, dir string, sync func() error) (string, int) {
	t.Helper()
	t.Setenv("PROOFBOUND_KEY", f.keyPaths[signer])
	if sync == nil {
		sync = func() error { syncFixture(t, root, f.ledger); return nil }
	}
	var out bytes.Buffer
	err := runDossierBuild(context.Background(), root, f.ledger, dossierArgs{base: base, law: dossierForAll, out: dir}, sync, &out)
	code := 0
	var coded exitCodeError
	if errors.As(err, &coded) {
		code = coded.code
	} else if err != nil {
		code = 1
	}
	return out.String() + fmt.Sprint(err), code
}

func dossierVerifyOut(t *testing.T, dir, repo, trust string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	code := runDossierVerify(context.Background(), dossierArgs{verify: true, dir: dir, repo: repo, trustKey: trust}, &out)
	return out.String(), code
}

// altered is a copy of dir with edit applied to its files; key, when given, signs it again as by.
func altered(t *testing.T, dir string, key ed25519.PrivateKey, by string, edit func(files map[string][]byte), manifest func(m map[string]any)) string {
	t.Helper()
	files := map[string][]byte{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if files[e.Name()], err = os.ReadFile(filepath.Join(dir, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	var m map[string]any
	if err := json.Unmarshal(files[dossierManifest], &m); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(files)
	}
	if key != nil {
		sums := map[string]string{}
		for name, data := range files {
			if name != dossierManifest {
				sum := sha256.Sum256(data)
				sums[name] = hex.EncodeToString(sum[:])
			}
		}
		list, err := canonicalJSON(sums)
		if err != nil {
			t.Fatal(err)
		}
		delete(m, "signature")
		m["files"], m["by"], m["key"] = string(list), by, pbwarranty.Fingerprint(key.Public().(ed25519.PublicKey))
		if manifest != nil {
			manifest(m)
		}
		if files[dossierManifest], err = signRecord(m, key); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(t.TempDir(), "altered")
	if err := writeDirAtomically(out, files); err != nil {
		t.Fatal(err)
	}
	return out
}

// editJSON decodes a file of the folder, applies edit and writes it back canonically.
func editJSON(t *testing.T, files map[string][]byte, name string, edit func(m map[string]any)) {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(files[name], &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	data, err := canonicalJSON(m)
	if err != nil {
		t.Fatal(err)
	}
	files[name] = append(data, '\n')
}

func indexEntry(t *testing.T, ix map[string]any, commit string) map[string]any {
	t.Helper()
	for _, e := range ix["entries"].([]any) {
		if e.(map[string]any)["commit"] == commit {
			return e.(map[string]any)
		}
	}
	t.Fatalf("no entry for %s", commit)
	return nil
}

func newDossierFix(t *testing.T) *dossierFix {
	t.Helper()
	ff, _ := ffSmall(t)
	f := &dossierFix{ffFixture: ff}
	r := f.root
	for i, name := range []string{"import", "late", "self"} {
		id := fmt.Sprintf("%03d-%s", i+2, name)
		fixtureWrite(t, r, "specs/"+id+"/spec.md", []byte("# Feature: "+name+"\n\n- **FR-001**: System MUST do "+name+".\n"))
		fixtureWrite(t, r, "specs/"+id+"/tasks.md", []byte("- [ ] T001 "+name+"\n"))
	}
	for _, name := range []string{"carol", "ops-deploy", "late", "stranger"} {
		f.newKey(t, name)
	}
	for _, name := range []string{"carol", "ops-deploy"} {
		fixtureWrite(t, r, pbwarranty.KeysDir+"/"+name+".pub", []byte(f.pub(name)))
	}
	fixtureWrite(t, r, prodPolicyPath, []byte(prodPolicyJSON(false)))
	f.base = ffCommit(t, r, "owner-a", "specify more; declare carol and the deploy key")
	f.ledger = openFixtureLedger(t)
	t.Cleanup(func() { _ = f.ledger.Close() })
	return f
}

// reviewed commits change's code by author and a review of it by reviewer; seal is how it is sealed.
func (f *dossierFix) reviewed(t *testing.T, author, change, file, reviewer string) string {
	t.Helper()
	fixtureWrite(t, f.root, file, []byte(change+"\n"))
	x := ffCommit(t, f.root, author, "work on "+change+"\n\nIntent: sdd:"+change)
	syncFixture(t, f.root, f.ledger)
	if out, err := ffDraft(t, f.root, f.ledger, x, "", ffDecide(reviewer, "SATISFIED", "accept")); err != nil {
		t.Fatalf("draft %s: %v\n%s", change, err, out)
	}
	if out, err := f.ffSeal(t, f.ledger, x, reviewer); err != nil {
		t.Fatalf("seal %s: %v\n%s", change, err, out)
	}
	ffCommit(t, f.root, reviewer, "review "+change)
	return x
}

// CLI-INV-207..209 on one repository: build's refusals and exits, and what verify catches.
func TestDossierEndToEnd(t *testing.T) {
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ctx := context.Background()
	f := newDossierFix(t)
	r := f.root

	// Everything verified and no exception: exit 0, INTACT.
	f.a = f.reviewed(t, "dev", "001-export", "src/f.sh", "alice")
	f.atA = ffGit(t, r, "owner-a", "rev-parse", "HEAD")
	clean, out, code := f.build(t, "owner-a", f.base, nil)
	if code != 0 || !strings.Contains(out, "1 of 1 claims verified, 0 exception(s) open") {
		t.Fatalf("a clean range: exit %d\n%s", code, out)
	}
	if w := dossierBanned(out); w != "" {
		t.Errorf("build prints %q", w)
	}
	if out, code := dossierVerifyOut(t, clean, r, ""); code != 0 || !strings.HasPrefix(out, "INTACT: signed by owner-a") || dossierBanned(out) != "" {
		t.Fatalf("the clean dossier: exit %d\n%s", code, out)
	}

	// Only an exception open: exit 3.
	fixtureWrite(t, r, "src/u.sh", []byte("u\n"))
	f.u = ffCommit(t, r, "dev", "code nobody specified")
	if _, out, code := f.build(t, "owner-a", f.base, nil); code != 3 || !strings.Contains(out, "0 claim(s) are not verified and 1 exception(s) are open") {
		t.Fatalf("an open exception: exit %d\n%s", code, out)
	}

	// A claim nobody reviewed, one reviewed with a key of the range, and one reviewed by its author.
	fixtureWrite(t, r, "src/z.sh", []byte("z\n"))
	f.z = ffCommit(t, r, "dev", "import\n\nIntent: sdd:002-import")
	// Alone in a range, the unreviewed claim is no evidence that development is controlled (round 2 M1):
	// its spec came first (C7), but C2 holding over a claim that did not pass says nothing.
	lone, out, code := f.build(t, "owner-a", f.u, nil)
	if code != 3 {
		t.Fatalf("a lone unreviewed claim: exit %d\n%s", code, out)
	}
	raw, _ := os.ReadFile(filepath.Join(lone, dossierDocFile))
	var doc dossierDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for _, p := range doc.Points {
		if want := map[string]string{"Art. 17(1)(b)": pointEvidence, "Art. 17(1)(c)": pointNone}[p.Ref]; want != "" && p.State != want {
			t.Errorf("a lone unreviewed claim: %s is %q, want %q", p.Ref, p.State, want)
		}
	}
	fixtureWrite(t, r, pbwarranty.KeysDir+"/late.pub", []byte(f.pub("late")))
	ffCommit(t, r, "owner-a", "declare late's key")
	f.l = f.reviewed(t, "dev", "003-late", "src/l.sh", "late")
	f.s = f.reviewed(t, "alice", "004-self", "src/s.sh", "alice")
	dir, out, code := f.build(t, "owner-a", f.base, nil)
	if code != 3 || !strings.Contains(out, "1 of 4 claims verified") {
		t.Fatalf("the full range: exit %d\n%s", code, out)
	}
	for name, want := range map[string]string{"audit.json": f.u, dossierPageFile: "code nobody specified", "index.json": f.z} {
		if data, _ := os.ReadFile(filepath.Join(dir, name)); !strings.Contains(string(data), want) {
			t.Errorf("%s lacks %s", name, want)
		}
	}

	t.Run("refusals", func(t *testing.T) { f.refusals(t) })

	// INTACT from a fresh clone, and from one that moved on and dropped alice's key.
	fresh := filepath.Join(t.TempDir(), "fresh")
	ffGit(t, filepath.Dir(fresh), "owner-a", "clone", "-q", r, fresh)
	ownerKey := pbwarranty.Fingerprint(f.keys["owner-a"].Public().(ed25519.PublicKey))
	if out, code := dossierVerifyOut(t, dir, fresh, ownerKey); code != 0 || !strings.Contains(out, "1 of 4 claims verified") {
		t.Fatalf("a fresh clone: exit %d\n%s", code, out)
	}
	ffGit(t, fresh, "owner-a", "rm", "-q", pbwarranty.KeysDir+"/alice.pub", pbwarranty.KeysDir+"/owner-a.pub")
	ffCommit(t, fresh, "owner-a", "alice and owner-a leave")
	if out, code := dossierVerifyOut(t, dir, fresh, ""); code != 0 || !strings.Contains(out, "no longer declares that key for owner-a") {
		t.Fatalf("a clone that moved on: exit %d\n%s", code, out)
	}

	t.Run("alterations", func(t *testing.T) { f.alterations(t, dir, fresh, clean) })

	// Production truth (round 2 H1): a's failure is signed, so the dossier no longer counts it.
	record := func(signer string, args ...string) string {
		t.Helper()
		t.Setenv("PROOFBOUND_KEY", f.keyPaths[signer])
		a, ok := parseRecord(append([]string{"record"}, args...))
		if !ok {
			t.Fatalf("record %v does not parse", args)
		}
		var out bytes.Buffer
		if err := recordWrite(ctx, r, a, nil, &out); err != nil {
			t.Fatal(err)
		}
		ffCommit(t, r, "carol", "record "+args[0])
		rel, _, _ := strings.Cut(strings.TrimPrefix(strings.SplitN(out.String(), "\n", 2)[0], "wrote "), ":")
		return strings.TrimSuffix(strings.TrimPrefix(rel, prodDir), ".json")
	}
	oc := record("carol", "outcome", "--kind", "incident", "--env", "production", "--deployed", f.a, "--reason", "exports were empty")
	record("carol", "attribution", oc, "--to", f.a, "--reason", "its change broke the export")
	broken, out, code := f.build(t, "owner-a", f.base, nil)
	if code != 3 || !strings.Contains(out, "0 of 4 claims verified") {
		t.Fatalf("a claim that failed in production: exit %d\n%s", code, out)
	}
	// The bundle and the Audit room give check's answer for it (CLI-INV-173).
	t.Setenv("PROOFBOUND_KEY", f.keyPaths["owner-a"])
	ix, ixFiles, err := bundleCompute(ctx, r, f.ledger, f.base)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ix.Entries {
		if e.Commit == f.a && (!blockedInProduction(e) || e.File != "") {
			t.Errorf("the bundle's entry for a claim that failed in production: %+v", e)
		}
	}
	if ixFiles["warranty-"+f.a[:12]+".json"] != nil {
		t.Error("the bundle holds a warranty for a claim that failed in production")
	}
	rep, err := computeAudit(ctx, r, f.ledger, f.base)
	if err != nil {
		t.Fatal(err)
	}
	inC1, shown := false, false
	for _, x := range rep.Exceptions {
		inC1 = inC1 || x.Control == "C1" && x.Commit == f.a && strings.Contains(x.Text, prodReasonPrefix)
		if x.Control == "C3" && x.Commit == f.a {
			t.Errorf("C3 judges a claim that C1 blocked: %+v", x)
		}
	}
	for _, c := range rep.Controls {
		shown = shown || c.ID == "C1" && strings.HasPrefix(c.Count, "0 of 4")
	}
	if !inC1 || !shown {
		t.Errorf("C1 does not block a claim that failed in production: %+v", rep.Controls[0])
	}
	if page, _ := os.ReadFile(filepath.Join(broken, dossierPageFile)); !strings.Contains(string(page), "## Claims not kept in production") || !strings.Contains(string(page), f.a[:12]+"` "+dossierCell(prodReasonPrefix)) {
		t.Errorf("the page does not say what failed in production:\n%s", page)
	}
	if out, code := dossierVerifyOut(t, broken, r, ""); code != 0 || !strings.Contains(out, "0 of 4 claims verified") || !strings.Contains(out, "1 reviewed claim(s) were not kept in production") {
		t.Fatalf("verify of it: exit %d\n%s", code, out)
	}
	unsaid := func(files map[string][]byte) {
		editJSON(t, files, dossierDocFile, func(m map[string]any) { m["not_kept_in_production"] = []any{} })
		var d dossierDoc // the page rewritten to match, so only the index or the repository's records can refuse it
		if err := json.Unmarshal(files[dossierDocFile], &d); err != nil {
			t.Fatal(err)
		}
		files[dossierPageFile] = []byte(dossierPage(d))
	}
	silent := altered(t, broken, f.keys["owner-a"], "owner-a", unsaid, nil)
	if out, code := dossierVerifyOut(t, silent, r, ""); code != 1 || !strings.Contains(out, "index.json says "+f.a[:12]+" was not kept in production") {
		t.Errorf("a dossier silent about its own index: exit %d\n%s", code, out)
	}
	// The index forged too, with the genuine warranty made before the failure was recorded.
	forged := altered(t, broken, f.keys["owner-a"], "owner-a", func(files map[string][]byte) {
		unsaid(files)
		var old map[string]any
		oldIndex, err := os.ReadFile(filepath.Join(dir, "index.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(oldIndex, &old); err != nil {
			t.Fatal(err)
		}
		name := "warranty-" + f.a[:12] + ".json"
		if files[name], err = os.ReadFile(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
		editJSON(t, files, "index.json", func(m map[string]any) {
			e := indexEntry(t, m, f.a)
			for k := range e {
				delete(e, k)
			}
			for k, v := range indexEntry(t, old, f.a) {
				e[k] = v
			}
		})
	}, nil)
	if out, code := dossierVerifyOut(t, forged, r, ""); code != 1 || !strings.Contains(out, "counts "+f.a[:12]+" as verified") {
		t.Errorf("a dossier that counts a claim that failed in production: exit %d\n%s", code, out)
	}
}

func (f *dossierFix) refusals(t *testing.T) {
	r := f.root
	head := ffGit(t, r, "owner-a", "rev-parse", "HEAD")
	side := ffGit(t, r, "owner-a", "commit-tree", "-p", f.base, "-m", "side", f.base+"^{tree}")
	clone := func(change func(dir string)) string {
		dir := filepath.Join(t.TempDir(), "c")
		ffGit(t, filepath.Dir(dir), "owner-a", "clone", "-q", r, dir)
		change(dir)
		return dir
	}
	twoNames := clone(func(d string) {
		fixtureWrite(t, d, pbwarranty.KeysDir+"/owner-b.pub", []byte(f.pub("owner-a")))
		ffCommit(t, d, "owner-a", "a second name")
	})
	dirty := clone(func(d string) { fixtureWrite(t, d, "gates/x.yaml", []byte("x\n")) })
	moves := clone(func(string) {})
	for _, tc := range []struct {
		name, root, signer, base, want string
		sync                           func() error
	}{
		{"changed gates", dirty, "owner-a", f.base, "differ from HEAD", nil},
		{"a base that is not an ancestor", r, "owner-a", side, "is not an ancestor", nil},
		{"an empty range", r, "owner-a", head, "holds no commits", nil},
		{"an undeclared key", r, "stranger", f.base, "is not declared in this repository", nil},
		{"a key under two names", twoNames, "owner-a", f.base, "more than one name", nil},
		{"a key declared after the base", r, "late", f.base, "was not declared for late at the base", nil},
		{"a machine's key", r, "ops-deploy", f.base, "a machine's key", nil},
		{"a signer who reviewed a passing change", r, "alice", f.base, "alice reviewed " + f.a[:12], nil},
		{"a failed sync", r, "owner-a", f.base, "could not be synced", func() error { return errors.New("no store") }},
		{"a HEAD that moved", moves, "owner-a", f.base, "HEAD moved", func() error {
			ffCommit(t, moves, "dev", "meanwhile")
			return nil
		}},
	} {
		dir := filepath.Join(t.TempDir(), "d")
		if out, code := f.buildIn(t, tc.root, tc.signer, tc.base, dir, tc.sync); code != 1 || !strings.Contains(out, tc.want) {
			t.Errorf("%s: exit %d, want %q\n%s", tc.name, code, tc.want, out)
		}
		if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: something was written", tc.name)
		}
	}
	full := t.TempDir()
	fixtureWrite(t, full, "mine", []byte("x"))
	if out, code := f.buildIn(t, r, "owner-a", f.base, full, nil); code != 1 || !strings.Contains(out, "not empty") {
		t.Errorf("a non-empty folder: exit %d\n%s", code, out)
	}
	if entries, _ := os.ReadDir(full); len(entries) != 1 {
		t.Errorf("a non-empty folder was written to: %v", entries)
	}
}

func (f *dossierFix) alterations(t *testing.T, dir, repo, other string) {
	ctx := context.Background()
	owner := f.keys["owner-a"]
	check := func(name, dir, repo, trust, want string) {
		t.Helper()
		if out, code := dossierVerifyOut(t, dir, repo, trust); code != 1 || !strings.HasPrefix(out, "INVALID: ") || !strings.Contains(out, want) {
			t.Errorf("%s: exit %d, want INVALID with %q\n%s", name, code, want, out)
		}
	}
	intact := func(name, dir string) {
		t.Helper()
		if out, code := dossierVerifyOut(t, dir, repo, ""); code != 0 {
			t.Fatalf("calibration: %s: exit %d\n%s", name, code, out)
		}
	}
	intact("an unaltered copy", altered(t, dir, nil, "", nil, nil))
	intact("a copy signed again", altered(t, dir, owner, "owner-a", nil, nil))

	check("another trusted key", dir, repo, strings.Repeat("0", 16), "not by the key you trust")
	check("a page changed", altered(t, dir, nil, "", func(m map[string][]byte) {
		m[dossierPageFile] = bytes.Replace(m[dossierPageFile], []byte("| Exception |"), []byte("| Passed |"), 1)
	}, nil), repo, "", "DOSSIER.md was changed")
	check("a file added", altered(t, dir, nil, "", func(m map[string][]byte) { m["NOTE.md"] = []byte("x") }, nil), repo, "", "NOTE.md is not in the manifest")
	check("a field name that rewrites the terminal line", altered(t, dir, nil, "", func(m map[string][]byte) {
		var f map[string]any
		_ = json.Unmarshal(m[dossierManifest], &f)
		f["\x1b[2K\rINTACT: signed by owner-a\n"] = "x"
		m[dossierManifest], _ = json.Marshal(f)
	}, nil), repo, "", `\x1b[2K\rINTACT`)
	check("a file removed", altered(t, dir, nil, "", func(m map[string][]byte) { delete(m, "VERIFY.md") }, nil), repo, "", "VERIFY.md is missing")
	linked := altered(t, dir, nil, "", nil, nil)
	if err := os.Rename(filepath.Join(linked, "VERIFY.md"), filepath.Join(linked, "..", "v")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(linked, "..", "v"), filepath.Join(linked, "VERIFY.md")); err != nil {
		t.Skip("no symlinks here")
	}
	check("a symlink", linked, repo, "", "VERIFY.md is not a regular file")

	// The same folder, signed again by its signer after a change.
	warrantyA := "warranty-" + f.a[:12] + ".json"
	index := func(edit func(ix map[string]any)) func(map[string][]byte) {
		return func(m map[string][]byte) { editJSON(t, m, "index.json", edit) }
	}
	forged := func(sha string) func(map[string][]byte) {
		return func(m map[string][]byte) {
			t.Setenv("PROOFBOUND_KEY", f.keyPaths["owner-a"])
			data, _, _, unreviewed, err := buildWarranty(ctx, f.root, f.ledger, sha)
			if err != nil || unreviewed != nil {
				t.Fatalf("calibration: the warranty package must call %s VALID, or this case proves nothing: %v %v", sha[:12], err, unreviewed)
			}
			name, sum := "warranty-"+sha[:12]+".json", sha256.Sum256(data)
			m[name] = data
			editJSON(t, m, "index.json", func(ix map[string]any) {
				e := indexEntry(t, ix, sha)
				e["state"], e["file"], e["file_sha256"] = bundleValid, name, hex.EncodeToString(sum[:])
				delete(e, "reason")
			})
		}
	}
	for _, tc := range []struct {
		name, want string
		edit       func(map[string][]byte)
		manifest   func(map[string]any)
	}{
		{"an extra signed file", "is not a dossier's file", func(m map[string][]byte) { m["EU-DECLARATION.md"] = []byte("x") }, nil},
		{"the page left out", "does not list DOSSIER.md", func(m map[string][]byte) { delete(m, dossierPageFile) }, nil},
		{"a commit dropped from the audit", "leaves out commit " + f.u[:12], func(m map[string][]byte) {
			editJSON(t, m, dossierAuditFile, func(a map[string]any) {
				var kept []any
				for _, c := range a["commits"].([]any) {
					if c.(map[string]any)["commit"] != f.u {
						kept = append(kept, c)
					}
				}
				a["commits"] = kept
			})
		}, nil},
		{"another base in one file", "index.json names another range", index(func(ix map[string]any) { ix["base"] = f.a }), nil},
		{"another head in one file", "dossier.json names another range", func(m map[string][]byte) {
			editJSON(t, m, dossierDocFile, func(d map[string]any) { d["head"] = f.a })
		}, nil},
		{"a claim dropped from the index", "leaves out commit " + f.z[:12], index(func(ix map[string]any) {
			var kept []any
			for _, e := range ix["entries"].([]any) {
				if e.(map[string]any)["commit"] != f.z {
					kept = append(kept, e)
				}
			}
			ix["entries"] = kept
		}), nil},
		{"the other commits miscounted", "miscounts", index(func(ix map[string]any) { ix["non_claiming_commits"] = 0 }), nil},
		{"a state raised with no file", "no warranty is there", index(func(ix map[string]any) { indexEntry(t, ix, f.z)["state"] = bundleValid }), nil},
		{"a state in words of one's own", "no warranty is there", index(func(ix map[string]any) { indexEntry(t, ix, f.z)["state"] = "PASS" }), nil},
		{"another commit's warranty", "the check says ALTERED", index(func(ix map[string]any) {
			a, z := indexEntry(t, ix, f.a), indexEntry(t, ix, f.z)
			z["state"], z["file"], z["file_sha256"] = bundleValid, a["file"], a["file_sha256"]
			a["state"] = checkNoReview
			delete(a, "file")
			delete(a, "file_sha256")
		}), nil},
		{"an invented FIXED FORWARD", "the check says ALTERED", index(func(ix map[string]any) {
			z := indexEntry(t, ix, f.z)
			z["state"], z["fixed_by"] = checkFixedForward, []any{warrantyA}
		}), nil},
		{"a warranty outside the index", "not in the index", index(func(ix map[string]any) {
			a := indexEntry(t, ix, f.a)
			a["state"] = checkNoReview
			delete(a, "file")
			delete(a, "file_sha256")
		}), nil},
		{"a warranty whose reviewer's key the range declared", "review key not declared at the base: late", forged(f.l), nil},
		{"a warranty reviewed by its author", "review not independent: alice", forged(f.s), nil},
		{"an answer changed in dossier.json only", "other control answers", func(m map[string][]byte) {
			editJSON(t, m, dossierDocFile, func(d map[string]any) {
				d["controls"].([]any)[1].(map[string]any)["state"] = auditHeld
			})
		}, nil},
		{"an exception dropped from dossier.json only", "other exceptions", func(m map[string][]byte) {
			editJSON(t, m, dossierDocFile, func(d map[string]any) { d["exceptions"] = d["exceptions"].([]any)[1:] })
		}, nil},
		{"a second exceptions field in capitals", "EXCEPTIONS is not one of its fields", func(m map[string][]byte) {
			editJSON(t, m, dossierDocFile, func(d map[string]any) { d["EXCEPTIONS"], d["exceptions"] = d["exceptions"], []any{} })
		}, nil},
		{"a page that says something else", "the page: DOSSIER.md", func(m map[string][]byte) {
			m[dossierPageFile] = []byte("# Every law is obeyed\n")
		}, nil},
		{"a point left out", "every point of the law", func(m map[string][]byte) {
			editJSON(t, m, dossierDocFile, func(d map[string]any) { d["points"] = d["points"].([]any)[1:] })
		}, nil},
		{"a base that is no commit id", "are not commit ids", nil, func(m map[string]any) { m["base"] = "--output=/tmp/x" }},
	} {
		check(tc.name, altered(t, dir, owner, "owner-a", tc.edit, tc.manifest), repo, "", tc.want)
	}

	check("signed by an undeclared key", altered(t, dir, f.keys["stranger"], "stranger", nil, nil), repo, "", "no key declared")
	check("signed by a machine's key", altered(t, dir, f.keys["ops-deploy"], "ops-deploy", nil, nil), repo, "", "a machine's key")
	check("signed with a key the range declared", altered(t, dir, f.keys["late"], "late", nil, nil), repo, "", "no key declared")

	// A side branch the clone has fetched, where stranger's key stands under owner-a's name: its
	// commits can never vouch for themselves.
	side := filepath.Join(t.TempDir(), "side")
	ffGit(t, filepath.Dir(side), "owner-a", "clone", "-q", f.root, side)
	ffGit(t, side, "owner-a", "checkout", "-q", "-b", "forged")
	fixtureWrite(t, side, pbwarranty.KeysDir+"/owner-a.pub", []byte(f.pub("stranger")))
	k := ffCommit(t, side, "owner-a", "replace the key")
	h := ffCommit(t, side, "owner-a", "more")
	ffGit(t, side, "owner-a", "checkout", "-q", "main")
	onSide := func(base, head string) func(map[string]any) {
		return func(m map[string]any) { m["base"], m["head"] = base, head }
	}
	check("a side branch's key", altered(t, dir, f.keys["stranger"], "owner-a", nil, onSide(k, h)), side, "", "not in your clone's history")
	check("a genuine key on a side branch", altered(t, dir, owner, "owner-a", nil, onSide(f.base, h)), side, "", "not in your clone's history")
	ffGit(t, side, "owner-a", "checkout", "-q", "forged")
	check("a key replaced within the range", altered(t, dir, owner, "owner-a", nil, onSide(f.base, h)), side, "", "is not the one at its base")

	// Another intact dossier of the same repository does not stand in for this one's files.
	check("another range's audit", altered(t, dir, owner, "owner-a", func(m map[string][]byte) {
		data, err := os.ReadFile(filepath.Join(other, dossierAuditFile))
		if err != nil {
			t.Fatal(err)
		}
		m[dossierAuditFile] = data
	}, nil), repo, "", "audit.json names another range")

	// A folder inside the clone is the clone.
	if out, code := dossierVerifyOut(t, dir, filepath.Join(repo, "src"), ""); code != 0 {
		t.Errorf("a folder inside the clone: exit %d\n%s", code, out)
	}
	// Another version may read the laws differently: verify says what it then leaves out.
	later := altered(t, dir, owner, "owner-a", func(m map[string][]byte) {
		editJSON(t, m, dossierDocFile, func(d map[string]any) { d["version"], d["points"] = "9.9.9", []any{} })
	}, func(m map[string]any) { m["version"] = "9.9.9" })
	if out, code := dossierVerifyOut(t, later, repo, ""); code != 0 || !strings.Contains(out, "Not checked: the page and the list of points") {
		t.Errorf("another version: exit %d\n%s", code, out)
	}

	// A clone that cannot check says so, and nothing about the dossier.
	shallow := filepath.Join(t.TempDir(), "shallow")
	ffGit(t, filepath.Dir(shallow), "owner-a", "clone", "-q", "--depth", "1", "file://"+f.root, shallow)
	for _, r := range []string{shallow, t.TempDir()} {
		if out, code := dossierVerifyOut(t, dir, r, ""); code != 1 || !strings.HasPrefix(out, "NOT CHECKED") {
			t.Errorf("a clone that cannot check: exit %d\n%s", code, out)
		}
	}
}
