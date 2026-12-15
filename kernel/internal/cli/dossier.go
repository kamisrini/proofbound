package cli

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// The regulatory dossier (P17, docs/plans/p17-regulatory-dossier-spec.md, CLI-INV-204..209): the audit
// and the warranties of a range, arranged under the points of EU CRA Annex VII and of EU AI Act Annex
// IV and Art. 17(1), in a signed folder. It never says that a legal requirement is met.

const (
	dossierSchema     = "proofbound.dossier.v1"
	dossierDocSchema  = "proofbound.dossier-page.v1"
	dossierManifest   = "manifest.json"
	dossierPageFile   = "DOSSIER.md"
	dossierDocFile    = "dossier.json"
	dossierAuditFile  = "audit.json"
	dossierForAll     = "all"
	dossierMaxFile    = 64 << 20
	dossierDefaultDir = "dossier"
)

// The states of a point for a range (spec §2.2).
const (
	pointEvidence   = "evidence"
	pointExceptions = "only exceptions in this range"
	pointNone       = "no evidence in this range"
	pointNotOurs    = "not from Proofbound"
)

// dossierDenials are the only texts of ours that may use a banned word about the law (CLI-INV-206).
var dossierDenials = []string{
	"It does not say that any legal requirement is met.",
	"It is not legal advice, and it is not a statement that the product or its maker complies with any law.",
}

// dossierDoc is dossier.json; DOSSIER.md is written from it and from nothing else.
type dossierDoc struct {
	Schema     string             `json:"schema"`
	Base       string             `json:"base"`
	Head       string             `json:"head"`
	HeadDate   string             `json:"head_date"`
	For        string             `json:"for"`
	Version    string             `json:"version"`
	By         string             `json:"by"`
	Key        string             `json:"key"`
	At         string             `json:"at"`
	LawsAsOf   string             `json:"laws_as_of"`
	Limits     []string           `json:"limits"`
	Counts     dossierCounts      `json:"counts"`
	Laws       []dossierLaw       `json:"laws"`
	Points     []dossierPointView `json:"points"`
	Controls   []dossierControl   `json:"controls"`
	Exceptions []dossierException `json:"exceptions"`
	// Broken are the verified claims production truth says were not kept (P11, CLI-INV-173): check
	// blocks them, so the dossier counts them neither as verified nor as evidence.
	Broken []dossierBroken `json:"not_kept_in_production"`
}

type dossierBroken struct {
	Commit string `json:"commit"`
	Reason string `json:"reason"`
}

type dossierCounts struct {
	Commits        int `json:"commits"`
	Claims         int `json:"claims"`
	Verified       int `json:"verified"`
	ByPerson       int `json:"verified_by_person"`
	ByFastLane     int `json:"verified_with_fast_lane"`
	ByLock         int `json:"verified_with_behavior_lock"`
	FixedForward   int `json:"verified_by_later_review"`
	ExceptionsOpen int `json:"exceptions_open"`
	Exceptions     int `json:"exceptions"`
}

type dossierPointView struct {
	Law      string             `json:"law"`
	Ref      string             `json:"ref"`
	Asks     string             `json:"asks"`
	When     string             `json:"applies_when,omitempty"`
	State    string             `json:"state"`
	Controls []dossierPointLink `json:"controls"`
	Supply   string             `json:"maker_supplies"`
}

type dossierPointLink struct {
	ID       string `json:"id"`
	LooksFor string `json:"looks_for"`
}

// dossierControl is one control's answer, as audit.json gives it.
type dossierControl struct {
	ID       string `json:"id"`
	Question string `json:"question"`
	State    string `json:"state"`
	Count    string `json:"count"`
}

// dossierException is one exception, as audit.json gives it.
type dossierException struct {
	ID      string `json:"id"`
	Control string `json:"control"`
	Commit  string `json:"commit"`
	Text    string `json:"text"`
	Open    bool   `json:"open"`
	Outcome string `json:"outcome,omitempty"`
	By      string `json:"by,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// dossierArgs are the parsed `dossier` arguments.
type dossierArgs struct {
	verify              bool
	base, law, out      string // build
	dir, repo, trustKey string // verify
}

func parseDossier(args []string) (dossierArgs, bool) {
	var a dossierArgs
	if len(args) < 3 || args[0] != "dossier" || args[2] == "" || strings.HasPrefix(args[2], "-") {
		return a, false
	}
	switch rest := args[3:]; args[1] {
	case "build":
		a.base, a.law, a.out = args[2], flagValue(rest, "--for"), flagValue(rest, "-o")
		if !flagsOK(rest, "--for", "-o") || (a.law != "" && dossierLawByID(a.law) == nil) {
			return a, false
		}
		if a.law == "" {
			a.law = dossierForAll
		}
		if a.out == "" {
			a.out = dossierDefaultDir
		}
		return a, true
	case "verify":
		a.verify, a.dir, a.repo, a.trustKey = true, args[2], flagValue(rest, "--repo"), flagValue(rest, "--trust-key")
		return a, flagsOK(rest, "--repo", "--trust-key") && a.repo != ""
	}
	return a, false
}

func dossierLawByID(id string) *dossierLaw {
	for i := range dossierLaws {
		if dossierLaws[i].ID == id {
			return &dossierLaws[i]
		}
	}
	return nil
}

// dossierSigner is the person this machine signs a dossier as, or why it cannot (spec §3).
func dossierSigner(ctx context.Context, root, base string) (actor, error) {
	a := localActor(ctx, root)
	if a.key == nil {
		return a, errors.New("dossier: " + a.Problem)
	}
	if isMachineKey(a.Name) {
		return a, fmt.Errorf("dossier: %s is a machine's key; a person signs a dossier", a.Name)
	}
	if k, ok := declaredKeys(ctx, root, base)[a.Name]; !ok || !k.Equal(a.pub) {
		return a, fmt.Errorf("dossier: your key %s was not declared for %s at the base %s; a key added in the range cannot sign for it. Use a base that already holds the key, or another declared person's key", a.Fingerprint, a.Name, short(base, 12))
	}
	return a, nil
}

// runDossierBuild writes the dossier of base..HEAD (CLI-INV-207, CLI-INV-208). sync runs `sync all`'s
// steps on the open ledger.
func runDossierBuild(ctx context.Context, root string, ledger *store.Store, a dossierArgs, sync func() error, output io.Writer) error {
	dir := a.out
	if !filepath.IsAbs(dir) {
		wd, err := workingDirectory()
		if err != nil {
			return err
		}
		dir = filepath.Join(wd, dir)
	}
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		return fmt.Errorf("dossier: %s exists and is not empty; nothing written", dir)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("dossier: %s: %w", dir, err)
	}
	if dirty := strings.TrimSpace(gitOutput(ctx, root, "status", "--porcelain", "--", "gates", ".proofbound/keys")); dirty != "" {
		return fmt.Errorf("dossier: gates/ or .proofbound/keys/ differ from HEAD; commit them first so a clean clone reproduces every state:\n%s", dirty)
	}
	base, err := resolveCommit(ctx, root, a.base)
	if err != nil {
		return fmt.Errorf("dossier: %w", err)
	}
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return fmt.Errorf("dossier: %w", err)
	}
	if base == head {
		return errors.New("dossier: the range holds no commits; nothing written")
	}
	if !isAncestor(ctx, root, base, head) {
		return fmt.Errorf("dossier: %s is not an ancestor of HEAD; nothing written", short(base, 12))
	}
	signer, err := dossierSigner(ctx, root, base)
	if err != nil {
		return err
	}
	if err := sync(); err != nil {
		return fmt.Errorf("dossier: the record could not be synced, so nothing is signed: %w", err)
	}
	ix, files, err := bundleCompute(ctx, root, ledger, base)
	if err != nil {
		return err
	}
	if own, err := reviewedPassing(ctx, ledger, ix, signer.Name); err != nil {
		return err
	} else if len(own) > 0 {
		return fmt.Errorf("dossier: %s reviewed %s, and a warranty's issuer cannot be its reviewer; build the dossier with a declared key that reviewed none of them: another person's, or a second key you keep only for issuing, declared in a commit before the base", signer.Name, strings.Join(own, ", "))
	}
	rep, err := computeAudit(ctx, root, ledger, base)
	if err != nil {
		return err
	}
	attachOutcomes(ctx, root, &rep)
	if now, err := resolveCommit(ctx, root, "HEAD"); err != nil || now != head || rep.Head != head || ix.Head != head {
		return errors.New("dossier: HEAD moved while the dossier was computed; nothing written, run it again")
	}
	audit, err := transcript(rep)
	if err != nil {
		return err
	}
	doc, err := dossierContent(rep, ix, files, a.law, brokenInProduction(ctx, root, ledger, ix))
	if err != nil {
		return err
	}
	doc.HeadDate = strings.TrimSpace(gitOutput(ctx, root, "log", "-1", "--format=%cI", head))
	doc.By, doc.Key, doc.At = signer.Name, signer.Fingerprint, time.Now().UTC().Format(time.RFC3339)
	data, err := canonicalJSON(doc)
	if err != nil {
		return err
	}
	files[dossierAuditFile], files[dossierDocFile], files[dossierPageFile] = audit, append(data, '\n'), []byte(dossierPage(doc))
	if files[dossierManifest], err = signDossier(doc, files, signer.key); err != nil {
		return err
	}
	for name, data := range files {
		if int64(len(data)) > dossierLimit(name) {
			return fmt.Errorf("dossier: %s would be larger than `dossier verify` reads (%d bytes); use a shorter range", name, dossierLimit(name))
		}
	}
	if err := writeDirAtomically(dir, files); err != nil {
		return err
	}
	c := doc.Counts
	if _, err := fmt.Fprintf(output, "dossier %s (%s..%s), signed by %s key=%s\n", dir, short(base, 12), short(head, 12), signer.Name, signer.Fingerprint); err != nil {
		return err
	}
	with, total := 0, len(doc.Points)
	for _, p := range doc.Points {
		if p.State == pointEvidence {
			with++
		}
	}
	fmt.Fprintf(output, "  %d of %d points of the law have evidence from Proofbound in this range; the rest are listed for the maker to supply\n", with, total)
	fmt.Fprintf(output, "  %d of %d claims verified, %d exception(s) open\n", c.Verified, c.Claims, c.ExceptionsOpen)
	fmt.Fprintf(output, "  read %s; check it with `proofbound dossier verify %s --repo <clone>`\n", filepath.Join(dir, dossierPageFile), dir)
	fmt.Fprintf(output, "  %s\n", dossierDenials[0])
	if unverified := c.Claims - c.Verified; unverified > 0 || c.ExceptionsOpen > 0 {
		return exitWith(3, "dossier: written, but %d claim(s) are not verified and %d exception(s) are open", unverified, c.ExceptionsOpen)
	}
	return nil
}

// reviewedPassing are the passing claims of ix that name reviewed (spec §3, r1 M8).
func reviewedPassing(ctx context.Context, ledger *store.Store, ix bundleIndex, name string) ([]string, error) {
	var own []string
	for _, e := range ix.Entries {
		if e.State != bundleValid && e.State != bundleUnreviewed && e.State != bundleNotExportable {
			continue
		}
		body, err := warrantyBody(ctx, ledger, e.Commit)
		if err != nil {
			continue // it cannot be warranted by anyone; the index says why
		}
		if reviewedBy(body, name) {
			own = append(own, short(e.Commit, 12))
		}
	}
	return own, nil
}

func dossierLimit(name string) int64 {
	if name == "index.json" || warrantyFileRE.MatchString(name) {
		return bundleMaxFile
	}
	return dossierMaxFile
}

// signDossier is the signed manifest over every other file.
func signDossier(doc dossierDoc, files map[string][]byte, key ed25519.PrivateKey) ([]byte, error) {
	sums := map[string]string{}
	for name, data := range files {
		if name == dossierManifest {
			continue
		}
		sum := sha256.Sum256(data)
		sums[name] = hex.EncodeToString(sum[:])
	}
	list, err := canonicalJSON(sums)
	if err != nil {
		return nil, err
	}
	return signRecord(map[string]any{"schema": dossierSchema, "base": doc.Base, "head": doc.Head, "for": doc.For, "version": doc.Version, "files": string(list), "by": doc.By, "key": doc.Key, "at": doc.At}, key)
}

// dossierContent arranges a report and its bundle under the selected law's points.
func dossierContent(rep auditReport, ix bundleIndex, files map[string][]byte, law string, broken []dossierBroken) (dossierDoc, error) {
	// A claim fixed forward was never counted as passed, so only the VALID ones are taken out.
	state, lost := map[string]string{}, 0
	for _, e := range ix.Entries {
		state[e.Commit] = e.State
	}
	for _, b := range broken {
		if state[b.Commit] == bundleValid {
			lost++
		}
	}
	controls := withoutBroken(rep.Controls, lost)
	doc := dossierDoc{Schema: dossierDocSchema, Base: rep.Base, Head: rep.Head, For: law, Version: Version, LawsAsOf: lawsAsOf,
		Limits: dossierLimits(), Laws: []dossierLaw{}, Points: []dossierPointView{}, Controls: dossierControls(rep), Exceptions: dossierExceptions(rep), Broken: broken}
	for _, l := range dossierLaws {
		if law == dossierForAll || law == l.ID {
			doc.Laws = append(doc.Laws, l)
		}
	}
	for _, p := range dossierPoints {
		if law == dossierForAll || law == p.Law {
			doc.Points = append(doc.Points, pointView(p, controls))
		}
	}
	verified := bundleVerifiedCommits(ix)
	for _, b := range broken {
		delete(verified, b.Commit)
	}
	doc.Counts = dossierCounts{Commits: rep.Counts.Total, Claims: len(ix.Entries), Verified: len(verified), Exceptions: len(doc.Exceptions)}
	for _, e := range doc.Exceptions {
		if e.Open {
			doc.Counts.ExceptionsOpen++
		}
	}
	for _, e := range ix.Entries {
		if e.State != bundleValid || !verified[e.Commit] {
			continue
		}
		f, err := pbwarranty.Parse(files[e.File])
		if err != nil {
			return doc, fmt.Errorf("dossier: %s: %w", e.File, err)
		}
		switch weakestKind(f.Body) {
		case pbwarranty.KindPerson:
			doc.Counts.ByPerson++
		case pbwarranty.KindLock:
			doc.Counts.ByLock++
		default:
			doc.Counts.ByFastLane++
		}
	}
	doc.Counts.FixedForward = doc.Counts.Verified - doc.Counts.ByPerson - doc.Counts.ByLock - doc.Counts.ByFastLane
	return doc, nil
}

// blockedInProduction says that the bundle itself blocked e for production truth, as check does.
func blockedInProduction(e bundleEntry) bool {
	return e.State == checkBlocked && strings.HasPrefix(e.Reason, prodReasonPrefix)
}

// brokenInProduction are the claims of ix that production truth blocks: those the bundle blocked, and
// any it counts as verified that check's rule blocks. Git's records alone are judged too, so that
// verify, which has no ledger, can repeat the judgment.
func brokenInProduction(ctx context.Context, root string, ledger *store.Store, ix bundleIndex) []dossierBroken {
	verified := bundleVerifiedCommits(ix)
	out := []dossierBroken{}
	reports := []*prodReport{computeProduction(ctx, root, ix.Head, nil)}
	if ledger != nil {
		reports = append(reports, computeProduction(withProdOwners(ctx, ledger), root, ix.Head, nil))
	}
	for _, e := range ix.Entries {
		if blockedInProduction(e) {
			out = append(out, dossierBroken{Commit: e.Commit, Reason: printableUnit(e.Reason)})
			continue
		}
		for _, rep := range reports {
			if !verified[e.Commit] {
				break
			}
			if why := rep.blockReason(e.Commit); why != "" {
				out = append(out, dossierBroken{Commit: e.Commit, Reason: printableUnit(why)})
				break
			}
		}
	}
	return out
}

// withoutBroken takes the n broken claims out of what the first six controls count as good.
func withoutBroken(controls []auditControl, n int) []auditControl {
	out := append([]auditControl{}, controls...)
	for i := range out {
		switch out[i].ID {
		case "C1", "C2", "C3", "C4", "C5", "C6":
			out[i].good = max(0, out[i].good-n)
		}
	}
	return out
}

// weakestKind is person only when a person signed every verdict of the warranty; else fast-lane when
// any verdict is the fast lane's, else lock.
func weakestKind(b pbwarranty.Body) string {
	kind := pbwarranty.KindPerson
	for _, v := range b.Verdicts {
		switch k := pbwarranty.KindOf(b, v.ArtifactPath, v.DeclaredReviewer); k {
		case pbwarranty.KindPerson:
		case pbwarranty.KindLock:
			if kind == pbwarranty.KindPerson {
				kind = k
			}
		default:
			kind = pbwarranty.KindFastLane
		}
	}
	return kind
}

// pointView is one point's state for a range (CLI-INV-205): the controls come from frameworkMap.
func pointView(p dossierPoint, controls []auditControl) dossierPointView {
	v := dossierPointView{Law: p.Law, Ref: p.Ref, Asks: p.Asks, When: p.When, Supply: p.Supply, State: pointNotOurs, Controls: []dossierPointLink{}}
	framework := dossierLawByID(p.Law).Framework
	good, excepted := false, false
	for _, c := range controls {
		for _, e := range frameworkMap[c.ID] {
			if e.Framework != framework || !containsString(p.Criteria, e.Criterion) {
				continue
			}
			v.Controls = append(v.Controls, dossierPointLink{ID: c.ID, LooksFor: e.Reason})
			good = good || (c.good > 0 && c.State != auditNone)
			excepted = excepted || c.State == auditExcepted
		}
	}
	switch {
	case len(p.Criteria) == 0:
	case good:
		v.State = pointEvidence
	case excepted:
		v.State = pointExceptions
	default:
		v.State = pointNone
	}
	return v
}

func dossierControls(rep auditReport) []dossierControl {
	out := []dossierControl{}
	for _, c := range rep.Controls {
		out = append(out, dossierControl{ID: c.ID, Question: c.Question, State: c.State, Count: c.Count})
	}
	return out
}

func dossierExceptions(rep auditReport) []dossierException {
	out := []dossierException{}
	for _, e := range rep.Exceptions {
		x := dossierException{ID: e.ID, Control: e.Control, Commit: e.Commit, Text: e.Text, Open: true}
		if o := e.Outcome; o != nil {
			if o.Verified {
				x.Open, x.Outcome, x.By, x.Reason = false, o.Outcome, o.By, o.Reason
			} else {
				x.Reason = o.Problem
			}
		}
		out = append(out, x)
	}
	return out
}

func dossierLimits() []string {
	return []string{
		dossierDenials[0],
		dossierDenials[1],
		"It is input to the technical documentation, not the documentation itself: most points are the maker's to write, and they are listed below as such.",
		"Which check belongs to which point is the Proofbound maintainer's reading of the laws as of " + lawsAsOf + ". Have your own adviser check it.",
		"CRA Annex VII and AI Act Annex IV ask for their points as applicable. AI Act Art. 17(1) asks for at least its points, in proportion to the size of the provider (Art. 17(2)).",
		"The answers to the checks and the exceptions are the signer's statement. The warranties can be checked by anyone with a clone of the repository.",
		"VERIFY.md and index.json call themselves unsigned because they are when they stand alone. Here " + dossierManifest + " signs them with every other file.",
	}
}

// liveRE is where GitHub's Markdown would turn plain text into a link, also right after a letter, a
// digit or an underscore (P17 code review M1); a zero-width space breaks it.
var liveRE = regexp.MustCompile(`(?i)(?:https?|ftp|mailto|xmpp):|www|@`)

// dossierCell makes text from the repository inert in Markdown: no link, image, HTML, emphasis or
// table cell can start in it (CLI-INV-206).
func dossierCell(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(printableUnit(s), "\n", " "), "`", "'")
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`\|<>[]!*_#~&$`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return liveRE.ReplaceAllString(b.String(), "${0}&#8203;")
}

// dossierPage is DOSSIER.md (spec §3.1), from dossier.json's content alone.
func dossierPage(d dossierDoc) string {
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	cell := dossierCell
	controls := map[string]dossierControl{}
	for _, c := range d.Controls {
		controls[c.ID] = c
	}
	p("# Regulatory dossier")
	p("")
	p("How the software was developed and checked, arranged under the points two EU laws list.")
	p("")
	p("- **Range:** `%s` to `%s` (%s)", d.Base, d.Head, cell(d.HeadDate))
	p("- **Signed by:** %s, key `%s`, %s, with Proofbound %s", cell(d.By), cell(d.Key), cell(d.At), cell(d.Version))
	c := d.Counts
	p("- **Commits:** %d. **Claims verified:** %d of %d%s", c.Commits, c.Verified, c.Claims, verifiedBy(c))
	if len(d.Broken) > 0 {
		p("- **Not kept in production:** %d reviewed claim(s), listed below and not counted as verified", len(d.Broken))
	}
	p("- **Exceptions open:** %d of %d", c.ExceptionsOpen, c.Exceptions)
	p("")
	p("## What this is not")
	p("")
	for _, l := range d.Limits {
		p("- %s", l)
	}
	p("")
	p("## The laws")
	for _, l := range d.Laws {
		p("")
		p("### %s", l.Name)
		p("")
		p("- **Concerns:** %s", l.Who)
		p("- **Dates:** %s", l.Dates)
		p("- **Keep the documentation:** %s", l.Keep)
		p("- **Where the points come from:** %s", l.Note)
	}
	p("")
	p("## Points Proofbound has evidence toward in this range")
	any := false
	for _, l := range d.Laws {
		for _, pt := range d.Points {
			if pt.Law != l.ID || pt.State != pointEvidence {
				continue
			}
			any = true
			p("")
			p("### %s, %s", l.Framework, pt.Ref)
			p("")
			p("**The law asks for:** %s.%s", pt.Asks, appliesWhen(pt.When))
			p("")
			p("| Proofbound's own checks (not the legal point) | Answer | Count | What this check looks for |")
			p("|---|---|---|---|")
			for _, link := range pt.Controls {
				k := controls[link.ID]
				p("| %s: %s | %s | %s | %s |", k.ID, cell(k.Question), controlWord(k.State), cell(k.Count), cell(link.LooksFor))
			}
			p("")
			p("**The maker still supplies:** %s.", pt.Supply)
		}
	}
	if !any {
		p("")
		p("None in this range.")
	}
	p("")
	p("## Points with no evidence from Proofbound")
	for _, l := range d.Laws {
		p("")
		p("### %s", l.Name)
		p("")
		p("| Point | The law asks for | The maker supplies | From Proofbound |")
		p("|---|---|---|---|")
		for _, pt := range d.Points {
			if pt.Law == l.ID && pt.State != pointEvidence {
				state := "nothing"
				if pt.State != pointNotOurs {
					state = pt.State
				}
				p("| %s | %s%s | %s | %s |", pt.Ref, pt.Asks, appliesWhenCell(pt.When), pt.Supply, state)
			}
		}
	}
	p("")
	p("## Every check, with its answer")
	p("")
	p("These are Proofbound's own checks. C4 covers the whole repository, not only this range.")
	if len(d.Broken) > 0 {
		p("C1 counts a claim as `proofbound check` does. No claim listed next as not kept in production counts as verified in this dossier.")
	}
	p("")
	p("| Check | Answer | Count |")
	p("|---|---|---|")
	for _, k := range d.Controls {
		p("| %s: %s | %s | %s |", cell(k.ID), cell(k.Question), controlWord(k.State), cell(k.Count))
	}
	if len(d.Broken) > 0 {
		p("")
		p("## Claims not kept in production")
		p("")
		p("These passed their review, and a signed record says they failed in production. They are not counted as verified.")
		p("")
		for _, x := range d.Broken {
			p("- `%s` %s", short(x.Commit, 12), cell(x.Reason))
		}
	}
	for _, open := range []bool{true, false} {
		p("")
		p("## %s", map[bool]string{true: "Open exceptions", false: "Closed exceptions"}[open])
		p("")
		n := 0
		for _, e := range d.Exceptions {
			if e.Open != open {
				continue
			}
			n++
			line := fmt.Sprintf("- `%s` %s: %s", short(e.Commit, 12), cell(e.Control), cell(e.Text))
			if !open {
				line += fmt.Sprintf(" **%s** by %s", outcomeWord(e.Outcome), cell(e.By))
			}
			if e.Reason != "" {
				line += ": " + cell(e.Reason)
			}
			p("%s", line)
		}
		if n == 0 {
			p("None.")
		}
	}
	p("")
	p("## How to check it")
	p("")
	p("Use a clone of the repository that you trust, at any commit that contains `%s`:", short(d.Head, 12))
	p("")
	p("```bash")
	p("proofbound dossier verify <this folder> --repo <your clone> --trust-key <the signer's key>")
	p("```")
	p("")
	p("Ask %s for the key's fingerprint by another channel: the one printed above proves nothing by itself.", cell(d.By))
	p("To read the warranties in a browser: `proofbound ui --bundle <this folder> --repo <your clone>`.")
	return b.String()
}

func verifiedBy(c dossierCounts) string {
	if c.Verified == 0 {
		return ""
	}
	var parts []string
	for _, x := range []struct {
		n    int
		what string
	}{{c.ByPerson, "by a person"}, {c.ByFastLane, "with a fast-lane verifier (a program, not a person)"}, {c.ByLock, "with a behavior lock (no person read the code)"}, {c.FixedForward, "through a later review that covers them"}} {
		if x.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", x.n, x.what))
		}
	}
	return ": " + strings.Join(parts, ", ")
}

func appliesWhen(when string) string {
	if when == "" {
		return ""
	}
	return " It applies when " + when + "."
}

func appliesWhenCell(when string) string {
	if when == "" {
		return ""
	}
	return " (when " + when + ")"
}
