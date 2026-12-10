// Package warranty is the portable signed warranty of R3 slice 1 (SPEC.md): a file that says a
// commit implements a spec change and was independently verified, signed by a key the repository
// declares, and checkable from a clone of the repository alone. It never opens a database (W-INV-7).
package warranty

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	"github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	"github.com/kamisrini/proofbound/kernel/internal/core"
)

// Schema names the file format; it is also the domain tag of the signed bytes.
const Schema = "proofbound.warranty.v1"

// SchemaV2 is the format of a warranty that cites the signed AREA-, TESTS-, PROV- and FIXFWD- records
// of its commit's review, and, for a review of the whole change, the commits it fixed forward
// (W-INV-14, docs/plans/fix-forward-spec.md §4, §12). A v1 body never carries those fields.
const SchemaV2 = "proofbound.warranty.v2"

// SchemaV3 adds each review's kind (W-INV-16, docs/plans/p9-fast-lane-spec.md §6): `person`, or
// `fast-lane` with the verifier key, its model family and its FL record, so a buyer sees which promises
// no person read. A v3 body may carry every v2 field; a v1 or v2 body never carries kinds.
const SchemaV3 = "proofbound.warranty.v3"

// Review kinds (W-INV-16).
const (
	KindPerson   = "person"
	KindFastLane = "fast-lane"
	// KindLock (W-INV-19, docs/plans/p13-runnable-behavior-locks-spec.md §5): a verdict an fl- key signed
	// because every behavior lock that applies held; no person read the code and no model ran.
	KindLock = "lock"
)

// LockEntry is one behavior lock a `lock` kind names (W-INV-19).
type LockEntry struct {
	Name         string `json:"name"`
	FrozenSHA256 string `json:"frozen_sha256"`
	PowerPercent int    `json:"power_percent"`
	FloorPercent int    `json:"floor_percent"`
}

var lockNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// ReviewKind is the kind of one cited review or verdict artifact. The kind follows from the reviewer's
// key name (an fl- key is a verifier's) and, for the fast lane, a verifying FL record: never from a
// field the signer chose (the CLI's verification against a clone checks the record).
type ReviewKind struct {
	Artifact    string     `json:"artifact"`
	Kind        string     `json:"kind"`
	VerifierKey string     `json:"verifier_key,omitempty"`
	Family      string     `json:"family,omitempty"`
	FLRecord    *RecordRef `json:"fl_record,omitempty"`
	// Precedents are the ids of the standing precedents the fast-lane unit used (W-INV-17), sorted
	// and unique; absent when it used none, and never on a person's review.
	Precedents []string `json:"precedents,omitempty"`
	// Model is the fast-lane verifier's reported model (W-INV-18); never on a person's review.
	Model string `json:"model,omitempty"`
	// LockRecord and Locks are a `lock` kind's LOCK record and its locks (W-INV-19); never on another kind.
	LockRecord *RecordRef  `json:"lock_record,omitempty"`
	Locks      []LockEntry `json:"locks,omitempty"`
}

// ModelEntry is one covered agent-signed commit's declared model (W-INV-18): its normalized IDs, the
// family they map to at the exported commit ("" when none or several), and where it came from.
type ModelEntry struct {
	Commit string   `json:"commit"`
	IDs    []string `json:"ids"`
	Family string   `json:"family"`
	Source string   `json:"source"`
}

// ModelSourceDeclared is the only source P12 records: a signed commit's Model: trailer.
const ModelSourceDeclared = "declared"

var (
	modelIDRE     = regexp.MustCompile(`^[a-z0-9._:/@\[\]-]{1,128}$`)
	modelFamilyRE = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
)

// precedentIDRE is a standing precedent's id (the CLI's `precedent set`).
var precedentIDRE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// RecordRef cites one committed record by path and the sha256 of its bytes.
type RecordRef struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Dropped is one promise of a covered commit's change-intent revision that the warranted commit's
// revision no longer holds (fix-forward-spec §1).
type Dropped struct {
	Commit      string `json:"commit"`
	Requirement string `json:"requirement"`
	Obligation  string `json:"obligation"`
}

// Body is everything the signature covers. Issuer, IssuedAt and RepositoryHint are signed but
// informational: the issuer is the signing key's declared name and a clone can confirm it (W-INV-15,
// IssuerConfirmed); nothing in a repository can confirm IssuedAt or RepositoryHint.
type Body struct {
	Schema         string                        `json:"schema"`
	Commit         string                        `json:"commit"`
	ChangeName     string                        `json:"change_name"`
	IssuedAt       string                        `json:"issued_at"`
	Issuer         string                        `json:"issuer"`
	RepositoryHint string                        `json:"repository_hint"`
	ChangeIntent   connectorintent.ChangeIntent  `json:"change_intent"`
	Requirements   []connectorintent.Requirement `json:"requirements"`
	Reviews        []reviews.RequirementReview   `json:"reviews"`
	Verdicts       []reviews.ObligationVerdict   `json:"verdicts"`
	// v2 only (W-INV-14): the commits a review of the whole change fixed forward, the promises it
	// dropped, its FIXFWD record, and every signed record of the review the body cites.
	Covers       []string    `json:"covers,omitempty"`
	Dropped      []Dropped   `json:"dropped,omitempty"`
	FixFwdRecord *RecordRef  `json:"fixfwd_record,omitempty"`
	Records      []RecordRef `json:"records,omitempty"`
	// v3 only (W-INV-16): one kind per cited review and verdict, sorted by artifact path.
	Kinds []ReviewKind `json:"kinds,omitempty"`
	// v3 only (W-INV-18): the declared model of every covered agent-signed commit that declares one,
	// sorted by commit and never empty.
	Models []ModelEntry `json:"models,omitempty"`
}

// Signature is the ed25519 public key and signature, both hex.
type Signature struct {
	Key string `json:"key"`
	Sig string `json:"sig"`
}

// File is a parsed warranty: its body, the exporter's signature, any reviewer cosignatures (option
// B, sorted by key), and the exact canonical bytes the signatures cover.
type File struct {
	Body         Body
	Signature    Signature
	Cosignatures []Signature
	canonical    []byte
}

// outerFile is the on-disk shape; cosignatures is omitted when there are none, so a file without
// them is byte-for-byte the slice 1 format.
type outerFile struct {
	Body         json.RawMessage `json:"body"`
	Signature    Signature       `json:"signature"`
	Cosignatures []Signature     `json:"cosignatures,omitempty"`
}

func marshalFile(canonical []byte, sig Signature, cosigs []Signature) ([]byte, error) {
	out, err := json.MarshalIndent(outerFile{canonical, sig, cosigs}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

var hexRE = regexp.MustCompile(`^[0-9a-f]+$`)

const maxCosignatures = 16

// validCosignatures enforces W-INV-11: exact hex sizes, sorted by key, no duplicates, and present only
// when non-empty (an explicit empty list is not the canonical form).
func validCosignatures(cosigs []Signature, present bool) error {
	if present && len(cosigs) == 0 {
		return errors.New("empty cosignatures")
	}
	if len(cosigs) > maxCosignatures {
		return fmt.Errorf("more than %d cosignatures", maxCosignatures)
	}
	for i, c := range cosigs {
		if len(c.Key) != 2*ed25519.PublicKeySize || len(c.Sig) != 2*ed25519.SignatureSize || !hexRE.MatchString(c.Key) || !hexRE.MatchString(c.Sig) {
			return errors.New("cosignature is not hex ed25519")
		}
		if i > 0 && cosigs[i-1].Key >= c.Key {
			return errors.New("cosignatures are not sorted and unique by key")
		}
	}
	return nil
}

var commitRE = regexp.MustCompile(`^[0-9a-f]{40}$`)

// signedBytes are the bytes the exporter signs: the body's schema as the domain tag, then the
// canonical body (for v1 exactly `Schema + "\n" + canonical`, as before).
func signedBytes(schema string, canonical []byte) []byte {
	return append([]byte(schema+"\n"), canonical...)
}

var hex64RE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// checkV2Fields enforces W-INV-14's shape: a v1 body carries no v2 field; in a v2 body, covers are
// sorted unique 40-hex shas and need a FIXFWD record, dropped names covered commits, and records are
// sorted unique paths with 64-hex digests.
func checkV2Fields(b Body) error {
	// W-INV-16 (code review M1): only a v3 body may cite a verifier's or an agent's review, because only
	// v3 names its kind; a v1 or v2 body would let its reader take it for a person's.
	if b.Schema == Schema || b.Schema == SchemaV2 {
		for _, name := range reviewersOf(b) {
			if k := KeyName(name); strings.HasPrefix(k, "fl-") || strings.HasPrefix(k, "ag-") {
				return fmt.Errorf("a %s body cites a review by %q, a verifier's or an agent's key; only %s names a review's kind", b.Schema, name, SchemaV3)
			}
		}
	}
	if b.Schema == Schema {
		if b.Covers != nil || b.Dropped != nil || b.FixFwdRecord != nil || b.Records != nil || b.Kinds != nil || b.Models != nil {
			return errors.New("a v1 body carries a v2 field")
		}
		return nil
	}
	switch b.Schema {
	case SchemaV2:
		if b.Kinds != nil || b.Models != nil {
			return errors.New("a v2 body carries kinds or models, v3 fields")
		}
	case SchemaV3:
		if err := checkKinds(b); err != nil {
			return err
		}
		if err := checkModels(b.Models); err != nil {
			return err
		}
	default:
		return fmt.Errorf("schema %q", b.Schema)
	}
	for i, c := range b.Covers {
		if !commitRE.MatchString(c) || (i > 0 && b.Covers[i-1] >= c) {
			return errors.New("covers is not a sorted list of unique 40-hex commits")
		}
	}
	if (len(b.Covers) > 0) != (b.FixFwdRecord != nil) || (b.Covers == nil && b.Dropped != nil) {
		return errors.New("covers, dropped and fixfwd_record go together")
	}
	covered := map[string]bool{}
	for _, c := range b.Covers {
		covered[c] = true
	}
	for _, d := range b.Dropped {
		if !covered[d.Commit] || d.Requirement == "" || d.Obligation == "" {
			return errors.New("a dropped promise names no covered commit")
		}
	}
	refs := append([]RecordRef{}, b.Records...)
	if b.FixFwdRecord != nil {
		refs = append(refs, *b.FixFwdRecord)
	}
	for _, r := range refs {
		if r.Path == "" || !hex64RE.MatchString(r.SHA256) {
			return errors.New("a cited record has no path or no sha256")
		}
	}
	for i := 1; i < len(b.Records); i++ {
		if b.Records[i-1].Path >= b.Records[i].Path {
			return errors.New("records are not sorted and unique by path")
		}
	}
	return nil
}

func canonicalBody(body Body) ([]byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return core.Canonicalize(raw)
}

// Fingerprint is the first 16 hex characters of the sha256 of the raw public key.
func Fingerprint(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:])[:16]
}

// Sign returns the warranty file bytes for body, signed by key.
func Sign(body Body, key ed25519.PrivateKey) ([]byte, error) {
	if err := checkV2Fields(body); err != nil {
		return nil, fmt.Errorf("warranty: %w", err)
	}
	canonical, err := canonicalBody(body)
	if err != nil {
		return nil, err
	}
	pub, ok := key.Public().(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("warranty: key is not ed25519")
	}
	return marshalFile(canonical, Signature{Key: hex.EncodeToString(pub), Sig: hex.EncodeToString(ed25519.Sign(key, signedBytes(body.Schema, canonical)))}, nil)
}

func strictDecode(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.More() {
		return errors.New("trailing data")
	}
	return nil
}

// Parse reads a warranty strictly (W-INV-1): duplicate keys, unknown fields, trailing data, or a
// body that does not round-trip to the same canonical bytes are all malformed.
func Parse(data []byte) (File, error) {
	if _, err := core.Canonicalize(data); err != nil {
		return File{}, fmt.Errorf("malformed: %w", err)
	}
	var outer outerFile
	if err := strictDecode(data, &outer); err != nil {
		return File{}, fmt.Errorf("malformed: %w", err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return File{}, fmt.Errorf("malformed: %w", err)
	}
	_, present := keys["cosignatures"]
	if err := validCosignatures(outer.Cosignatures, present); err != nil {
		return File{}, fmt.Errorf("malformed: %w", err)
	}
	var f File
	if err := strictDecode(outer.Body, &f.Body); err != nil {
		return File{}, fmt.Errorf("malformed: body: %w", err)
	}
	canonical, err := core.Canonicalize(outer.Body)
	if err != nil {
		return File{}, fmt.Errorf("malformed: body: %w", err)
	}
	again, err := canonicalBody(f.Body)
	if err != nil || !bytes.Equal(again, canonical) {
		return File{}, errors.New("malformed: body is not in canonical warranty form")
	}
	if err := checkV2Fields(f.Body); err != nil {
		return File{}, fmt.Errorf("malformed: %w", err)
	}
	f.Signature, f.Cosignatures, f.canonical = outer.Signature, outer.Cosignatures, canonical
	return f, nil
}

// PublicKey decodes the file's signing key.
func (f File) PublicKey() (ed25519.PublicKey, error) {
	raw, err := hex.DecodeString(f.Signature.Key)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, errors.New("signature: key is not a hex ed25519 public key")
	}
	return ed25519.PublicKey(raw), nil
}

// CheckSignature verifies the ed25519 signature over the domain-tagged canonical body.
func (f File) CheckSignature() error {
	pub, err := f.PublicKey()
	if err != nil {
		return err
	}
	sig, err := hex.DecodeString(f.Signature.Sig)
	if err != nil || len(sig) != ed25519.SignatureSize || !ed25519.Verify(pub, signedBytes(f.Body.Schema, f.canonical), sig) {
		return errors.New("signature")
	}
	return nil
}

func key(id, digest string) string { return id + "@" + digest }

// CheckRule re-runs the readiness rule on the body alone (W-INV-3, SPEC §5.3): every target
// obligation SATISFIED by a verdict for this commit and change revision, and VERIFIABLE by a review
// of that requirement revision; no reviewer is the requirement's declared owner.
func CheckRule(b Body) error {
	if !commitRE.MatchString(b.Commit) {
		return errors.New("commit is not 40 hex")
	}
	ci := b.ChangeIntent
	if len(ci.Targets) == 0 {
		return errors.New("change intent has no targets")
	}
	owners := map[string]string{}
	obligations := map[string]map[string]bool{}
	for _, r := range b.Requirements {
		k := key(r.RequirementID, r.ArtifactSHA256)
		if _, dup := owners[k]; dup {
			return fmt.Errorf("requirement %s listed twice", r.RequirementID)
		}
		owners[k] = r.DeclaredOwner
		obligations[k] = map[string]bool{}
		for _, o := range r.Obligations {
			obligations[k][o.ID] = true
		}
	}
	// Identity is KeyName (W-INV-3 amended, MVP step 3): no empty key name, no reviewer whose key
	// name is an owner's, and one spelling per key name.
	for _, owner := range owners {
		if KeyName(owner) == "" {
			return fmt.Errorf("owner %q has no usable key name", owner)
		}
	}
	spelling := map[string]string{}
	for _, name := range reviewersOf(b) {
		k := KeyName(name)
		if k == "" {
			return fmt.Errorf("reviewer %q has no usable key name", name)
		}
		if other, ok := spelling[k]; ok {
			return fmt.Errorf("reviewers %q and %q are one key name", other, name)
		}
		spelling[k] = name
	}
	targeted := map[string]bool{}
	for _, t := range ci.Targets {
		k := key(t.RecordID, t.ArtifactSHA256)
		if _, ok := owners[k]; !ok {
			return fmt.Errorf("target %s has no requirement in the warranty", t.RecordID)
		}
		targeted[k] = true
		for _, id := range t.ObligationIDs {
			if !obligations[k][id] {
				return fmt.Errorf("target obligation %s is not in requirement %s", id, t.RecordID)
			}
		}
	}
	for k := range owners {
		if !targeted[k] {
			return fmt.Errorf("requirement %s is not targeted by the change", k)
		}
	}
	satisfied, reviewed := map[string]bool{}, map[string]bool{}
	for _, v := range b.Verdicts {
		if v.ReviewedCommit != b.Commit {
			return fmt.Errorf("verdict %s is for commit %s, not %s", v.VerdictID, v.ReviewedCommit, b.Commit)
		}
		if v.ChangeIntent.RecordID != ci.IntentID || v.ChangeIntent.ArtifactSHA256 != ci.ArtifactSHA256 {
			return fmt.Errorf("verdict %s evaluates another change intent revision", v.VerdictID)
		}
		// W-INV-3 amended (needs-work-blocks-spec.md): a reviewer who recorded NEEDS_WORK did not
		// accept the change, whatever its obligations' outcomes.
		if v.Status != "ACCEPTABLE" {
			return fmt.Errorf("verdict %s is %s, not ACCEPTABLE", v.VerdictID, v.Status)
		}
		for _, o := range v.Obligations {
			k := key(o.RequirementID, o.ArtifactSHA256)
			owner, ok := owners[k]
			if !ok {
				return fmt.Errorf("verdict %s cites untargeted requirement %s", v.VerdictID, o.RequirementID)
			}
			if v.DeclaredReviewer == owner || KeyName(v.DeclaredReviewer) == KeyName(owner) {
				return fmt.Errorf("verdict %s reviewer %q is the declared owner", v.VerdictID, owner)
			}
			if o.Outcome == "SATISFIED" {
				satisfied[k+"#"+o.ObligationID] = true
			}
		}
	}
	for _, r := range b.Reviews {
		k := key(r.Requirement.RecordID, r.Requirement.ArtifactSHA256)
		owner, ok := owners[k]
		if !ok {
			return fmt.Errorf("review %s cites untargeted requirement %s", r.ReviewID, r.Requirement.RecordID)
		}
		if r.DeclaredReviewer == owner || KeyName(r.DeclaredReviewer) == KeyName(owner) {
			return fmt.Errorf("review %s reviewer %q is the declared owner", r.ReviewID, owner)
		}
		for _, o := range r.Outcomes {
			if o.Outcome == "VERIFIABLE" {
				reviewed[k+"#"+o.ObligationID] = true
			}
		}
	}
	var missing []string
	for _, t := range ci.Targets {
		k := key(t.RecordID, t.ArtifactSHA256)
		for _, id := range t.ObligationIDs {
			if !satisfied[k+"#"+id] {
				missing = append(missing, fmt.Sprintf("obligation %s of %s is not SATISFIED", id, t.RecordID))
			}
			if !reviewed[k+"#"+id] {
				missing = append(missing, fmt.Sprintf("obligation %s of %s is not reviewed VERIFIABLE", id, t.RecordID))
			}
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return errors.New(missing[0])
	}
	return nil
}

// checkKinds is W-INV-16's shape: exactly one kind per cited review and verdict artifact, sorted by
// artifact path; a person's kind names no verifier and its reviewer's key is no fl- or ag- key; a
// fast-lane kind names the reviewer's own fl- key, a family and the FL record with its digest.
func checkKinds(b Body) error {
	reviewer := map[string]string{}
	for _, r := range b.Reviews {
		reviewer[r.ArtifactPath] = r.DeclaredReviewer
	}
	for _, v := range b.Verdicts {
		reviewer[v.ArtifactPath] = v.DeclaredReviewer
	}
	if len(b.Kinds) != len(reviewer) {
		return errors.New("kinds do not name every cited review and verdict exactly once")
	}
	for i, k := range b.Kinds {
		who, ok := reviewer[k.Artifact]
		if !ok || (i > 0 && b.Kinds[i-1].Artifact >= k.Artifact) {
			return errors.New("kinds are not one per cited artifact, sorted by path")
		}
		name := KeyName(who)
		switch k.Kind {
		case KindPerson:
			if k.VerifierKey != "" || k.Family != "" || k.FLRecord != nil || k.Precedents != nil || k.Model != "" || k.LockRecord != nil || k.Locks != nil || strings.HasPrefix(name, "fl-") || strings.HasPrefix(name, "ag-") {
				return fmt.Errorf("%s is not a person's review", k.Artifact)
			}
		case KindFastLane:
			if k.VerifierKey != name || !strings.HasPrefix(name, "fl-") || k.Family == "" || k.FLRecord == nil || k.FLRecord.Path == "" || !hex64RE.MatchString(k.FLRecord.SHA256) || k.LockRecord != nil || k.Locks != nil {
				return fmt.Errorf("%s is not a fast-lane review by its verifier key", k.Artifact)
			}
			if k.Model != "" && !printableModel(k.Model) {
				return fmt.Errorf("%s names a model that is not printable text of at most 256 bytes", k.Artifact)
			}
			if k.Precedents != nil && len(k.Precedents) == 0 {
				return fmt.Errorf("%s names an empty precedent list", k.Artifact)
			}
			for i, id := range k.Precedents {
				if len(id) > 64 || !precedentIDRE.MatchString(id) || (i > 0 && k.Precedents[i-1] >= id) {
					return fmt.Errorf("%s names precedents that are not valid ids, sorted and unique", k.Artifact)
				}
			}
		case KindLock:
			if k.VerifierKey != name || !strings.HasPrefix(name, "fl-") || k.Family != "" || k.FLRecord != nil || k.Precedents != nil || k.Model != "" ||
				k.LockRecord == nil || !strings.HasPrefix(k.LockRecord.Path, "docs/verification/verdicts/LOCK-") || !hex64RE.MatchString(k.LockRecord.SHA256) || len(k.Locks) == 0 {
				return fmt.Errorf("%s is not a behavior lock's verdict by its verifier key with its LOCK record", k.Artifact)
			}
			for i, l := range k.Locks {
				if !lockNameRE.MatchString(l.Name) || (i > 0 && k.Locks[i-1].Name >= l.Name) || !hex64RE.MatchString(l.FrozenSHA256) ||
					l.FloorPercent < 50 || l.FloorPercent > 100 || l.PowerPercent < l.FloorPercent || l.PowerPercent > 100 {
					return fmt.Errorf("%s names locks that are not valid, sorted, unique and held at their floor", k.Artifact)
				}
			}
		default:
			return fmt.Errorf("%s has kind %q", k.Artifact, k.Kind)
		}
	}
	return nil
}

// KindOf is the kind a cited artifact's review has in b: from its v3 kinds when present, else from its
// reviewer's key name alone (a v1 or v2 body names no kind).
func KindOf(b Body, artifact, reviewer string) string {
	for _, k := range b.Kinds {
		if k.Artifact == artifact {
			return k.Kind
		}
	}
	if strings.HasPrefix(KeyName(reviewer), "fl-") {
		return KindFastLane
	}
	return KindPerson
}

// checkModels is W-INV-18's shape: absent, or a non-empty list sorted by unique 40-hex commit, each
// with 1 to 8 valid model IDs, a family name or "", and the source "declared".
func checkModels(ms []ModelEntry) error {
	if ms == nil {
		return nil
	}
	if len(ms) == 0 {
		return errors.New("models is an empty list")
	}
	for i, m := range ms {
		if !commitRE.MatchString(m.Commit) || (i > 0 && ms[i-1].Commit >= m.Commit) {
			return errors.New("models is not sorted by unique 40-hex commits")
		}
		if len(m.IDs) == 0 || len(m.IDs) > 8 {
			return fmt.Errorf("the model of %s names %d IDs, not 1 to 8", m.Commit, len(m.IDs))
		}
		for _, id := range m.IDs {
			if !modelIDRE.MatchString(id) {
				return fmt.Errorf("the model of %s names an invalid ID", m.Commit)
			}
		}
		if m.Family != "" && !modelFamilyRE.MatchString(m.Family) {
			return fmt.Errorf("the model of %s names an invalid family", m.Commit)
		}
		if m.Source != ModelSourceDeclared {
			return fmt.Errorf("the model of %s has source %q, not %q", m.Commit, m.Source, ModelSourceDeclared)
		}
	}
	return nil
}

// printableModel is a reported model a body may carry: non-empty printable ASCII, at most 256 bytes.
func printableModel(s string) bool {
	if len(s) > 256 {
		return false
	}
	for _, r := range s {
		if r < 0x20 || r > 0x7e {
			return false
		}
	}
	return true
}
