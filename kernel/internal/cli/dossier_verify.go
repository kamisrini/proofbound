package cli

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"

	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// `proofbound dossier verify` (P17 spec §4, CLI-INV-209). The reader's clone, at the HEAD the reader
// chose, is the anchor: no repository around the command and no ledger.

// dossierFixedFiles are the files every dossier holds besides its manifest and its warranties.
var dossierFixedFiles = []string{dossierPageFile, dossierDocFile, dossierAuditFile, "index.json", "VERIFY.md", "badge.svg"}

// runDossierVerify prints INTACT (exit 0) or INVALID: <what> (exit 1).
func runDossierVerify(ctx context.Context, a dossierArgs, output io.Writer) int {
	v, err := verifyDossier(ctx, a)
	if errors.Is(err, errDossierUnchecked) {
		fmt.Fprintln(output, printableUnit(err.Error()))
		return 1
	}
	if err != nil {
		fmt.Fprintf(output, "INVALID: %s\n", printableUnit(err.Error()))
		return 1
	}
	m := v.manifest
	fmt.Fprintf(output, "INTACT: signed by %s key=%s at %s\n", printableUnit(m["by"]), m["key"], printableUnit(m["at"]))
	if !v.keyNow {
		fmt.Fprintf(output, "  note: your clone's HEAD no longer declares that key for %s\n", printableUnit(m["by"]))
	}
	fmt.Fprintf(output, "  range %s..%s, %d commit(s), %d of %d claims verified\n", short(m["base"], 12), short(m["head"], 12), v.commits, v.verified, v.claims)
	if v.broken > 0 {
		fmt.Fprintf(output, "  %d reviewed claim(s) were not kept in production and are not counted\n", v.broken)
	}
	fmt.Fprintf(output, "  Checked: the signature, the files, the list of commits, every warranty, and for each verified claim who reviewed it, that no review rejects it, and its spec owner's acceptance where the repository requires one.\n")
	if v.machine > 0 {
		fmt.Fprintf(output, "  %d warranty(ies) rest on a fast-lane or behavior-lock record: its signature and key were checked, not the verifier's judgment.\n", v.machine)
	}
	for _, change := range v.unaccepted {
		fmt.Fprintf(output, "  Not checked: the acceptance of sdd:%s, whose newest commit has no warranty here.\n", printableUnit(change))
	}
	if m["version"] != Version {
		fmt.Fprintf(output, "  Not checked: the page and the list of points, which Proofbound %s wrote; this is %s.\n", printableUnit(m["version"]), Version)
	}
	fmt.Fprintf(output, "  Not checked: everything else in the folder, above all the answers to the checks, the exceptions and the points' states, which are %s's signed statement.\n", printableUnit(m["by"]))
	fmt.Fprintf(output, "  %s\n", dossierDenials[0])
	return 0
}

// errDossierUnchecked is a clone that cannot check a dossier: nothing is said about the dossier.
var errDossierUnchecked = errors.New("NOT CHECKED")

type dossierChecked struct {
	manifest                  map[string]string
	keyNow                    bool
	commits, claims, verified int
	broken, machine           int
	unaccepted                []string
}

func verifyDossier(ctx context.Context, a dossierArgs) (dossierChecked, error) {
	var v dossierChecked
	dir, err := filepath.Abs(a.dir)
	if err != nil {
		return v, err
	}
	// Every git path below is relative to the clone's top, so a folder inside it is taken there (code
	// review M2); a bare clone has no top and is used as it is.
	if top := strings.TrimRight(gitOutput(ctx, a.repo, "rev-parse", "--show-toplevel"), "\r\n"); top != "" {
		a.repo = top
	} else if bare := strings.TrimRight(gitOutput(ctx, a.repo, "rev-parse", "--absolute-git-dir"), "\r\n"); bare != "" {
		a.repo = bare
	}
	top, err := resolveCommit(ctx, a.repo, "HEAD")
	if err != nil {
		return v, fmt.Errorf("%w: %s is not a git clone with a commit at HEAD", errDossierUnchecked, a.repo)
	}
	if strings.TrimSpace(gitOutput(ctx, a.repo, "rev-parse", "--is-shallow-repository")) == "true" {
		return v, fmt.Errorf("%w: %s is a shallow clone; run `git fetch --unshallow` in it first", errDossierUnchecked, a.repo)
	}
	m, sums, err := checkDossierManifest(ctx, dir, a.repo, top, a.trustKey)
	if err != nil {
		return v, fmt.Errorf("the manifest: %w", err)
	}
	files, err := checkDossierFiles(dir, sums)
	if err != nil {
		return v, fmt.Errorf("the folder: %w", err)
	}
	for _, name := range []string{dossierAuditFile, dossierDocFile, "index.json"} {
		if err := plainJSON(files[name]); err != nil {
			return v, fmt.Errorf("the folder: %s: %w", name, err)
		}
	}
	var ix bundleIndex
	if err := json.Unmarshal(files["index.json"], &ix); err != nil {
		return v, errors.New("the range: index.json does not parse")
	}
	var doc dossierDoc
	if json.Unmarshal(files[dossierDocFile], &doc) != nil || doc.Schema != dossierDocSchema {
		return v, errors.New("the range: dossier.json does not parse")
	}
	if v.commits, err = checkDossierRange(ctx, a.repo, m, files, ix, doc); err != nil {
		return v, fmt.Errorf("the range: %w", err)
	}
	if m["version"] == Version && dossierPage(doc) != string(files[dossierPageFile]) {
		return v, fmt.Errorf("the page: %s does not say what dossier.json says", dossierPageFile)
	}
	if v.machine, v.unaccepted, err = checkDossierWarranties(ctx, dir, a.repo, m, files, ix, doc); err != nil {
		return v, fmt.Errorf("the warranties: %w", err)
	}
	now := declaredKeys(ctx, a.repo, top)[m["by"]]
	v.manifest, v.keyNow = m, len(now) > 0 && pbwarranty.Fingerprint(now) == m["key"]
	v.claims, v.broken = len(ix.Entries), len(doc.Broken)
	verified := bundleVerifiedCommits(ix)
	for _, b := range doc.Broken {
		delete(verified, b.Commit)
	}
	v.verified = len(verified)
	return v, nil
}

// checkDossierManifest is spec §4 step 1. Base and head reach git only once they are 40 hex digits.
func checkDossierManifest(ctx context.Context, dir, repo, top, trustKey string) (map[string]string, map[string]string, error) {
	raw, err := readDossierFile(dir, dossierManifest)
	if err != nil {
		return nil, nil, err
	}
	var named map[string]any
	if json.Unmarshal(raw, &named) != nil {
		return nil, nil, errors.New("not JSON")
	}
	base, _ := named["base"].(string)
	head, _ := named["head"].(string)
	if !sha40RE.MatchString(base) || !sha40RE.MatchString(head) {
		return nil, nil, errors.New("its base and head are not commit ids")
	}
	if !isAncestor(ctx, repo, head, top) {
		return nil, nil, fmt.Errorf("its head %s is not in your clone's history at HEAD; check out or fetch the line you trust first", short(head, 12))
	}
	if base == head || !isAncestor(ctx, repo, base, head) {
		return nil, nil, fmt.Errorf("its base %s is not an earlier commit of its head", short(base, 12))
	}
	atBase := declaredKeys(ctx, repo, base)
	m, err := verifyRecord(raw, dossierSchema, atBase)
	if err != nil {
		return nil, nil, err
	}
	for _, f := range recordFields[dossierSchema] {
		if m[f] == "" {
			return nil, nil, fmt.Errorf("it has no %s", f)
		}
	}
	if isMachineKey(m["by"]) {
		return nil, nil, fmt.Errorf("%s is a machine's key; a person signs a dossier", m["by"])
	}
	if k, ok := declaredKeys(ctx, repo, head)[m["by"]]; !ok || !ed25519.PublicKey(k).Equal(atBase[m["by"]]) {
		return nil, nil, fmt.Errorf("the key for %s at its head is not the one at its base", m["by"])
	}
	if trustKey != "" && m["key"] != trustKey {
		return nil, nil, fmt.Errorf("signed by key %s, not by the key you trust, %s", m["key"], printableUnit(trustKey))
	}
	if m["for"] != dossierForAll && dossierLawByID(m["for"]) == nil {
		return nil, nil, fmt.Errorf("it names an unknown law %s", printableUnit(m["for"]))
	}
	sums := map[string]string{}
	if json.Unmarshal([]byte(m["files"]), &sums) != nil {
		return nil, nil, errors.New("its list of files does not parse")
	}
	if again, err := canonicalJSON(sums); err != nil || string(again) != m["files"] {
		return nil, nil, errors.New("its list of files is not in canonical form")
	}
	for name, sum := range sums {
		if !containsString(dossierFixedFiles, name) && !warrantyFileRE.MatchString(name) {
			return nil, nil, fmt.Errorf("it lists %s, which is not a dossier's file", printableUnit(name))
		}
		if !hex64RE.MatchString(sum) {
			return nil, nil, fmt.Errorf("its sha256 for %s is malformed", name)
		}
	}
	for _, name := range dossierFixedFiles {
		if sums[name] == "" {
			return nil, nil, fmt.Errorf("it does not list %s", name)
		}
	}
	return m, sums, nil
}

// checkDossierFiles is step 2: exactly the listed regular files, each with the listed bytes.
func checkDossierFiles(dir string, sums map[string]string) (map[string][]byte, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.Name() != dossierManifest && sums[e.Name()] == "" {
			return nil, fmt.Errorf("%s is not in the manifest", printableUnit(e.Name()))
		}
	}
	files := map[string][]byte{}
	for _, name := range sortedKeys(sums) {
		data, err := readDossierFile(dir, name)
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%s is missing", name)
		}
		if err != nil {
			return nil, err
		}
		if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != sums[name] {
			return nil, fmt.Errorf("%s was changed after the dossier was signed", name)
		}
		files[name] = data
	}
	return files, nil
}

// checkDossierRange is step 3; it returns how many commits the range holds.
func checkDossierRange(ctx context.Context, repo string, m map[string]string, files map[string][]byte, ix bundleIndex, doc dossierDoc) (int, error) {
	var rep auditReport
	if json.Unmarshal(files[dossierAuditFile], &rep) != nil || rep.Schema != auditSchema {
		return 0, errors.New("audit.json does not parse")
	}
	for _, x := range []struct{ name, base, head string }{{dossierAuditFile, rep.Base, rep.Head}, {dossierDocFile, doc.Base, doc.Head}, {"index.json", ix.Base, ix.Head}} {
		if x.base != m["base"] || x.head != m["head"] {
			return 0, fmt.Errorf("%s names another range than the manifest", x.name)
		}
	}
	out, err := gitBytes(ctx, repo, "rev-list", "--end-of-options", m["base"]+".."+m["head"])
	if err != nil {
		return 0, errors.New("git cannot list its commits in your clone")
	}
	shas := strings.Fields(string(out))
	inRange, claims := map[string]bool{}, map[string]string{}
	for _, sha := range shas {
		inRange[sha] = true
		names, malformed := claimLines(gitOutput(ctx, repo, "log", "-1", "--format=%B", sha))
		if all := append(names, malformed...); len(all) > 0 {
			claims[sha] = strings.Join(all, ",")
		}
	}
	listed := map[string]bool{}
	for _, c := range rep.Commits {
		if !inRange[c.Commit] || listed[c.Commit] {
			return 0, fmt.Errorf("audit.json lists %s, which is not in the range or is listed twice", short(printableUnit(c.Commit), 12))
		}
		listed[c.Commit] = true
	}
	for _, sha := range shas {
		if !listed[sha] {
			return 0, fmt.Errorf("audit.json leaves out commit %s", short(sha, 12))
		}
	}
	entry := map[string]bool{}
	for _, e := range ix.Entries {
		if claims[e.Commit] == "" || entry[e.Commit] {
			return 0, fmt.Errorf("index.json lists %s, which claims no spec in the range or is listed twice", short(printableUnit(e.Commit), 12))
		}
		if e.Claims != claims[e.Commit] {
			return 0, fmt.Errorf("index.json gives %s other claims than its message", short(e.Commit, 12))
		}
		entry[e.Commit] = true
	}
	for _, sha := range shas {
		if claims[sha] != "" && !entry[sha] {
			return 0, fmt.Errorf("index.json leaves out commit %s, which claims a spec", short(sha, 12))
		}
	}
	if ix.NonClaimingCommits != len(shas)-len(claims) {
		return 0, errors.New("index.json miscounts the commits that claim no spec")
	}
	if !reflect.DeepEqual(doc.Controls, dossierControls(rep)) {
		return 0, errors.New("dossier.json gives other control answers than audit.json")
	}
	if !reflect.DeepEqual(doc.Exceptions, dossierExceptions(rep)) {
		return 0, errors.New("dossier.json gives other exceptions than audit.json")
	}
	if err := checkDossierPoints(m, doc); err != nil {
		return 0, err
	}
	return len(shas), nil
}

// checkDossierPoints: no point of a selected law may be left out. The list is compared only when this
// Proofbound is the version that built the dossier, because a later one may read the laws differently.
func checkDossierPoints(m map[string]string, doc dossierDoc) error {
	if doc.For != m["for"] || doc.By != m["by"] || doc.Key != m["key"] || doc.At != m["at"] || doc.Version != m["version"] {
		return errors.New("dossier.json names another signer, time, version or law than the manifest")
	}
	if m["version"] != Version {
		return nil
	}
	var want, got []string
	for _, p := range dossierPoints {
		if m["for"] == dossierForAll || m["for"] == p.Law {
			want = append(want, p.Law+" "+p.Ref)
		}
	}
	for _, p := range doc.Points {
		got = append(got, p.Law+" "+p.Ref)
	}
	if !reflect.DeepEqual(want, got) {
		return errors.New("dossier.json does not list every point of the law")
	}
	return nil
}

// checkDossierWarranties is step 4: the bundle page's own checks, then check's rules for who may review
// and for production, against the clone as it stood at the dossier's head. It returns how many VALID
// warranties rest on a machine's verdict.
func checkDossierWarranties(ctx context.Context, dir, repo string, m map[string]string, files map[string][]byte, ix bundleIndex, doc dossierDoc) (int, []string, error) {
	tmp, err := os.MkdirTemp("", "proofbound-dossier-*")
	if err != nil {
		return 0, nil, err
	}
	defer os.RemoveAll(tmp)
	then, err := cloneAt(ctx, repo, filepath.Join(tmp, "repo"), m["head"])
	if err != nil {
		return 0, nil, err
	}
	view, err := loadBundle(ctx, dir, m["key"], then, time.Now())
	if err != nil {
		return 0, nil, err
	}
	for _, w := range view.Warranties {
		name := w.File
		if name == "" {
			name = "the entry for " + short(printableUnit(w.Commit), 12)
		}
		switch {
		case !w.InIndex:
			return 0, nil, fmt.Errorf("%s is in the folder but not in the index", name)
		case w.File != "" && w.IndexState != bundleValid && w.IndexState != bundleUnreviewed:
			return 0, nil, fmt.Errorf("%s has a warranty, but the index calls it %s", name, printableUnit(w.IndexState))
		case w.File != "" || w.IndexState == checkFixedForward:
			if w.Result != w.IndexState {
				return 0, nil, fmt.Errorf("%s: the index says %s, the check says %s: %s", name, printableUnit(w.IndexState), w.Result, printableUnit(w.Problem))
			}
		case !containsString([]string{bundleNotExportable, checkNoReview, checkBlocked, checkUnbound}, w.IndexState) || w.Result != bundleNoWarranty:
			return 0, nil, fmt.Errorf("%s: the index says %s, but no warranty is there", name, printableUnit(w.IndexState))
		}
	}
	signed, err := newSignedRange(ctx, then, m["base"])
	if err != nil {
		return 0, nil, err
	}
	rejected, err := rejectedCommits(ctx, then, m["head"])
	if err != nil {
		return 0, nil, err
	}
	machine, bodies := 0, map[string]pbwarranty.Body{}
	for _, e := range ix.Entries {
		if e.State != bundleValid {
			continue
		}
		f, err := pbwarranty.Parse(files[e.File])
		if err != nil {
			return 0, nil, fmt.Errorf("%s: %w", e.File, err)
		}
		if c := changeOfCommit(ctx, then, e.Commit); c == "" || c != f.Body.ChangeName {
			return 0, nil, fmt.Errorf("%s: it covers sdd:%s only, not everything its commit claims", e.File, printableUnit(f.Body.ChangeName))
		}
		if by := rejected[e.Commit]; by != "" {
			return 0, nil, fmt.Errorf("%s: %s rejects this commit", e.File, by)
		}
		bodies[e.Commit] = f.Body
		byMachine, why := signed.warrantyReviewReason(ctx, f.Body)
		if why != "" {
			return 0, nil, fmt.Errorf("%s: %s", e.File, printableUnit(why))
		}
		if byMachine {
			machine++
		}
	}
	listed := map[string]bool{}
	known := bundleVerifiedCommits(ix)
	blocked := map[string]bool{}
	for _, e := range ix.Entries {
		if blockedInProduction(e) {
			known[e.Commit], blocked[e.Commit] = true, true
		}
	}
	for _, b := range doc.Broken {
		if !known[b.Commit] || listed[b.Commit] {
			return 0, nil, fmt.Errorf("dossier.json lists %s as not kept in production, but the index neither verifies nor blocks it for that, or it is listed twice", short(printableUnit(b.Commit), 12))
		}
		listed[b.Commit] = true
	}
	for _, b := range brokenInProduction(ctx, then, nil, ix) {
		if !listed[b.Commit] && blocked[b.Commit] {
			return 0, nil, fmt.Errorf("index.json says %s was not kept in production, and dossier.json leaves that out", short(b.Commit, 12))
		}
		if !listed[b.Commit] {
			return 0, nil, fmt.Errorf("the dossier counts %s as verified, but it was %s", short(b.Commit, 12), b.Reason)
		}
	}
	unaccepted, err := checkDossierAcceptance(ctx, then, m["base"], m["head"], ix, signed, bodies)
	return machine, unaccepted, err
}

// rejectedCommits are the commits a verdict committed at head does not call ACCEPTABLE, with that
// verdict: check blocks them whoever else accepted them (GATE-INV-17), and a warranty can leave the
// verdict out.
func rejectedCommits(ctx context.Context, root, head string) (map[string]string, error) {
	out := map[string]string{}
	raw, err := gitBytes(ctx, root, "ls-tree", "-r", "-z", "--name-only", head, "--", verdictsDir)
	if err != nil {
		return nil, errors.New("git cannot list the review records")
	}
	for _, p := range strings.Split(string(raw), "\x00") {
		if !strings.HasPrefix(filepath.Base(p), "OV-") || !strings.HasSuffix(p, ".md") {
			continue
		}
		v, err := connectorreviews.ParseObligationVerdict(p, headBlob(ctx, root, head, p))
		if err == nil && v.Status != "ACCEPTABLE" {
			out[v.ReviewedCommit] = fmt.Sprintf("the verdict %s by %s (%s)", printableUnit(v.VerdictID), printableUnit(v.DeclaredReviewer), printableUnit(v.Status))
		}
	}
	return out, nil
}

// checkDossierAcceptance is applyAcceptance (CLI-INV-119) without a ledger: a change the repository
// requires acceptance of counts only when its newest commit's acceptance holds. What that commit
// promises comes from its warranty; without one the change is returned as not checked.
func checkDossierAcceptance(ctx context.Context, root, base, head string, ix bundleIndex, signed *signedRange, bodies map[string]pbwarranty.Body) ([]string, error) {
	lines := make([]checkLine, 0, len(ix.Entries))
	for _, e := range ix.Entries {
		lines = append(lines, checkLine{commit: e.Commit})
	}
	env := &acceptanceEnv{root: root, base: base, head: head, sr: signed, targetsOf: func(n string) ([]accTarget, string) {
		b := bodies[n]
		var out []accTarget
		for _, t := range b.ChangeIntent.Targets {
			for _, r := range b.Requirements {
				if r.RequirementID != t.RecordID || r.ArtifactSHA256 != t.ArtifactSHA256 {
					continue
				}
				for _, id := range t.ObligationIDs {
					out = append(out, accTarget{RequirementID: t.RecordID, RequirementSHA: t.ArtifactSHA256, ObligationID: id, Path: r.ArtifactPath, Owner: r.DeclaredOwner})
				}
			}
		}
		return out, b.ChangeIntent.ArtifactSHA256
	}}
	verified := bundleVerifiedCommits(ix)
	var unchecked []string
	groups, order := changeGroups(ctx, root, lines)
	for _, change := range order {
		level, problem := acceptanceLevel(ctx, root, base, head, change)
		if level != accRequired {
			continue
		}
		var members []string
		counted := ""
		for _, i := range groups[change] {
			members = append(members, lines[i].commit)
			if verified[lines[i].commit] {
				counted = lines[i].commit
			}
		}
		if counted == "" {
			continue
		}
		n := newestOf(ctx, root, lines, groups[change])
		if _, ok := bodies[n]; problem == "" && n != "" && !ok {
			unchecked = append(unchecked, change)
			continue
		}
		if problem == "" {
			problem, _, _ = env.acceptanceReason(ctx, change, n, members)
		}
		if problem != "" {
			return nil, fmt.Errorf("the dossier counts %s as verified, but sdd:%s needs its spec owner's acceptance: %s", short(counted, 12), printableUnit(change), problem)
		}
	}
	return unchecked, nil
}

var plainKeyRE = regexp.MustCompile(`^[a-z0-9_]+$`)

// plainJSON refuses bytes two readers could read differently: not the canonical form, or a key such as
// "EXCEPTIONS", which Go reads as the field "exceptions" and other tools do not.
func plainJSON(data []byte) error {
	var v any
	if json.Unmarshal(data, &v) != nil {
		return errors.New("not JSON")
	}
	if again, err := canonicalJSON(v); err != nil || string(again)+"\n" != string(data) {
		return errors.New("not in canonical form")
	}
	var walk func(v any) error
	walk = func(v any) error {
		switch x := v.(type) {
		case []any:
			for _, y := range x {
				if err := walk(y); err != nil {
					return err
				}
			}
		case map[string]any:
			for k, y := range x {
				if !plainKeyRE.MatchString(k) {
					return fmt.Errorf("the field %s is not one of its fields", printableUnit(k))
				}
				if err := walk(y); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(v)
}

// warrantyReviewReason is check's rule for whose review counts (CLI-INV-98: key declared at the base,
// independent of who wrote or owns the change), over a warranty's signed body instead of the ledger.
// A machine's verdict needs the ledger to judge again, so for it only the key at the base is checked
// here, beside the records verifyWarranty already checked; machine says there is one.
func (s *signedRange) warrantyReviewReason(ctx context.Context, b pbwarranty.Body) (machine bool, why string) {
	owners := map[string][]string{}
	for _, r := range b.Requirements {
		if r.DeclaredOwner != "" {
			k := r.RequirementID + "@" + r.ArtifactSHA256
			owners[k] = append(owners[k], r.DeclaredOwner)
		}
	}
	var targets []reviewTarget
	var all []string
	for _, t := range b.ChangeIntent.Targets {
		k := t.RecordID + "@" + t.ArtifactSHA256
		all = append(all, owners[k]...)
		for _, id := range t.ObligationIDs {
			target := reviewTarget{requirementID: t.RecordID, requirementSHA: t.ArtifactSHA256, obligationID: id, owners: owners[k]}
			for _, v := range b.Verdicts {
				for _, o := range v.Obligations {
					if o.RequirementID == t.RecordID && o.ObligationID == id && o.Outcome == "SATISFIED" {
						target.verdicts = append(target.verdicts, reviewRow{"OV", v.ArtifactPath, v.ArtifactSHA256, v.DeclaredReviewer})
						machine = machine || isVerifierKey(pbwarranty.KeyName(v.DeclaredReviewer))
					}
				}
			}
			for _, r := range b.Reviews {
				for _, o := range r.Outcomes {
					if r.Requirement.RecordID == t.RecordID && r.Requirement.ArtifactSHA256 == t.ArtifactSHA256 && o.ObligationID == id && o.Outcome == "VERIFIABLE" {
						target.reviews = append(target.reviews, reviewRow{"RR", r.ArtifactPath, r.ArtifactSHA256, r.DeclaredReviewer})
					}
				}
			}
			targets = append(targets, target)
		}
	}
	if !machine {
		return false, s.signedReviewsReason(ctx, b.Commit, targets)
	}
	roles := s.commitRoles(ctx, b.Commit, all)
	reason := func(r reviewRow) string {
		name := pbwarranty.KeyName(r.reviewer)
		if r.kind != "OV" || !isVerifierKey(name) {
			return s.rowReason(ctx, r, roles)
		}
		if at := s.baseKeys[name]; at == nil || !at.Equal(s.headKeys[name]) {
			return "verifier key not declared at the base: " + name
		}
		return ""
	}
	for _, t := range targets {
		for _, rows := range [][]reviewRow{t.verdicts, t.reviews} {
			first, counted := "no signed review counts for "+t.requirementID+" "+t.obligationID, false
			for i, r := range rows {
				why := reason(r)
				if counted = why == ""; counted {
					break
				}
				if i == 0 {
					first = why
				}
			}
			if !counted {
				return true, first
			}
		}
	}
	return true, ""
}

// cloneAt is a bare-bones clone of repo at dst that shares its objects and whose HEAD is commit: what
// the warranty check reads is then the repository as it stood there. The caller removes it.
func cloneAt(ctx context.Context, repo, dst, commit string) (string, error) {
	git := strings.TrimSpace(gitOutput(ctx, repo, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	if git == "" {
		return "", fmt.Errorf("%s is not a git clone", repo)
	}
	if out, err := gitRun(ctx, filepath.Dir(dst), "-c", "core.hooksPath=/dev/null", "clone", "-q", "--shared", "--no-checkout", "--template=", "--", git, dst); err != nil {
		return "", fmt.Errorf("git cannot read your clone: %s", printableUnit(out))
	}
	if out, err := gitRun(ctx, dst, "update-ref", "--no-deref", "HEAD", commit); err != nil {
		return "", fmt.Errorf("git cannot read your clone at %s: %s", short(commit, 12), printableUnit(out))
	}
	return dst, nil
}

// readDossierFile reads one regular file directly inside dir, never through a symlink.
func readDossierFile(dir, name string) ([]byte, error) {
	p, limit := filepath.Join(dir, name), dossierLimit(name)
	info, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", name, os.ErrNotExist)
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", name, limit)
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit+1))
}
