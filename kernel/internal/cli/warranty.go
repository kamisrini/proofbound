package cli

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	connectorgit "github.com/kamisrini/proofbound/kernel/internal/connector/git"
	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	"github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	"github.com/kamisrini/proofbound/kernel/internal/core"
	"github.com/kamisrini/proofbound/kernel/internal/gates"
	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// keysInit creates the signing key outside any work tree and writes its public half to
// .proofbound/keys/<name>.pub for the owner to commit (warranty SPEC §3).
func keysInit(ctx context.Context, root, name string, output io.Writer) error {
	if name == "" {
		name = gitOutput(ctx, root, "config", "user.name")
	}
	name = pbwarranty.KeyName(name)
	if name == "" {
		return errors.New("keys init: no name; pass --name <name>")
	}
	pubPath := filepath.Join(root, filepath.FromSlash(pbwarranty.KeysDir), name+".pub")
	if _, err := os.Lstat(pubPath); err == nil {
		// The key is declared already; the .gitignore upgrade still applies (code review M1).
		if err := upgradeGitignore(ctx, output, root); err != nil {
			return err
		}
		return fmt.Errorf("keys init: %s exists", pubPath)
	}
	path, err := pbwarranty.KeyPath()
	if err != nil {
		return err
	}
	// A machine has one signing key for every repository it reviews in (CLI-INV-85): when it already
	// exists, declare it here instead of refusing; it is loaded with LoadKey's checks and never replaced
	// (W-INV-8). A key inside a git work tree is refused, as InitKey refuses to create one there, so a
	// private key is never declared from a place `git add` could commit it (review F1).
	var pub ed25519.PublicKey
	existing := false
	if _, statErr := os.Lstat(path); statErr == nil {
		if strings.TrimSpace(gitOutput(ctx, filepath.Dir(path), "rev-parse", "--is-inside-work-tree")) == "true" {
			return fmt.Errorf("keys init: %s is inside a git work tree; move it out (or set PROOFBOUND_KEY to a key outside any repository)", path)
		}
		priv, err := pbwarranty.LoadKey(path)
		if err != nil {
			return err
		}
		pub, existing = priv.Public().(ed25519.PublicKey), true
	} else if pub, err = pbwarranty.InitKey(path); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(pubPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(pubPath, []byte(pbwarranty.PubLine(pub)), 0o644); err != nil {
		return err
	}
	if err := upgradeGitignore(ctx, output, root); err != nil {
		return err
	}
	private := "private %s (never commit it)\n"
	if existing {
		private = "private %s (this machine's existing key, reused; never commit it)\n"
		if os.Getenv("PROOFBOUND_KEY") != "" {
			private = "private %s (the existing key from $PROOFBOUND_KEY, reused; never commit it)\n"
		}
	}
	_, err = fmt.Fprintf(output, "key %s\n"+private+"public %s (commit it: it declares the key for this repository)\n", pbwarranty.Fingerprint(pub), path, pubPath)
	return err
}

// claimedChange is the one `Intent: sdd:<name>` claim in the commit's message.
func claimedChange(ctx context.Context, root, sha string) (string, error) {
	var names []string
	for _, line := range strings.Split(gitOutput(ctx, root, "log", "-1", "--format=%B", sha), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "Intent: sdd:"); ok {
			names = append(names, strings.TrimSpace(v))
		}
	}
	if len(names) != 1 {
		return "", fmt.Errorf("warranty: commit %s must claim exactly one sdd change (found %d)", sha, len(names))
	}
	return names[0], nil
}

// warrantyBody assembles the body from ledgered events only: the commit's one bound sdd change
// intent, its targeted requirements, and the latest revision of every review and verdict artifact
// that binds to them, which are the records the readiness gate counted.
func warrantyBody(ctx context.Context, ledger *store.Store, sha string) (pbwarranty.Body, error) {
	var commit *connectorgit.Commit
	changes := map[string]connectorintent.ChangeIntent{}
	requirements := map[string]connectorintent.Requirement{}
	verdicts := map[string]reviews.ObligationVerdict{}
	reviewsByPath := map[string]reviews.RequirementReview{}
	var order []string
	err := ledger.ReadEvents(ctx, store.Filter{}, func(record store.Record) error {
		e := record.Event
		switch {
		case e.Source == core.SourceGit && e.Kind == core.KindCommitRecorded && e.NativeID == sha:
			commit = &connectorgit.Commit{}
			return json.Unmarshal(e.Payload, commit)
		case e.Source == core.SourceIntentSDD && e.Kind == core.KindChangeIntent:
			var ci connectorintent.ChangeIntent
			if err := json.Unmarshal(e.Payload, &ci); err != nil {
				return err
			}
			changes[ci.IntentID+"@"+ci.ArtifactSHA256] = ci
		case e.Source == core.SourceIntentSDD && e.Kind == core.KindRequirement:
			var r connectorintent.Requirement
			if err := json.Unmarshal(e.Payload, &r); err != nil {
				return err
			}
			requirements[r.RequirementID+"@"+r.ArtifactSHA256] = r
		case e.Source == core.SourceReviews && e.Kind == core.KindReviewVerdict:
			var head struct {
				Schema string `json:"schema"`
			}
			if json.Unmarshal(e.Payload, &head) != nil || head.Schema != "proofbound.obligation-verdict.v2" {
				return nil
			}
			var v reviews.ObligationVerdict
			if err := json.Unmarshal(e.Payload, &v); err != nil {
				return err
			}
			if _, seen := verdicts[v.ArtifactPath]; !seen {
				order = append(order, "v"+v.ArtifactPath)
			}
			verdicts[v.ArtifactPath] = v
		case e.Source == core.SourceReviews && e.Kind == core.KindRequirementReview:
			var r reviews.RequirementReview
			if err := json.Unmarshal(e.Payload, &r); err != nil {
				return err
			}
			if _, seen := reviewsByPath[r.ArtifactPath]; !seen {
				order = append(order, "r"+r.ArtifactPath)
			}
			reviewsByPath[r.ArtifactPath] = r
		}
		return nil
	})
	if err != nil {
		return pbwarranty.Body{}, err
	}
	if commit == nil {
		return pbwarranty.Body{}, fmt.Errorf("warranty: commit %s is not in the ledger; run `proofbound sync all`", sha)
	}
	var bound []connectorgit.IntentRef
	for _, ref := range commit.IntentRefs {
		if ref.Provider == "sdd" {
			bound = append(bound, ref)
		}
	}
	if len(bound) != 1 {
		return pbwarranty.Body{}, fmt.Errorf("warranty: commit %s binds %d sdd changes; slice 1 warrants exactly one", sha, len(bound))
	}
	ci, ok := changes[bound[0].RecordID+"@"+bound[0].ArtifactSHA256]
	if !ok {
		return pbwarranty.Body{}, fmt.Errorf("warranty: change intent %s is not in the ledger", bound[0].RecordID)
	}
	body := pbwarranty.Body{Schema: pbwarranty.Schema, Commit: sha, ChangeIntent: ci, Requirements: []connectorintent.Requirement{}, Reviews: []reviews.RequirementReview{}, Verdicts: []reviews.ObligationVerdict{}}
	targeted := map[string]bool{}
	for _, t := range ci.Targets {
		k := t.RecordID + "@" + t.ArtifactSHA256
		r, ok := requirements[k]
		if !ok {
			return pbwarranty.Body{}, fmt.Errorf("warranty: requirement %s is not in the ledger", t.RecordID)
		}
		targeted[k] = true
		body.Requirements = append(body.Requirements, r)
	}
	for _, o := range order {
		if o[0] == 'v' {
			v := verdicts[o[1:]]
			if v.ReviewedCommit == sha && v.ChangeIntent.RecordID == ci.IntentID && v.ChangeIntent.ArtifactSHA256 == ci.ArtifactSHA256 {
				body.Verdicts = append(body.Verdicts, v)
			}
		} else {
			r := reviewsByPath[o[1:]]
			if targeted[r.Requirement.RecordID+"@"+r.Requirement.ArtifactSHA256] {
				body.Reviews = append(body.Reviews, r)
			}
		}
	}
	return body, nil
}

// warrantyExport writes a signed warranty for a commit whose readiness gate is PASS, after verifying
// it against this repository exactly as a recipient would; it never writes one that would not
// verify (W-INV-2).
func warrantyExport(ctx context.Context, root string, ledger *store.Store, arg, out, base string, output io.Writer) error {
	sha, err := resolveClaimingCommit(ctx, root, arg, output)
	if err != nil {
		return err
	}
	// W-INV-2 amended (signed-reviews-spec §2): once the gate says PASS, export refuses what `check`
	// would BLOCK under CLI-INV-98, with the same reason, judged over the pull request's range
	// (exportBase), before it signs anything.
	from, err := exportBase(ctx, root, sha, base)
	if err != nil {
		return err
	}
	signed := func() error {
		why, err := exportSignedReviewsReason(ctx, root, ledger, sha, from)
		if err == nil && why == "" && from != "" {
			// A `required` change's acceptance, with check's reason (CLI-INV-119).
			why, err = exportAcceptanceReason(ctx, root, ledger, sha, from)
		}
		if err == nil && why == "" {
			// Production truth (P11 §4.5, review H1): never warrant what check blocks in production.
			why = productionExportReason(withProdOwners(ctx, ledger), root, sha)
		}
		if err == nil && why != "" {
			err = fmt.Errorf("warranty: %s", why)
		}
		return err
	}
	data, body, _, unreviewed, err := buildWarrantyAfter(ctx, root, ledger, sha, signed, from)
	if err != nil {
		return err
	}
	if unreviewed != nil {
		if _, werr := fmt.Fprintf(output, "warning: %v; it will verify UNREVIEWED until every named reviewer's records are signed\n", unreviewed); werr != nil {
			return werr
		}
	}
	parsed, err := pbwarranty.Parse(data)
	if err != nil {
		return err
	}
	if out == "" {
		out = "warranty-" + sha[:12] + ".json"
	}
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("warranty: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(out)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	pub, _ := parsed.PublicKey()
	_, err = fmt.Fprintf(output, "warranty %s commit=%s change=sdd:%s key=%s obligations=%d\n", out, sha, body.ChangeName, pbwarranty.Fingerprint(pub), countTargets(body))
	return err
}

// buildWarranty signs and self-verifies the warranty of a PASS commit (W-INV-2 amended): it returns the
// file bytes, the body, the proven reviewers, and a non-nil unreviewed error when the result is
// UNREVIEWED; any other failure is err, and nothing is returned to write.
func buildWarranty(ctx context.Context, root string, ledger *store.Store, sha string) ([]byte, pbwarranty.Body, []pbwarranty.ProvenReviewer, error, error) {
	return buildWarrantyAfter(ctx, root, ledger, sha, nil)
}

// buildWarrantyAfter is buildWarranty with passed, when given, run once the gate says PASS: its
// error stops the build (W-INV-2 amended).
func buildWarrantyAfter(ctx context.Context, root string, ledger *store.Store, sha string, passed func() error, accBase ...string) ([]byte, pbwarranty.Body, []pbwarranty.ProvenReviewer, error, error) {
	var none pbwarranty.Body
	gateID := "ready-" + sha[:12]
	definitions, err := gates.LoadDir(filepath.Join(root, "gates"))
	if err != nil {
		return nil, none, nil, nil, err
	}
	var gate *gates.Definition
	for i := range definitions {
		if definitions[i].ID == gateID && definitions[i].Rule == "intent-delivery-readiness" && definitions[i].ScopeCommit == sha {
			gate = &definitions[i]
		}
	}
	if gate == nil {
		return nil, none, nil, nil, fmt.Errorf("warranty: no readiness gate gates/%s.yaml; review and seal the commit first", gateID)
	}
	result, err := gates.Evaluate(ctx, ledger, *gate)
	if err != nil {
		return nil, none, nil, nil, err
	}
	if result.State != gates.StatePass {
		return nil, none, nil, nil, fmt.Errorf("warranty: gate %s is %s (%s); only a PASS commit can be warranted", gateID, result.State, result.Reason)
	}
	if passed != nil {
		if err := passed(); err != nil {
			return nil, none, nil, nil, err
		}
	}
	body, err := warrantyBody(ctx, ledger, sha)
	if err != nil {
		return nil, none, nil, nil, err
	}
	// The ledger keeps every review ever synced, including one sealed on a branch that was later
	// abandoned; a warranty cites only those committed at HEAD (CLI-INV-64), which are the only ones
	// a recipient's clone can hold. Coverage is still enforced by the verification below.
	body.Reviews = reviewsAtHead(ctx, root, body.Reviews)
	if body.ChangeName, err = claimedChange(ctx, root, sha); err != nil {
		return nil, none, nil, nil, err
	}
	// v2 (W-INV-14): the review's AREA and TESTS records and, for a review of the whole change, its
	// PROV and FIXFWD records and what it covers; a body with none stays v1, byte for byte.
	if err := warrantyV2Fields(ctx, root, sha, &body); err != nil {
		return nil, none, nil, nil, err
	}
	// v3 (W-INV-16, CLI-INV-155): a body citing a fast-lane review names every review's kind.
	if err := warrantyV3Fields(ctx, root, &body); err != nil {
		return nil, none, nil, nil, err
	}
	// CLI-INV-120: the change's acceptance is cited in its newest commit's own warranty, only when
	// every promise is accepted; judged over accBase..HEAD.
	if len(accBase) == 1 && accBase[0] != "" {
		if err := citeAcceptance(ctx, root, ledger, accBase[0], sha, &body); err != nil {
			return nil, none, nil, nil, err
		}
	}
	body.IssuedAt = time.Now().UTC().Format(time.RFC3339)
	body.RepositoryHint = strings.TrimSpace(gitOutput(ctx, root, "remote", "get-url", "origin"))
	key, err := loadSigningKey(ctx) // the browser's acting key, else the machine's (CLI-INV-131)
	if err != nil {
		return nil, none, nil, nil, err
	}
	// CLI-INV-129: the issuer is the name the signing key is declared under, never git's user.name.
	if body.Issuer, err = issuerOf(ctx, root, key); err != nil {
		return nil, none, nil, nil, err
	}
	data, err := pbwarranty.Sign(body, key)
	if err != nil {
		return nil, none, nil, nil, err
	}
	parsed, err := pbwarranty.Parse(data)
	if err != nil {
		return nil, none, nil, nil, err
	}
	proven, err := verifyWarranty(ctx, parsed, root, "")
	if errors.Is(err, pbwarranty.ErrUnreviewed) {
		return data, body, proven, err, nil
	}
	if err != nil {
		return nil, none, nil, nil, fmt.Errorf("warranty: would not verify against this repository: %v", err)
	}
	return data, body, proven, nil, nil
}

func countTargets(b pbwarranty.Body) int {
	n := 0
	for _, t := range b.ChangeIntent.Targets {
		n += len(t.ObligationIDs)
	}
	return n
}

// warrantyVerify prints exactly one verdict line and returns its exit code: 0 VALID, 2 UNVERIFIED
// (no --repo), 3 UNREVIEWED (a named reviewer has not signed), 1 INVALID (warranty SPEC §1).
func warrantyVerify(ctx context.Context, file, repo, trustKey string, output io.Writer) int {
	data, err := os.ReadFile(file)
	if err != nil {
		fmt.Fprintf(output, "INVALID: %v\n", err)
		return 1
	}
	f, err := pbwarranty.Parse(data)
	if err != nil {
		fmt.Fprintf(output, "INVALID: %v\n", err)
		return 1
	}
	fpr := "?"
	if pub, err := f.PublicKey(); err == nil {
		fpr = pbwarranty.Fingerprint(pub)
	}
	switch proven, err := verifyWarranty(ctx, f, repo, trustKey); {
	case err == nil:
		names := make([]string, 0, len(proven))
		for _, p := range proven {
			names = append(names, p.Name+":"+p.Fingerprint)
		}
		// A v3 warranty names each review's kind (W-INV-16); v1 and v2 hold only a person's reviews and
		// print as before.
		kinds := ""
		if f.Body.Schema == pbwarranty.SchemaV3 {
			kinds = " kinds=" + kindWords(f.Body)
		}
		fmt.Fprintf(output, "VALID key=%s commit=%s change=sdd:%s obligations=%d reviewers=%s%s%s%s\n", fpr, f.Body.Commit, f.Body.ChangeName, countTargets(f.Body), strings.Join(names, ","), kinds, acceptedBy(ctx, repo, f.Body), issuerWords(ctx, repo, f))
		return 0
	case errors.Is(err, pbwarranty.ErrUnverified):
		fmt.Fprintf(output, "UNVERIFIED key=%s: %v\n", fpr, err)
		return 2
	case errors.Is(err, pbwarranty.ErrUnreviewed):
		fmt.Fprintf(output, "UNREVIEWED key=%s: %v%s\n", fpr, err, issuerWords(ctx, repo, f))
		return 3
	default:
		fmt.Fprintf(output, "INVALID: %v\n", err)
		return 1
	}
}

// warrantyCosign adds the local key's cosignature to a warranty (option B, CLI-INV-27): the file must
// verify VALID or UNREVIEWED against this repository, the key must be the declared key of a reviewer
// the body names, and the result must still verify VALID or UNREVIEWED; it never writes a partial file.
func warrantyCosign(ctx context.Context, root, file, out string, output io.Writer) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("cosign: %w", err)
	}
	f, err := pbwarranty.Parse(data)
	if err != nil {
		return fmt.Errorf("cosign: %w", err)
	}
	if _, err := verifyWarranty(ctx, f, root, ""); err != nil && !errors.Is(err, pbwarranty.ErrUnreviewed) {
		return fmt.Errorf("cosign: the warranty does not verify against this repository: %v", err)
	}
	keyPath, err := pbwarranty.KeyPath()
	if err != nil {
		return err
	}
	key, err := pbwarranty.LoadKey(keyPath)
	if err != nil {
		return err
	}
	pub := key.Public().(ed25519.PublicKey)
	reviewer := ""
	for _, name := range bodyReviewers(f.Body) {
		declared, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(pbwarranty.KeysDir), pbwarranty.KeyName(name)+".pub"))
		if err == nil && string(declared) == pbwarranty.PubLine(pub) {
			reviewer = name
		}
	}
	if reviewer == "" {
		return fmt.Errorf("cosign: key %s is not the declared key of a reviewer of this warranty (%s)", pbwarranty.Fingerprint(pub), strings.Join(bodyReviewers(f.Body), ", "))
	}
	signed, err := pbwarranty.Cosign(data, key)
	if err != nil {
		return err
	}
	again, err := pbwarranty.Parse(signed)
	if err != nil {
		return err
	}
	result := "VALID"
	if _, err := verifyWarranty(ctx, again, root, ""); errors.Is(err, pbwarranty.ErrUnreviewed) {
		result = "UNREVIEWED (another reviewer has not signed)"
	} else if err != nil {
		return fmt.Errorf("cosign: the cosigned warranty would not verify: %v", err)
	}
	if out == "" {
		out = file
		tmp, err := os.CreateTemp(filepath.Dir(file), ".warranty-cosign-*")
		if err != nil {
			return err
		}
		if _, err := tmp.Write(signed); err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
			return err
		}
		if err := tmp.Close(); err != nil {
			os.Remove(tmp.Name())
			return err
		}
		if err := os.Rename(tmp.Name(), file); err != nil {
			os.Remove(tmp.Name())
			return err
		}
	} else if err := writeExclusive(out, signed); err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "cosigned %s reviewer=%s key=%s now=%s\n", out, reviewer, pbwarranty.Fingerprint(pub), result)
	return err
}

func bodyReviewers(b pbwarranty.Body) []string {
	seen := map[string]bool{}
	var names []string
	for _, r := range b.Reviews {
		if !seen[r.DeclaredReviewer] {
			seen[r.DeclaredReviewer] = true
			names = append(names, r.DeclaredReviewer)
		}
	}
	for _, v := range b.Verdicts {
		if !seen[v.DeclaredReviewer] {
			seen[v.DeclaredReviewer] = true
			names = append(names, v.DeclaredReviewer)
		}
	}
	return names
}

func writeExclusive(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	return f.Close()
}

// reviewsAtHead keeps the requirement reviews whose artifact is a regular file committed at HEAD.
func reviewsAtHead(ctx context.Context, root string, all []reviews.RequirementReview) []reviews.RequirementReview {
	kept := []reviews.RequirementReview{}
	for _, r := range all {
		out := gitOutput(ctx, root, "ls-tree", "-z", "HEAD", "--", r.ArtifactPath)
		meta, path, ok := strings.Cut(strings.TrimSuffix(out, "\x00"), "\t")
		if !ok || path != r.ArtifactPath || strings.Contains(path, "\x00") {
			continue
		}
		if f := strings.Fields(meta); len(f) == 3 && f[1] == "blob" && (f[0] == "100644" || f[0] == "100755") {
			kept = append(kept, r)
		}
	}
	return kept
}

// issuerWords is W-INV-15 on a verify line: " issuer=<name>", then " issuer_unconfirmed" when the
// clone does not declare the signing key under that name; nothing when the warranty names none.
func issuerWords(ctx context.Context, repo string, f pbwarranty.File) string {
	if f.Body.Issuer == "" {
		return ""
	}
	out := " issuer=" + printableUnit(f.Body.Issuer)
	if !pbwarranty.IssuerConfirmed(ctx, repo, f) {
		out += " issuer_unconfirmed"
	}
	return out
}

// warrantyV3Fields makes a body that cites a fast-lane verdict v3 (W-INV-16): every cited review and
// verdict gets its kind, a fast-lane one its verifier key, family and FL record (by digest, at HEAD).
// A body citing none keeps its v1 or v2 form, byte for byte.
func warrantyV3Fields(ctx context.Context, root string, b *pbwarranty.Body) error {
	// P12 (W-INV-18): a covered agent-signed commit's declared model also makes the body v3.
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return err
	}
	b.Models = warrantyModels(ctx, root, head, *b)
	fast := false
	for _, v := range b.Verdicts {
		fast = fast || isVerifierKey(pbwarranty.KeyName(v.DeclaredReviewer))
	}
	for _, r := range b.Reviews {
		fast = fast || isVerifierKey(pbwarranty.KeyName(r.DeclaredReviewer))
	}
	if !fast && b.Models == nil {
		return nil
	}
	rel := fastLaneRecordPath(b.Commit)
	var data []byte
	var fields map[string]string
	// P13 (W-INV-19, r2 H1): an fl- verdict beside the commit's LOCK record is a lock verdict.
	lockRel := lockRecordPath(b.Commit)
	lockData := headBlob(ctx, root, head, lockRel)
	var lockEntries []pbwarranty.LockEntry
	if fast && lockData != nil {
		if headBlob(ctx, root, head, rel) != nil {
			return fmt.Errorf("warranty: both %s and %s name %s; a commit has one or the other", lockRel, rel, b.Commit[:12])
		}
		lf, err := verifyRecord(lockData, lockReviewSchema, declaredKeys(ctx, root, head))
		if err != nil {
			return fmt.Errorf("warranty: %s does not verify: %v", lockRel, err)
		}
		if lockEntries, err = lockEntriesOf(lf); err != nil {
			return fmt.Errorf("warranty: %s: %v", lockRel, err)
		}
		fast = false
	}
	if fast {
		data = headBlob(ctx, root, head, rel)
		if data == nil {
			return fmt.Errorf("warranty: a fast-lane verdict of %s has no %s at HEAD", b.Commit[:12], rel)
		}
		if fields, err = verifyRecord(data, fastLaneRecordSchema, declaredKeys(ctx, root, head)); err != nil {
			return fmt.Errorf("warranty: %s does not verify: %v", rel, err)
		}
	}
	b.Kinds = nil
	add := func(path, reviewer string) {
		k := pbwarranty.ReviewKind{Artifact: path, Kind: pbwarranty.KindPerson}
		if name := pbwarranty.KeyName(reviewer); isVerifierKey(name) && lockEntries != nil {
			k = pbwarranty.ReviewKind{Artifact: path, Kind: pbwarranty.KindLock, VerifierKey: name, LockRecord: &pbwarranty.RecordRef{Path: lockRel, SHA256: sha256Hex(lockData)}, Locks: lockEntries}
		} else if isVerifierKey(name) {
			k = pbwarranty.ReviewKind{Artifact: path, Kind: pbwarranty.KindFastLane, VerifierKey: name, Family: fields["family"], FLRecord: &pbwarranty.RecordRef{Path: rel, SHA256: sha256Hex(data)}, Precedents: flPrecedentIDs(fields), Model: fields["model"]}
		}
		b.Kinds = append(b.Kinds, k)
	}
	for _, r := range b.Reviews {
		add(r.ArtifactPath, r.DeclaredReviewer)
	}
	for _, v := range b.Verdicts {
		add(v.ArtifactPath, v.DeclaredReviewer)
	}
	sort.Slice(b.Kinds, func(i, j int) bool { return b.Kinds[i].Artifact < b.Kinds[j].Artifact })
	b.Schema = pbwarranty.SchemaV3
	return nil
}

// warrantyKindsProblem is what verification against a clone adds for a v3 body (W-INV-16): each
// fast-lane kind's FL record is at HEAD with its digest, verifies against HEAD's keys, names the
// warranted commit and is by the kind's verifier key with its family.
func warrantyKindsProblem(ctx context.Context, repo string, b pbwarranty.Body) string {
	head, err := resolveCommit(ctx, repo, "HEAD")
	if err != nil {
		return "clone has no HEAD commit"
	}
	for _, k := range b.Kinds {
		if k.Kind == pbwarranty.KindLock {
			if why := lockKindProblem(ctx, repo, head, b.Commit, k); why != "" {
				return why
			}
			continue
		}
		if k.Kind != pbwarranty.KindFastLane {
			continue
		}
		data := headBlob(ctx, repo, head, k.FLRecord.Path)
		switch {
		case data == nil:
			return "the fast-lane record " + printableUnit(k.FLRecord.Path) + " is not at HEAD"
		case sha256Hex(data) != k.FLRecord.SHA256:
			return "the fast-lane record " + k.FLRecord.Path + " differs at HEAD"
		case k.FLRecord.Path != fastLaneRecordPath(b.Commit):
			return "the fast-lane record " + k.FLRecord.Path + " is not this commit's"
		}
		fields, err := verifyRecord(data, fastLaneRecordSchema, declaredKeys(ctx, repo, head))
		if err != nil {
			return "the fast-lane record " + k.FLRecord.Path + " does not verify: " + err.Error()
		}
		if fields["commit"] != b.Commit || fields["by"] != k.VerifierKey || fields["family"] != k.Family {
			return "the fast-lane record " + k.FLRecord.Path + " does not name this commit, verifier and family"
		}
		if strings.Join(flPrecedentIDs(fields), ",") != strings.Join(k.Precedents, ",") {
			return "the fast-lane record " + k.FLRecord.Path + " does not name the precedents the warranty lists"
		}
		if fields["model"] != k.Model {
			return "the fast-lane record " + k.FLRecord.Path + " names another model than the warranty"
		}
	}
	if b.Schema == pbwarranty.SchemaV3 {
		// W-INV-18: exactly the covered agent-signed commits' declarations, as the clone holds them.
		want, _ := json.Marshal(warrantyModels(ctx, repo, head, b))
		got, _ := json.Marshal(b.Models)
		if string(want) != string(got) {
			return "the warranty's models are not the declarations of its covered agent-signed commits in this clone"
		}
	}
	return ""
}

// warrantyModels is W-INV-18's list: one entry per covered commit (the warranted one and any it
// covers) that an ag- key signed, verified at head, with a well-formed Model: trailer; family is
// modelOf over the effective table at the exported commit. Nil when there is none.
func warrantyModels(ctx context.Context, root, head string, b pbwarranty.Body) []pbwarranty.ModelEntry {
	sigs := historySignatures(ctx, root, head)
	table := builtinModelTable()
	if p, found, err := fastLanePolicyAt(ctx, root, b.Commit); found && err == nil {
		table = p.modelTable()
	}
	covered := append([]string{b.Commit}, b.Covers...)
	sort.Strings(covered)
	var out []pbwarranty.ModelEntry
	for i, c := range covered {
		if i > 0 && covered[i-1] == c {
			continue
		}
		if s := sigs[c]; s[0] != sigVerified || !strings.HasPrefix(s[1], "ag-") {
			continue // an unsigned commit's trailer is never in it
		}
		value, n, _, _ := modelTrailer(gitOutput(ctx, root, "log", "-1", "--format=%B", c))
		ids := declaredIDs(value)
		if n != 1 || ids == nil {
			continue
		}
		out = append(out, pbwarranty.ModelEntry{Commit: c, IDs: ids, Family: modelOf(value, table, true).Family, Source: pbwarranty.ModelSourceDeclared})
	}
	return out
}

// declaredIDs is a Model: value's IDs, lowercased, sorted and unique; nil unless 1 to 8 IDs, each
// in the grammar.
func declaredIDs(value string) []string {
	parts := strings.Split(value, ",")
	if strings.TrimSpace(value) == "" || len(parts) > 8 {
		return nil
	}
	seen := map[string]bool{}
	var ids []string
	for _, p := range parts {
		id := strings.ToLower(strings.TrimSpace(p))
		if !modelIDRE.MatchString(id) {
			return nil
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// kindWords is the verify line's kinds: each cited review's id and kind (a v1 or v2 body's by its
// reviewer's key prefix), so a buyer sees which promises no person read.
func kindWords(b pbwarranty.Body) string {
	var out []string
	for _, r := range b.Reviews {
		out = append(out, r.ReviewID+":"+pbwarranty.KindOf(b, r.ArtifactPath, r.DeclaredReviewer))
	}
	for _, v := range b.Verdicts {
		w := v.VerdictID + ":" + pbwarranty.KindOf(b, v.ArtifactPath, v.DeclaredReviewer)
		if w == v.VerdictID+":"+pbwarranty.KindLock {
			for _, k := range b.Kinds {
				if k.Artifact == v.ArtifactPath {
					var ls []string
					for _, l := range k.Locks {
						ls = append(ls, fmt.Sprintf("%s %d%%", l.Name, l.PowerPercent))
					}
					w += "(" + printableUnit(k.VerifierKey) + "; behavior lock " + printableUnit(strings.Join(ls, ", ")) + "; no person read the code)"
				}
			}
		}
		if w == v.VerdictID+":"+pbwarranty.KindFastLane {
			w += "(" + printableUnit(pbwarranty.KeyName(v.DeclaredReviewer))
			for _, k := range b.Kinds {
				if k.Artifact == v.ArtifactPath && k.Model != "" {
					w += "; model " + printableUnit(k.Model)
				}
				if k.Artifact == v.ArtifactPath && len(k.Precedents) > 0 {
					w += "; precedents " + printableUnit(strings.Join(k.Precedents, " "))
				}
			}
			w += ")"
		}
		out = append(out, w)
	}
	words := strings.Join(out, ",")
	// W-INV-18: each covered agent commit's model, as its signed commit declares it.
	var ms []string
	for _, m := range b.Models {
		w := m.Commit[:12] + ":" + strings.Join(m.IDs, "+")
		if m.Family != "" {
			w += "(" + m.Family + ")"
		}
		ms = append(ms, w+"/"+m.Source)
	}
	if len(ms) > 0 {
		words += " models=" + strings.Join(ms, ",")
	}
	return words
}

// lockEntriesOf is a LOCK record's locks as a warranty names them (W-INV-19): every one HELD.
func lockEntriesOf(fields map[string]string) ([]pbwarranty.LockEntry, error) {
	var locks []lockResult
	if json.Unmarshal([]byte(fields["locks"]), &locks) != nil || len(locks) == 0 {
		return nil, fmt.Errorf("its locks are unreadable")
	}
	var out []pbwarranty.LockEntry
	for _, l := range locks {
		if l.Result != lockHeld {
			return nil, fmt.Errorf("behavior lock %s is %s, not HELD", printableUnit(l.Name), printableUnit(l.Result))
		}
		out = append(out, pbwarranty.LockEntry{Name: l.Name, FrozenSHA256: l.FrozenSHA256, PowerPercent: l.PowerPercent, FloorPercent: l.FloorPercent})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// lockKindProblem is W-INV-19's clone check for a `lock` kind: the LOCK record at HEAD with its
// digest, verifying, by the kind's key and naming exactly its locks; and rules 1–3 and the seed worked
// out again in the clone, so a changed frozen input or other code is refused. Rule 4 reads the record,
// which a clone verification has not: the export judged it.
func lockKindProblem(ctx context.Context, repo, head, x string, k pbwarranty.ReviewKind) string {
	rel := k.LockRecord.Path
	data := headBlob(ctx, repo, head, rel)
	switch {
	case rel != lockRecordPath(x):
		return "the LOCK record " + printableUnit(rel) + " is not this commit's"
	case data == nil:
		return "the LOCK record " + printableUnit(rel) + " is not at HEAD"
	case sha256Hex(data) != k.LockRecord.SHA256:
		return "the LOCK record " + rel + " differs at HEAD"
	}
	keys := declaredKeys(ctx, repo, head)
	fields, err := verifyRecord(data, lockReviewSchema, keys)
	if err != nil {
		return "the LOCK record " + rel + " does not verify: " + err.Error()
	}
	entries, err := lockEntriesOf(fields)
	if err != nil || fields["commit"] != x || fields["by"] != k.VerifierKey {
		return "the LOCK record " + rel + " does not name this commit and verifier with every lock held"
	}
	want, _ := json.Marshal(entries)
	got, _ := json.Marshal(k.Locks)
	if string(want) != string(got) {
		return "the LOCK record " + rel + " names other locks than the warranty"
	}
	j := lockRulesGit(ctx, repo, x, "")
	if j.Why != "" {
		return "the behavior lock does not apply in this clone: " + j.Why
	}
	if len(j.Locks) != len(entries) {
		return "the behavior locks that apply in this clone are not the warranty's"
	}
	for i, l := range j.Locks {
		if l.Name != entries[i].Name || l.FrozenSHA != entries[i].FrozenSHA256 {
			return "behavior lock " + l.Name + "'s frozen inputs in this clone are not the ones the warranty names"
		}
	}
	seed, err := hex.DecodeString(fields["seed"])
	if err != nil || fields["tree"] != j.Tree || keys[k.VerifierKey] == nil || !ed25519.Verify(keys[k.VerifierKey], lockSeedMessage(j.Tree, j.Locks), seed) {
		return "the LOCK record " + rel + " did not judge the code this clone holds"
	}
	return ""
}
