package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// `proofbound record outcome|attribution|dismissal|withdrawal` (P11 §3, CLI-INV-170): each writes one
// signed record into .proofbound/production/ and stages it; --commit commits that file alone, --push
// also pushes the current branch (retrying after a rejected push with `git pull --rebase`, never a
// force-push). Nothing is ever deleted or edited.
//
// Built: the signer is this machine's key (PROOFBOUND_KEY or the default location), named by HEAD's
// declared keys, as every other record is signed; there is no --key flag (the CI job sets
// PROOFBOUND_KEY to its ops- key file).

// recordArgs is a parsed `record <kind>` command line.
type recordArgs struct {
	kind                            string // outcome, attribution, dismissal, withdrawal
	target                          string // the OC-/AT- id for attribution, dismissal, withdrawal
	flags                           map[string]string
	promises                        []string
	deployers                       []string // --deployer, outcome only (review M3)
	commit, push, all, outsideRange bool
}

// recordFlagsFor are the valued flags each record kind accepts (each at most once).
var recordFlagsFor = map[string][]string{
	"outcome":     {"--kind", "--env", "--deployed", "--blame", "--source", "--source-id", "--source-url", "--reason"},
	"attribution": {"--to", "--reason"},
	"dismissal":   {"--suspect", "--reason"},
	"withdrawal":  {"--reason"},
}

func parseRecord(args []string) (recordArgs, bool) {
	a := recordArgs{flags: map[string]string{}}
	if len(args) < 2 || args[0] != "record" {
		return a, false
	}
	a.kind = args[1]
	allowed, ok := recordFlagsFor[a.kind]
	if !ok {
		return a, false
	}
	rest := args[2:]
	if a.kind != "outcome" {
		if len(rest) == 0 || rest[0] == "" || strings.HasPrefix(rest[0], "-") {
			return a, false
		}
		a.target, rest = rest[0], rest[1:]
	}
	for i := 0; i < len(rest); i++ {
		f := rest[i]
		switch {
		case f == "--commit" && !a.commit:
			a.commit = true
		case f == "--push" && !a.push:
			a.push = true
		case f == "--all" && a.kind == "dismissal" && !a.all:
			a.all = true
		case f == "--outside-range" && a.kind == "attribution" && !a.outsideRange:
			a.outsideRange = true
		case f == "--deployer" && a.kind == "outcome" && i+1 < len(rest) && rest[i+1] != "":
			a.deployers = append(a.deployers, rest[i+1])
			i++
		case f == "--promise" && (a.kind == "outcome" || a.kind == "attribution") && i+1 < len(rest) && rest[i+1] != "":
			a.promises = append(a.promises, rest[i+1])
			i++
		case containsString(allowed, f) && i+1 < len(rest) && rest[i+1] != "":
			if _, dup := a.flags[f]; dup {
				return a, false
			}
			a.flags[f] = rest[i+1]
			i++
		default:
			return a, false
		}
	}
	if a.push && !a.commit {
		return a, false
	}
	if _, ok := a.flags["--reason"]; !ok && a.kind != "outcome" {
		return a, false
	}
	switch a.kind {
	case "outcome":
		return a, a.flags["--kind"] != "" && a.flags["--env"] != "" && a.flags["--deployed"] != ""
	case "attribution":
		return a, a.flags["--to"] != ""
	case "dismissal":
		return a, (a.flags["--suspect"] != "") != a.all
	}
	return a, true
}

// runRecord syncs the record and opens it for the spec owners (as `precedent set` does: without them
// an owner would read as independent), then writes the record. An outcome needs no owners.
func runRecord(ctx context.Context, root, databaseURL string, a recordArgs, output io.Writer) (resultErr error) {
	var owners ownersOf
	if a.kind != "outcome" {
		var syncErr bytes.Buffer
		if code := run(ctx, []string{"sync", "all"}, io.Discard, &syncErr); code != 0 {
			return fmt.Errorf("record %s: the record cannot be synced, so the spec owners are unknown: %s", a.kind, printableUnit(strings.TrimSpace(syncErr.String())))
		}
		ledger, err := openStore(ctx, root, databaseURL)
		if err != nil {
			return err
		}
		defer func() { resultErr = errors.Join(resultErr, closeStore(ledger)) }()
		owners = ownersOf(ledgerOwners(ctx, ledger))
	}
	return recordWrite(ctx, root, a, owners, output)
}

// recordWrite is every check of §3 for one record kind, then the signed write.
func recordWrite(ctx context.Context, root string, a recordArgs, owners ownersOf, output io.Writer) error {
	refuse := func(format string, args ...any) error {
		return fmt.Errorf("record "+a.kind+": "+format, args...)
	}
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return refuse("the repository has no commit yet")
	}
	rep := computeProductionAt(ctx, root, head, owners)
	switch {
	case !rep.Active:
		return refuse("no person committed %s: production truth is off", prodPolicyPath)
	case rep.FailClosed:
		return refuse("%s", rep.Problem)
	}
	actor := localActor(ctx, root)
	if actor.key == nil {
		return refuse("%s", actor.Problem)
	}
	reason := a.flags["--reason"]
	if reason != "" || a.kind != "outcome" {
		if err := checkReason(reason); err != nil {
			return refuse("%v", err)
		}
	}
	fields := map[string]any{"by": actor.Name, "key": actor.Fingerprint, "nonce": prodNonce(), "reason": reason}
	var schema, words string
	switch a.kind {
	case "outcome":
		schema = prodOutcomeSchema
		if isMachineKey(actor.Name) && !isOpsKey(actor.Name) {
			return refuse("this machine signs as %s, an agent's or a verifier's key; an outcome is signed by an ops- key or a person", actor.Name)
		}
		kind, env := a.flags["--kind"], a.flags["--env"]
		if kind != prodDeployed && kind != prodDeployFailed && kind != prodRolledBack && kind != prodIncident {
			return refuse("--kind must be deployed, deploy_failed, rolled_back or incident")
		}
		if !rep.Policy.lists(env) {
			return refuse("environment %q is not listed in %s", printableUnit(env), prodPolicyPath)
		}
		// deployers is a trust input like the rest of the policy (§7 r2 H2, review M3): an ops- key
		// records only what a listed deployer did, judged against the person's policy, never against
		// a checked-out file an agent could have edited.
		if isOpsKey(actor.Name) && len(a.deployers) == 0 {
			return refuse("an ops- key names who deployed: --deployer <login>, each listed in the person's %s", prodPolicyPath)
		}
		for _, who := range a.deployers {
			if !containsString(rep.Policy.Deployers, who) {
				return refuse("--deployer %q is not in the person's %s deployers", printableUnit(who), prodPolicyPath)
			}
		}
		d, err := resolveCommit(ctx, root, a.flags["--deployed"])
		if err != nil {
			return refuse("--deployed %s is not a commit here", printableUnit(a.flags["--deployed"]))
		}
		blame := ""
		if b := a.flags["--blame"]; b != "" {
			if blame, err = resolveCommit(ctx, root, b); err != nil || !isAncestor(ctx, root, blame, d) {
				return refuse("--blame %s is not a commit at or before the deployed commit", printableUnit(b))
			}
		}
		for _, p := range a.promises {
			if !prodPromRE.MatchString(p) {
				return refuse("--promise %q must be <change>:<O-id>", printableUnit(p))
			}
		}
		source := ""
		if sys := a.flags["--source"]; sys != "" || a.flags["--source-id"] != "" || a.flags["--source-url"] != "" {
			if sys == "" || a.flags["--source-id"] == "" {
				return refuse("--source needs --source-id, and they go together")
			}
			raw, _ := json.Marshal(map[string]string{"system": printableUnit(sys), "id": printableUnit(a.flags["--source-id"]), "url": printableUnit(a.flags["--source-url"])})
			source = string(raw)
		}
		fields["kind"], fields["environment"], fields["deployed"], fields["blame"], fields["promises"], fields["source"] = kind, env, d, blame, jsonList(a.promises), source
		words = fmt.Sprintf("%s in %s at %s", kind, env, short(d, 12))
	case "attribution", "dismissal", "withdrawal":
		if isMachineKey(actor.Name) {
			return refuse("this machine signs as %s, not a person's key; only a person %s", actor.Name, map[string]string{"attribution": "attributes", "dismissal": "dismisses", "withdrawal": "withdraws"}[a.kind])
		}
	}
	upto := rep.last
	held := func(c string, reviewers bool) error {
		if role, ok := rep.roles(c, reviewers, upto)[actor.Name]; ok {
			return refuse("you (%s) are %s of %s; someone who did not work on it decides (Law 9)", actor.Name, rolePhrase(role), short(c, 12))
		}
		return nil
	}
	findBad := func(id string) (*prodOutcome, error) {
		for _, o := range rep.Outcomes {
			if o.Name == id || o.Digest == id {
				if !o.Bad {
					return nil, refuse("%s is a deploy, not a bad outcome", id)
				}
				return o, nil
			}
		}
		return nil, refuse("%s is not a counting outcome here (see `proofbound report outcomes`)", printableUnit(id))
	}
	switch a.kind {
	case "attribution":
		schema = prodAttributionSchema
		o, err := findBad(a.target)
		if err != nil {
			return err
		}
		to, err := resolveCommit(ctx, root, a.flags["--to"])
		if err != nil || !isAncestor(ctx, root, to, o.Deployed) {
			return refuse("--to %s is not a commit at or before %s's deployed commit %s", printableUnit(a.flags["--to"]), o.Name, short(o.Deployed, 12))
		}
		if err := held(to, false); err != nil {
			return err
		}
		if !o.inRange[to] && !a.outsideRange {
			return refuse("%s is outside %s's range (%d commits since %s); say --outside-range if you mean it", short(to, 12), o.Name, o.RangeSize, firstNonEmpty(short(o.Base, 12), "no earlier deploy"))
		}
		claimed := commitClaims(ctx, root, to)
		for _, p := range a.promises {
			change, _, _ := strings.Cut(p, ":")
			if !prodPromRE.MatchString(p) || !containsString(claimed, change) {
				return refuse("--promise %q is not a promise of a change %s claims (%s)", printableUnit(p), short(to, 12), strings.Join(claimed, ", "))
			}
		}
		fields["outcome"], fields["to"], fields["promises"], fields["outside_range"] = o.Digest, to, jsonList(a.promises), boolWord(a.outsideRange)
		words = fmt.Sprintf("attributes %s to %s", o.Name, short(to, 12))
	case "dismissal":
		schema = prodDismissalSchema
		o, err := findBad(a.target)
		if err != nil {
			return err
		}
		suspect := ""
		if !a.all {
			if suspect, err = resolveCommit(ctx, root, a.flags["--suspect"]); err != nil {
				return refuse("--suspect %s is not a commit here", printableUnit(a.flags["--suspect"]))
			}
			found := false
			for _, s := range o.Suspects {
				found = found || s.Commit == suspect
			}
			if !found {
				return refuse("%s is not a suspect of %s", short(suspect, 12), o.Name)
			}
			if err := held(suspect, true); err != nil {
				return err
			}
			words = fmt.Sprintf("dismisses %s as a suspect of %s", short(suspect, 12), o.Name)
		} else {
			var kept []string
			for _, s := range o.Suspects {
				if role, ok := rep.roles(s.Commit, true, upto)[actor.Name]; ok && s.Status == "open" {
					kept = append(kept, fmt.Sprintf("%s (you are %s)", short(s.Commit, 12), rolePhrase(role)))
				}
			}
			words = fmt.Sprintf("dismisses every suspect of %s it may", o.Name)
			if len(kept) > 0 {
				words += "; these stay open for someone independent: " + strings.Join(kept, ", ")
			}
		}
		fields["outcome"], fields["suspect"], fields["all"] = o.Digest, suspect, boolWord(a.all)
	case "withdrawal":
		schema = prodWithdrawalSchema
		var hit *prodAttribution
		for _, at := range rep.Attributions {
			if at.Name == a.target || at.Digest == a.target {
				hit = at
			}
		}
		if hit == nil {
			return refuse("%s is not a live attribution here (see `proofbound report outcomes`)", printableUnit(a.target))
		}
		if err := held(hit.To, true); err != nil {
			return err
		}
		fields["target"] = hit.Digest
		words = fmt.Sprintf("withdraws %s (%s on %s)", hit.Name, hit.Outcome, short(hit.To, 12))
	}
	fields["schema"] = schema
	data, err := signRecord(fields, actor.key)
	if err != nil {
		return err
	}
	name := prodPrefixRE[schema] + "-" + prodBodyDigest12(data)
	rel := prodDir + name + ".json"
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(full, data, 0o644); err != nil {
		return err
	}
	if _, err := gitCombined(ctx, root, "add", "-f", "--", rel); err != nil {
		return fmt.Errorf("record %s: git add %s: %v", a.kind, rel, err)
	}
	if _, err := fmt.Fprintf(output, "wrote %s: %s\nsigned as %s (key %s)\n", rel, words, actor.Name, actor.Fingerprint); err != nil {
		return err
	}
	if !a.commit {
		_, err := fmt.Fprintf(output, "staged; commit it on its own (or rerun with --commit): it counts once it is in the default branch's history\n")
		return err
	}
	msg := "proofbound: " + a.kind + " " + name
	if a.kind == "outcome" {
		msg = fmt.Sprintf("proofbound: %s %s %s", fields["kind"], fields["environment"], short(fields["deployed"].(string), 12))
	}
	if out, err := gitCombined(ctx, root, "commit", "-q", "--only", "-m", msg, "--", rel); err != nil {
		return fmt.Errorf("record %s: git commit: %v: %s", a.kind, err, printableUnit(out))
	}
	if _, err := fmt.Fprintf(output, "committed %s\n", short(strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "HEAD")), 12)); err != nil {
		return err
	}
	if !a.push {
		return nil
	}
	var last string
	for try := 0; try < 5; try++ {
		out, err := gitCombined(ctx, root, "push")
		if err == nil {
			_, err = fmt.Fprintf(output, "pushed\n")
			return err
		}
		last = out
		if out, err := gitCombined(ctx, root, "pull", "--rebase", "-q"); err != nil {
			return fmt.Errorf("record %s: the push was rejected and `git pull --rebase` failed: %s", a.kind, printableUnit(out))
		}
	}
	return fmt.Errorf("record %s: the push was rejected 5 times; the record is committed here: %s", a.kind, printableUnit(last))
}

func prodNonce() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func jsonList(l []string) string {
	if len(l) == 0 {
		return ""
	}
	raw, _ := json.Marshal(l)
	return string(raw)
}

func boolWord(b bool) string {
	if b {
		return "true"
	}
	return ""
}

// gitCombined is gitRun (the user's hooks run; a write) with its output trimmed.
func gitCombined(ctx context.Context, root string, args ...string) (string, error) {
	out, err := gitRun(ctx, root, args...)
	return strings.TrimSpace(out), err
}
