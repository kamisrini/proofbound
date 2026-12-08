package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/kamisrini/proofbound/kernel/internal/store"
)

// `proofbound precedent set` and `proofbound precedent revoke` (P10 §1.2, CLI-INV-159): a person's
// signed, expiring statement that a kind of review question is settled, written only from a decision
// a person already made, never broader than the paths decided; and its revocation by digest. Neither
// commits, and neither ever deletes a record.

// precedentSetArgs is a parsed `precedent set` command line.
type precedentSetArgs struct {
	id, kind, from, reason, expires string
	paths, prefixes                 []string
}

// parsePrecedentSet accepts `precedent set <id> --kind <k> --from <c> --path <p> [--path <p>]...
// [--line-prefix <t>]... --reason <r> --expires <d>`: --path and --line-prefix may repeat, every other
// flag appears exactly once.
func parsePrecedentSet(args []string) (precedentSetArgs, bool) {
	var a precedentSetArgs
	if len(args) < 3 || args[0] != "precedent" || args[1] != "set" || args[2] == "" || strings.HasPrefix(args[2], "-") {
		return a, false
	}
	a.id = args[2]
	rest := args[3:]
	if len(rest)%2 != 0 {
		return a, false
	}
	seen := map[string]bool{}
	for i := 0; i < len(rest); i += 2 {
		flag, value := rest[i], rest[i+1]
		if value == "" {
			return a, false
		}
		switch flag {
		case "--path":
			a.paths = append(a.paths, value)
		case "--line-prefix":
			a.prefixes = append(a.prefixes, value)
		case "--kind", "--from", "--reason", "--expires":
			if seen[flag] {
				return a, false
			}
			seen[flag] = true
			switch flag {
			case "--kind":
				a.kind = value
			case "--from":
				a.from = value
			case "--reason":
				a.reason = value
			default:
				a.expires = value
			}
		default:
			return a, false
		}
	}
	return a, len(a.paths) > 0 && seen["--kind"] && seen["--from"] && seen["--reason"] && seen["--expires"]
}

// parsePrecedentRevoke accepts `precedent revoke <id> --reason <r>`.
func parsePrecedentRevoke(args []string) (id, reason string, ok bool) {
	if len(args) != 5 || args[0] != "precedent" || args[1] != "revoke" || args[2] == "" || strings.HasPrefix(args[2], "-") || args[3] != "--reason" || args[4] == "" {
		return "", "", false
	}
	return args[2], args[4], true
}

// latestCountingVerdict is the status of the latest verdict on commit c in head's history that a
// person's key signed, verified with the key declared at its commit's parent, by a reviewer who did
// not make c and owns none of the specs it claims ("" when there is none; owners as C10 reads them).
func latestCountingVerdict(ctx context.Context, root, head, c string, owners []string) string {
	keysCache := map[string]map[string]ed25519.PublicKey{}
	keysAt := func(rev string) map[string]ed25519.PublicKey {
		if k, ok := keysCache[rev]; ok {
			return k
		}
		keysCache[rev] = declaredKeys(ctx, root, rev)
		return keysCache[rev]
	}
	roles := laneRoles(ctx, root, historySignatures(ctx, root, head), c, owners)
	status := ""
	for _, h := range precHistory(ctx, root, head) {
		base := strings.TrimPrefix(h.path, verdictsDir)
		if !strings.HasPrefix(base, "OV-") || !strings.HasSuffix(base, ".md") {
			continue
		}
		v, verified, ok := verdictAt(ctx, root, h, keysAt)
		name := keyNameOf(v.DeclaredReviewer)
		if !ok || !verified || v.ReviewedCommit != c || isMachineKey(name) {
			continue
		}
		if _, made := roles[name]; made {
			continue
		}
		status = v.Status
	}
	return status
}

// runPrecedentSet syncs the record and opens it, for the owners of the specs --from claims, then sets.
// A record that cannot be synced refuses: without it an owner's accept would read as independent.
func runPrecedentSet(ctx context.Context, root, databaseURL string, a precedentSetArgs, output io.Writer) (resultErr error) {
	var syncErr bytes.Buffer
	if code := run(ctx, []string{"sync", "all"}, io.Discard, &syncErr); code != 0 {
		return fmt.Errorf("precedent set: the record cannot be synced, so the owners of the specs --from claims are unknown: %s", printableUnit(strings.TrimSpace(syncErr.String())))
	}
	ledger, err := openStore(ctx, root, databaseURL)
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, closeStore(ledger)) }()
	return precedentSet(ctx, root, ledger, a, output)
}

// precedentSet writes .proofbound/precedents/<id>.json signed with this machine's key, after every
// set-time check of §1.2 (r1 H1, H2, M1; r2 H1, H2, M3, M5). It never commits and never deletes.
// ledger is the record, synced, for the owners of the specs from claims (C10's independence).
func precedentSet(ctx context.Context, root string, ledger *store.Store, a precedentSetArgs, output io.Writer) error {
	refuse := func(format string, args ...any) error {
		return fmt.Errorf("precedent set: "+format, args...)
	}
	if len(a.id) > 64 || !waiverIDRE.MatchString(a.id) {
		return refuse("id %q must be lowercase letters and digits joined by '-', at most 64 characters", printableUnit(a.id))
	}
	if a.kind != precedentArea && a.kind != precedentUntested {
		return refuse("--kind must be area or untested")
	}
	for _, p := range a.paths {
		if err := checkPrecedentPattern(p); err != nil {
			return refuse("--path %q %v", printableUnit(p), err)
		}
		if why := patternReachesProtected(p); why != "" {
			return refuse("--path %q %s", printableUnit(p), why)
		}
	}
	switch {
	case a.kind == precedentUntested && len(a.prefixes) == 0:
		return refuse("an untested precedent needs at least one --line-prefix: every changed line it covers must start with one")
	case a.kind == precedentArea && len(a.prefixes) > 0:
		return refuse("--line-prefix is for --kind untested only")
	}
	for _, p := range a.prefixes {
		if err := checkLinePrefix(p); err != nil {
			return refuse("--line-prefix %q %v", printableUnit(p), err)
		}
	}
	if err := checkReason(a.reason); err != nil {
		return refuse("%v", err)
	}
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return refuse("the repository has no commit yet")
	}
	// Check 6: at most waiverMaxDays after the date of HEAD's commit (never the local clock).
	day, err := time.Parse("2006-01-02", a.expires)
	if err != nil || day.Format("2006-01-02") != a.expires {
		return refuse("--expires %q is not a date (YYYY-MM-DD)", printableUnit(a.expires))
	}
	headDay, _ := time.Parse("2006-01-02", commitDay(ctx, root, head))
	if !day.After(headDay) {
		return refuse("--expires %s is not after HEAD's date %s", a.expires, headDay.Format("2006-01-02"))
	}
	if day.After(headDay.AddDate(0, 0, waiverMaxDays)) {
		return refuse("--expires %s is more than %d days after HEAD's date %s; a precedent is never permanent", a.expires, waiverMaxDays, headDay.Format("2006-01-02"))
	}
	// Check 1: a person's key.
	actor := localActor(ctx, root)
	if actor.key == nil {
		return refuse("%s", actor.Problem)
	}
	if isMachineKey(actor.Name) {
		return refuse("this machine signs as %s, a verifier's or an agent's key; only a person sets a precedent", actor.Name)
	}
	// Check 2: --from, reachable from HEAD, holds a qualifying accept of this kind.
	from, err := resolveCommit(ctx, root, a.from)
	if err != nil || !isAncestor(ctx, root, from, head) {
		return refuse("--from %s is not a commit reachable from HEAD", printableUnit(a.from))
	}
	p, err := precedentFromDecisions(ctx, root, head, from, a, ledgerOwners(ctx, ledger)(from))
	if err != nil {
		return refuse("%v", err)
	}
	p.By = actor.Name
	fields, err := precedentRecordFields(p)
	if err != nil {
		return err
	}
	fields["key"] = actor.Fingerprint
	data, err := signRecord(fields, actor.key)
	if err != nil {
		return err
	}
	rel := precedentPath(a.id)
	full := filepath.Join(root, filepath.FromSlash(rel))
	if old, err := os.ReadFile(full); err == nil && string(old) == string(data) {
		_, err = fmt.Fprintf(output, "%s already holds exactly this precedent (digest %s); a revoked digest stays revoked: change the reason or the expiry to sign a new one\n", rel, short(sha256Hex(data), 12))
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	// Re-signing an id replaces the file with a new digest; the old one stays in history, and a
	// revocation of it stays beside it (§1.2, r1 M6).
	if err := os.WriteFile(full, data, 0o644); err != nil {
		return err
	}
	kindWords := "an out-of-area hunk"
	if p.Kind == precedentUntested {
		kindWords = "a part the tests do not catch, whose every changed line starts with " + strings.Join(quoteAll(p.Prefixes), " or ")
	}
	if _, err := fmt.Fprintf(output, "wrote %s (digest %s)\nsigned as %s (key %s), until %s\nstanding precedent %s: %s in %s; it %s; set from %s\n", rel, short(sha256Hex(data), 12), actor.Name, actor.Fingerprint, p.Expires, p.ID, kindWords, strings.Join(p.Paths, ", "), precedentReach, short(from, 12)); err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "commit this file on its own: a change that touches %s never takes the fast lane, and a precedent counts only once committed before the work it covers\n", strings.TrimSuffix(precedentsDir, "/"))
	if err == nil && strings.TrimSpace(gitOutput(ctx, root, "check-ignore", "--no-index", "--", rel)) != "" {
		_, err = fmt.Fprintf(output, "%s is ignored by .gitignore here: commit it with `git add -f %s`\n", rel, rel)
	}
	return err
}

// precedentFromDecisions is set-time checks 2, 3 and 5: the qualifying accepts on from, every pattern
// matching one of their paths, and, for untested, every changed line of every accepted part a
// pattern covers starting with a prefix (rebuilt from the record's unit diff, r2 H2). owners are the
// owners of the specs from claims: like C10, an owner's accept or verdict is not independent (code
// round M2). liveAt runs it again at every point a precedent is used (code round M3).
func precedentFromDecisions(ctx context.Context, root, head, from string, a precedentSetArgs, owners []string) (precedent, error) {
	p := precedent{ID: a.id, Kind: a.kind, Paths: a.paths, Prefixes: a.prefixes, From: from, Reason: a.reason, Expires: a.expires}
	if p.Kind == precedentArea {
		p.Prefixes = nil
	}
	all := rememberedDecisions(ctx, root, head)
	rejectedBy := map[string]rememberedDecision{}
	for _, r := range all {
		if r.Decision == "reject" {
			if _, seen := rejectedBy[r.Path]; !seen {
				rejectedBy[r.Path] = r
			}
		}
	}
	roles := laneRoles(ctx, root, historySignatures(ctx, root, head), from, owners)
	status := latestCountingVerdict(ctx, root, head, from, owners)
	var qualifying []rememberedDecision
	first := ""
	note := func(why string) {
		if first == "" {
			first = why
		}
	}
	for _, r := range all {
		if r.Commit != from || r.Kind != a.kind {
			continue
		}
		where := printableUnit(r.Path) + " " + r.Lines
		switch {
		case r.Decision != "accept":
			note(fmt.Sprintf("the decision on %s in %s is a reject, not an accept", where, short(from, 12)))
		case a.kind == precedentUntested && r.Result != testsNotCaught:
			note(fmt.Sprintf("the accepted part %s was %q by the tests, not \"not caught\"", where, r.Result))
		case roles[r.By] != "":
			note(fmt.Sprintf("the accept of %s by %s is not independent: %s is %s of %s", where, r.By, r.By, rolePhrase(roles[r.By]), short(from, 12)))
		case status != "ACCEPTABLE":
			why := "has no counting verdict"
			if status != "" {
				why = "has the latest counting verdict " + status
			}
			note(fmt.Sprintf("%s %s; a precedent comes only from an ACCEPTABLE change", short(from, 12), why))
		case rejectedBy[r.Path].By != "":
			rj := rejectedBy[r.Path]
			note(fmt.Sprintf("%s was rejected by %s in %s; a person's reject of a path is permanent", printableUnit(r.Path), printableUnit(rj.By), short(rj.Commit, 12)))
		default:
			qualifying = append(qualifying, r)
		}
	}
	if len(qualifying) == 0 {
		if first == "" {
			first = fmt.Sprintf("%s holds no person's accept of kind %s (a fast-lane seal's or an agent's accept never counts)", short(from, 12), a.kind)
		}
		return p, errors.New(first)
	}
	// Check 3: every pattern reaches a decided path; a precedent never reaches a path nobody decided on.
	for _, pat := range a.paths {
		hit := false
		for _, r := range qualifying {
			hit = hit || precedentPatternMatch(pat, r.Path)
		}
		if !hit {
			return p, fmt.Errorf("--path %q matches no path a person accepted in %s", printableUnit(pat), short(from, 12))
		}
	}
	seen := map[string]bool{}
	for _, r := range qualifying {
		if !anyPatternMatch(a.paths, r.Path) {
			continue
		}
		if a.kind == precedentUntested {
			lines, ok := unitPartLines(ctx, root, r.unit(ctx, root), r.Path, r.Lines)
			if !ok {
				return p, fmt.Errorf("the accepted part %s %s cannot be rebuilt from its commit's diff", printableUnit(r.Path), r.Lines)
			}
			for _, l := range lines {
				if !linesMatchPrefixes([]string{l}, a.prefixes) {
					return p, fmt.Errorf("the changed line %q of the accepted part %s %s starts with none of the prefixes", printableUnit(l), printableUnit(r.Path), r.Lines)
				}
			}
			if len(lines) == 0 {
				return p, fmt.Errorf("the accepted part %s %s has no changed line", printableUnit(r.Path), r.Lines)
			}
		}
		if p.FromRecord.Path == "" {
			p.FromRecord = recordRef{Path: r.Record, Digest: r.Digest}
		}
		if k := r.Path + "\x00" + r.Lines; !seen[k] {
			seen[k] = true
			p.FromHunks = append(p.FromHunks, areaHunk{Path: r.Path, Lines: r.Lines})
		}
	}
	return p, nil
}

// precedentRevoke writes a signed revocation of the precedent's current digest beside it (§1.2): once
// committed, that digest is dead in every history that holds the revocation, even if it is deleted.
func precedentRevoke(ctx context.Context, root, id, reason string, output io.Writer) error {
	if len(id) > 64 || !waiverIDRE.MatchString(id) {
		return fmt.Errorf("precedent revoke: %q is not a precedent id", printableUnit(id))
	}
	if err := checkReason(reason); err != nil {
		return fmt.Errorf("precedent revoke: %v", err)
	}
	rel := precedentPath(id)
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return fmt.Errorf("precedent revoke: %s is not here", rel)
	}
	digest := sha256Hex(data)
	actor := localActor(ctx, root)
	if actor.key == nil {
		return fmt.Errorf("precedent revoke: %s", actor.Problem)
	}
	if isMachineKey(actor.Name) {
		return fmt.Errorf("precedent revoke: this machine signs as %s, a verifier's or an agent's key; a person revokes a precedent", actor.Name)
	}
	out, err := signRecord(map[string]any{"schema": precedentRevokeSchema, "id": id, "digest": digest, "reason": reason, "by": actor.Name, "key": actor.Fingerprint}, actor.key)
	if err != nil {
		return err
	}
	revRel := revocationPath(id, digest)
	full := filepath.Join(root, filepath.FromSlash(revRel))
	f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("precedent revoke: %s exists: this digest is already revoked", revRel)
		}
		return err
	}
	if _, err := f.Write(out); err != nil {
		return errors.Join(err, f.Close(), os.Remove(full))
	}
	if err := f.Close(); err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "wrote %s: revokes precedent %s at digest %s\nsigned as %s (key %s); commit it: once committed, deleting it revives nothing\n", revRel, id, short(digest, 12), actor.Name, actor.Fingerprint)
	return err
}

var idUnsafeRE = regexp.MustCompile(`[^a-z0-9]+`)

// suggestedPrecedentID is a readable id for a decision: its kind and its file's name.
func suggestedPrecedentID(kind, file string) string {
	id := strings.Trim(idUnsafeRE.ReplaceAllString(strings.ToLower(kind+"-"+path.Base(file)), "-"), "-")
	if len(id) > 64 {
		id = strings.Trim(id[:64], "-")
	}
	return id
}

// suggestedPrefixes are prefixes taken from a part's changed lines (CLI-INV-167): each line's text up
// to and including its first ':' or '(' within 40 characters, else its first word and a space.
func suggestedPrefixes(lines []string) []string {
	var out []string
	for _, l := range lines {
		if len(l) < 2 {
			continue
		}
		text := strings.TrimLeft(l[1:], " \t")
		cut := -1
		for i, r := range text {
			if i >= 40 {
				break
			}
			if r == ':' || r == '(' {
				cut = i + 1
				break
			}
		}
		p := ""
		switch {
		case cut > 0:
			p = text[:cut]
		default:
			if w, _, ok := strings.Cut(text, " "); ok {
				p = w + " "
			} else {
				p = text
			}
		}
		if checkLinePrefix(p) == nil && !containsString(out, p) {
			out = append(out, p)
		}
	}
	return out
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// precedentCommand is "Make this a standing precedent" (CLI-INV-167): the `precedent set` command for
// a person's accept, with --from, the exact path and, for an untested part, prefixes from its lines.
// It is printed for the person to run with their own key; nothing is ever signed for them.
func precedentCommand(ctx context.Context, root, headDay string, r rememberedDecision) string {
	if r.Decision != "accept" {
		return ""
	}
	expires := ""
	if d, err := time.Parse("2006-01-02", headDay); err == nil {
		expires = d.AddDate(0, 0, 30).Format("2006-01-02")
	}
	parts := []string{"proofbound precedent set", suggestedPrecedentID(r.Kind, r.Path), "--kind", r.Kind, "--from", short(r.Commit, 12), "--path", shellQuote(r.Path)}
	if r.Kind == precedentUntested {
		lines, _ := unitPartLines(ctx, root, r.unit(ctx, root), r.Path, r.Lines)
		for _, p := range suggestedPrefixes(lines) {
			parts = append(parts, "--line-prefix", shellQuote(p))
		}
	}
	parts = append(parts, "--reason", shellQuote(r.Reason), "--expires", expires)
	return strings.Join(parts, " ")
}
