package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	connectorgit "github.com/kamisrini/proofbound/kernel/internal/connector/git"
	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	"github.com/kamisrini/proofbound/kernel/internal/core"
	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// The four other workspaces (U2, docs/plans/ui-u2-workspaces-spec.md, CLI-INV-45..49).

// Promise states (U2 spec section 1).
const (
	promiseProven     = "PROVEN"
	promiseNotKept    = "NOT KEPT"
	promiseUnsure     = "INCONCLUSIVE"
	promiseStale      = "CHANGED AFTER PROOF"
	promiseUnreviewed = "CLAIMED, NOT REVIEWED"
	promiseUnclaimed  = "NOT CLAIMED"
	// promiseCodeChanged is the label of a PROVEN promise whose proven code changed since its proof
	// (P8, CLI-INV-142): shown beside the state, never a seventh state.
	promiseCodeChanged = "PROVEN, code changed since"
)

type promiseView struct {
	ID        string   `json:"id"`
	Statement string   `json:"statement"`
	State     string   `json:"state"`
	Reviewer  string   `json:"reviewer,omitempty"`
	Unclear   string   `json:"unclear,omitempty"` // AMBIGUOUS, UNTESTABLE or CONTRADICTORY
	Finding   string   `json:"finding,omitempty"`
	FoundBy   string   `json:"found_by,omitempty"`
	Commits   []string `json:"commits"`
	// Via names the promise slice whose review decided this promise of the whole change
	// (promise-unit-spec.md §4): a change's row is then its per-spec coverage.
	Via string `json:"via,omitempty"`
	// Why is the reviewer's reason on a Not kept or Inconclusive outcome (CLI-INV-136), read from the
	// deciding verdict's signed text by fillWhy; display only.
	Why string `json:"why,omitempty"`
	// CodeSinceProof is set by fillCodeSince on a PROVEN promise whose proven code changed after its
	// proof, or whose proof's commit is missing (P8, CLI-INV-141/142); derived on read, never counted.
	CodeSinceProof *codeSinceProof `json:"code_since_proof,omitempty"`
	// Production is set by fillProduction when a live attribution broke this promise (P11 §4.4); the
	// state is then NOT KEPT, shown as NOT KEPT (production). Suspect is an open suspect's label on a
	// PROVEN promise; FixedAfter notes a fix proven after a production failure.
	Production *prodPromise `json:"production,omitempty"`
	Suspect    *prodPromise `json:"production_suspect,omitempty"`
	FixedAfter string       `json:"fixed_after,omitempty"`
	seq        int64        // the ledger position of the verdict that decided State; 0 when none did
	// The deciding verdict's file, its digest, and the obligation's key in it (for fillWhy).
	verdictPath, verdictSHA, whyKey string
	// proofIntent is the change intent a PROVEN state came from (its own, or the slice's when Via),
	// and proofCommits every reviewed commit whose own latest same-words verdict on the obligation
	// is SATISFIED (CLI-INV-141); fillCodeSince picks the proof commit R from them.
	proofIntent  string
	proofCommits []string
	// requirement is the target's requirement id, so a lock's rule 4 (P13 §4) matches exactly.
	requirement string
}

// ShownState is the state as the page and the text show it: a PROVEN promise whose code changed
// since its proof reads "PROVEN, code changed since" (CLI-INV-142); the State field is unchanged.
func (p promiseView) ShownState() string {
	changed := p.State == promiseProven && p.CodeSinceProof != nil && p.CodeSinceProof.Changed
	switch {
	case p.Production != nil:
		return promiseNotKeptProduction
	case p.State == promiseProven && p.Suspect != nil && changed:
		// Labels beside PROVEN are shown together, suspect first (P11 §4.4, r1 L4).
		return promiseSuspect + "; code changed since"
	case p.State == promiseProven && p.Suspect != nil:
		return promiseSuspect
	case changed:
		return promiseCodeChanged
	}
	return p.State
}

type promiseChange struct {
	Change   string        `json:"change"`
	IntentID string        `json:"intent_id"`
	Owners   []string      `json:"owners"`
	Promises []promiseView `json:"promises"`
	// FixedForward are the change's commits the period's check counts FIXED FORWARD (spec §3).
	FixedForward []string `json:"fixed_forward,omitempty"`
	// facts are what fillCodeSince needs from the same ledger pass (shared by every change).
	facts *promiseFacts
}

// promiseFacts are the maps computePromises derives for the code post-pass (P8 §1a), still pure:
// each recorded commit's claimed intents (a commit in the ledger that claims none maps to an empty
// list), each (intent, reviewed commit)'s latest v2 verdict status, each intent's claiming commits,
// and each intent's change name.
type promiseFacts struct {
	claimedBy map[string][]string // commit -> claimed intents; present for every recorded commit
	status    map[string]string   // intent + "\x00" + reviewed commit -> ACCEPTABLE or NEEDS_WORK
	claims    map[string][]string // intent -> claiming commits
	names     map[string]string   // intent -> change name
}

// promiseEvent is the slice of a ledger event the promise rule needs.
type promiseEvent struct {
	seq     int64
	source  core.Source
	kind    core.Kind
	payload json.RawMessage
}

// readPromiseEvents reads the events computePromises needs in one ledger pass.
func readPromiseEvents(ctx context.Context, ledger *store.Store) ([]promiseEvent, error) {
	var out []promiseEvent
	err := ledger.ReadEvents(ctx, store.Filter{}, func(record store.Record) error {
		e := record.Event
		switch {
		case e.Source == core.SourceIntentSDD && e.Kind == core.KindChangeIntent,
			e.Kind == core.KindRequirement && strings.HasPrefix(string(e.Source), "intent."),
			e.Kind == core.KindReviewVerdict, e.Kind == core.KindRequirementReview,
			e.Source == core.SourceGit && e.Kind == core.KindCommitRecorded:
			out = append(out, promiseEvent{seq: record.Seq, source: e.Source, kind: e.Kind, payload: e.Payload})
		}
		return nil
	})
	return out, err
}

// computePromises applies the U2 promise rule to the events (CLI-INV-45). Pure, so it is tested on
// built events.
func computePromises(events []promiseEvent) []promiseChange {
	sort.Slice(events, func(i, j int) bool { return events[i].seq < events[j].seq })
	latest := map[string]connectorintent.ChangeIntent{}
	requirements := map[string]connectorintent.Requirement{}
	type decided struct {
		outcome, reviewer string
		seq               int64
		path, sha, key    string // the deciding verdict's file, digest and obligation key (CLI-INV-136)
	}
	verdicts := map[string]decided{} // requirement source/id/sha + obligation -> latest outcome
	type proof struct {
		reqKey, outcome, reviewer string
		seq                       int64
		path, sha, key            string
	}
	latestAny := map[string]proof{}   // change intent + obligation -> its latest verdict, on any revision
	reviewsOf := map[string]decided{} // requirement source/id/sha + obligation -> review outcome
	findings := map[string]string{}   // same key -> finding
	claims := map[string][]string{}   // change intent id -> claiming commits
	// P8 (CLI-INV-141): every v2 verdict of each (intent, obligation, reviewed commit), in ledger order,
	// and the facts the code post-pass needs.
	type proofEntry struct {
		reqKey, outcome string
	}
	history := map[string]map[string][]proofEntry{} // intent + obligation -> reviewed commit -> verdicts
	facts := &promiseFacts{claimedBy: map[string][]string{}, status: map[string]string{}, claims: claims, names: map[string]string{}}
	for _, ev := range events {
		switch ev.kind {
		case core.KindChangeIntent:
			var ci connectorintent.ChangeIntent
			if json.Unmarshal(ev.payload, &ci) == nil && ci.IntentID != "" {
				latest[ci.IntentID] = ci
			}
		case core.KindRequirement:
			var r connectorintent.Requirement
			if json.Unmarshal(ev.payload, &r) == nil {
				requirements[string(ev.source)+"\x00"+r.RequirementID+"\x00"+r.ArtifactSHA256] = r
			}
		case core.KindReviewVerdict:
			var v connectorreviews.ObligationVerdict
			if json.Unmarshal(ev.payload, &v) != nil || v.Schema != "proofbound.obligation-verdict.v2" {
				continue
			}
			// A lock verdict carries a promise forward and never proves it (P13 §4, r2 H2): it is left
			// out of every selection here, so it never changes a state, a proof commit or a reviewer.
			if isLockVerdict(v.VerdictID, v.DeclaredReviewer) {
				continue
			}
			// A verdict belongs to one change intent: it never proves another change's promise.
			ci := v.ChangeIntent.RecordID
			if v.ReviewedCommit != "" {
				facts.status[ci+"\x00"+v.ReviewedCommit] = v.Status
			}
			for _, o := range v.Obligations {
				if v.ReviewedCommit != "" {
					hk := ci + "\x00" + o.ObligationID
					if history[hk] == nil {
						history[hk] = map[string][]proofEntry{}
					}
					history[hk][v.ReviewedCommit] = append(history[hk][v.ReviewedCommit], proofEntry{o.Source + "\x00" + o.RequirementID + "\x00" + o.ArtifactSHA256, o.Outcome})
				}
				wk := whyKey(o.RequirementID, o.ArtifactSHA256, o.ObligationID)
				verdicts[ci+"\x00"+o.Source+"\x00"+o.RequirementID+"\x00"+o.ArtifactSHA256+"\x00"+o.ObligationID] = decided{o.Outcome, v.DeclaredReviewer, ev.seq, v.ArtifactPath, v.ArtifactSHA256, wk}
				latestAny[ci+"\x00"+o.ObligationID] = proof{o.Source + "\x00" + o.RequirementID + "\x00" + o.ArtifactSHA256, o.Outcome, v.DeclaredReviewer, ev.seq, v.ArtifactPath, v.ArtifactSHA256, wk}
			}
		case core.KindRequirementReview:
			var r connectorreviews.RequirementReview
			if json.Unmarshal(ev.payload, &r) != nil {
				continue
			}
			for _, o := range r.Outcomes {
				k := r.Requirement.Source + "\x00" + r.Requirement.RecordID + "\x00" + r.Requirement.ArtifactSHA256 + "\x00" + o.ObligationID
				reviewsOf[k] = decided{outcome: o.Outcome, reviewer: r.DeclaredReviewer, seq: ev.seq}
				findings[k] = o.Finding
			}
		case core.KindCommitRecorded:
			var c connectorgit.Commit
			if json.Unmarshal(ev.payload, &c) != nil {
				continue
			}
			if _, seen := facts.claimedBy[c.SHA]; !seen {
				facts.claimedBy[c.SHA] = []string{}
			}
			for _, ref := range c.IntentRefs {
				if ref.Provider == "sdd" && !containsString(claims[ref.RecordID], c.SHA) {
					claims[ref.RecordID] = append(claims[ref.RecordID], c.SHA)
				}
				if ref.Provider == "sdd" && !containsString(facts.claimedBy[c.SHA], ref.RecordID) {
					facts.claimedBy[c.SHA] = append(facts.claimedBy[c.SHA], ref.RecordID)
				}
			}
		}
	}
	ids := make([]string, 0, len(latest))
	for id := range latest {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		facts.names[id] = changeName(latest[id].ArtifactPath)
	}
	// proofsOf are the reviewed commits whose own latest verdict on obligation oid of intent, among
	// the verdicts on a revision whose words for oid are words, is SATISFIED (CLI-INV-141, round 2):
	// a commit whose SATISFIED verdict was later superseded by NOT_SATISFIED is not a proof commit.
	proofsOf := func(intent, oid, words string) []string {
		var out []string
		for commit, entries := range history[intent+"\x00"+oid] {
			last := ""
			for _, e := range entries {
				for _, o := range requirements[e.reqKey].Obligations {
					if o.ID == oid && o.Statement == words {
						last = e.outcome
					}
				}
			}
			if last == "SATISFIED" {
				out = append(out, commit)
			}
		}
		sort.Strings(out)
		return out
	}
	out := []promiseChange{}
	for _, id := range ids {
		ci := latest[id]
		pc := promiseChange{Change: changeName(ci.ArtifactPath), IntentID: id, Owners: []string{}, Promises: []promiseView{}, facts: facts}
		for _, t := range ci.Targets {
			req := requirements[t.Source+"\x00"+t.RecordID+"\x00"+t.ArtifactSHA256]
			if o := printableUnit(req.DeclaredOwner); o != "" && !containsString(pc.Owners, o) {
				pc.Owners = append(pc.Owners, o)
			}
			statements := map[string]string{}
			for _, o := range req.Obligations {
				statements[o.ID] = o.Statement
			}
			for _, oid := range t.ObligationIDs {
				k := t.Source + "\x00" + t.RecordID + "\x00" + t.ArtifactSHA256 + "\x00" + oid
				p := promiseView{ID: oid, Statement: printableUnit(statements[oid]), Commits: append([]string{}, claims[id]...), requirement: t.RecordID}
				switch v, ok := verdicts[id+"\x00"+k]; {
				case ok && v.outcome == "SATISFIED":
					p.State, p.Reviewer, p.seq = promiseProven, printableUnit(v.reviewer), v.seq
					p.proofIntent, p.proofCommits = id, proofsOf(id, oid, statements[oid])
				case ok && v.outcome == "NOT_SATISFIED":
					p.State, p.Reviewer, p.seq = promiseNotKept, printableUnit(v.reviewer), v.seq
					p.verdictPath, p.verdictSHA, p.whyKey = v.path, v.sha, v.key
				case ok:
					p.State, p.Reviewer, p.seq = promiseUnsure, printableUnit(v.reviewer), v.seq
					p.verdictPath, p.verdictSHA, p.whyKey = v.path, v.sha, v.key
				case latestAny[id+"\x00"+oid].outcome != "":
					// Reviewed on an earlier revision (a spec edit gives the requirement a new id and digest).
					// Only the latest verdict counts (review ui-u2-review-20261122 F4): with the same words it
					// still stands; with other words a proof is stale and anything else is unreviewed.
					last := latestAny[id+"\x00"+oid]
					p.seq = last.seq
					same := false
					for _, o := range requirements[last.reqKey].Obligations {
						same = same || (o.ID == oid && o.Statement == statements[oid])
					}
					switch {
					case same && last.outcome == "SATISFIED":
						p.State, p.Reviewer = promiseProven, printableUnit(last.reviewer)
						p.proofIntent, p.proofCommits = id, proofsOf(id, oid, statements[oid])
					case same && last.outcome == "NOT_SATISFIED":
						p.State, p.Reviewer = promiseNotKept, printableUnit(last.reviewer)
						p.verdictPath, p.verdictSHA, p.whyKey = last.path, last.sha, last.key
					case same:
						p.State, p.Reviewer = promiseUnsure, printableUnit(last.reviewer)
						p.verdictPath, p.verdictSHA, p.whyKey = last.path, last.sha, last.key
					case last.outcome == "SATISFIED":
						p.State = promiseStale
					case len(claims[id]) > 0:
						p.State = promiseUnreviewed
					default:
						p.State = promiseUnclaimed
					}
				case len(claims[id]) > 0:
					p.State = promiseUnreviewed
				default:
					p.State = promiseUnclaimed
				}
				if r, ok := reviewsOf[k]; ok && r.outcome != "VERIFIABLE" {
					p.Unclear, p.Finding, p.FoundBy = r.outcome, printableUnit(findings[k]), printableUnit(r.reviewer)
				}
				pc.Promises = append(pc.Promises, p)
			}
		}
		out = append(out, pc)
	}
	return withSliceCoverage(out, latest)
}

// withSliceCoverage shows on each change's row what its promise slices decided (promise-unit-spec.md
// §4): a promise the change's own verdicts left NOT CLAIMED or CLAIMED, NOT REVIEWED takes the state
// its slices' rows computed (so a proof survives a spec edit as those rows' own rule allows, and words
// changed after a proof read CHANGED AFTER PROOF), the latest decision winning, marked Via the slice.
// A slice is recognised by its list's path, never by its name; another change's verdict never shows.
func withSliceCoverage(out []promiseChange, latest map[string]connectorintent.ChangeIntent) []promiseChange {
	type candidate struct {
		p     promiseView
		slice string
	}
	best := map[string]candidate{} // change name + obligation id
	for _, pc := range out {
		parent, slice, ok := slicePath(latest[pc.IntentID].ArtifactPath)
		if !ok {
			continue
		}
		for _, p := range pc.Promises {
			if p.seq == 0 {
				continue
			}
			if b, seen := best[parent+"\x00"+p.ID]; !seen || p.seq > b.p.seq {
				best[parent+"\x00"+p.ID] = candidate{p, slice}
			}
		}
	}
	for i := range out {
		if _, _, ok := slicePath(latest[out[i].IntentID].ArtifactPath); ok {
			continue
		}
		for j := range out[i].Promises {
			p := &out[i].Promises[j]
			if p.State != promiseUnclaimed && p.State != promiseUnreviewed {
				continue
			}
			if b, ok := best[out[i].Change+"\x00"+p.ID]; ok {
				p.State, p.Reviewer, p.Via = b.p.State, b.p.Reviewer, b.slice
				p.Why, p.verdictPath, p.verdictSHA, p.whyKey = b.p.Why, b.p.verdictPath, b.p.verdictSHA, b.p.whyKey
				// The proof the slice's row decided, with its own intent (P8, CLI-INV-141).
				p.proofIntent, p.proofCommits = b.p.proofIntent, b.p.proofCommits
			}
		}
	}
	return out
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// nowItem is one thing that needs a person (CLI-INV-46).
type nowItem struct {
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Why     string `json:"why"`
	Command string `json:"command"`
	Link    string `json:"link"`
	Commit  string `json:"commit,omitempty"`
}

// nowItems derives the attention list from the audit and the promises (CLI-INV-46 amended by
// CLI-INV-89): a blocked or unbound commit says why in 1b's words, its command is its change's next
// step, and its link goes to where that step is done; no item's command is `proofbound check`.
func nowItems(rep auditReport, promises []promiseChange, states map[string]commitStateView, steps map[string]personStep) []nowItem {
	items := []nowItem{}
	base := rep.Base
	covered := coveredCommits(rep)
	for _, c := range rep.Controls {
		if c.ID != "C1" {
			continue
		}
		for _, e := range c.Evidence {
			state, reason, _ := strings.Cut(e.Text, ": ")
			st := states[e.Commit]
			switch state {
			case checkNoReview:
				if _, ok := covered[e.Commit]; ok {
					continue // CLI-INV-139: the covering commit's own item says what to do
				}
				items = append(items, nowItem{Kind: "review", Commit: e.Commit, Title: "Waiting for a reviewer who did not write it", Why: "Nothing it claims counts as proven until someone independent reviews it.", Command: "proofbound review draft " + short(e.Commit, 12), Link: uiLink(base, "/review", "commit", e.Commit)})
			case checkBlocked, checkUnbound:
				it := nowItem{Kind: "blocked", Commit: e.Commit, Title: "Claims a spec but is " + state, Why: reason, Link: uiLink(base, "/change", "claim", st.Change, "#", commitAnchor(e.Commit))}
				if st.Label != "" {
					it.Title = st.Label
				}
				if len(st.Causes) > 0 {
					it.Why = st.Causes[0].Words
				}
				if step, ok := steps[st.Change]; ok {
					it.Command = step.Command
					if step.Link != "" {
						it.Link = step.Link
					}
				}
				if st.Change == "" {
					it.Link = uiLink(base, "/audit", "#", "exc")
				}
				items = append(items, it)
			}
		}
	}
	for _, e := range rep.Exceptions {
		if e.Kind == "uncovered" && (e.Outcome == nil || !e.Outcome.Verified) {
			step := uncoveredStep(base)
			items = append(items, nowItem{Kind: "uncovered", Commit: e.Commit, Title: "Code without a spec", Why: e.Text, Command: step.Command, Link: step.Link})
		}
	}
	items = append(items, rep.precNow...)           // P10 §3: disputed or soon-expiring precedents
	items = append(items, fastLaneNowItems(rep)...) // P9 §6: spot checks, and the rest grouped
	seenCode := map[string]bool{}                   // intent + R: one code-changed item each (CLI-INV-144)
	for _, pc := range promises {
		for _, p := range pc.Promises {
			at := uiLink(base, "/promises", "#", "p-"+pc.Change+"-"+p.ID)
			if codeChanged(p) {
				cs := p.CodeSinceProof
				if k := cs.Intent + "\x00" + cs.ProvedAt; !seenCode[k] {
					seenCode[k] = true
					items = append(items, codeChangedItem(pc, p, at))
				}
			}
			switch {
			case p.State == promiseStale:
				items = append(items, nowItem{Kind: "drift", Title: pc.Change + " " + p.ID + " changed after it was proven", Why: "The words changed; nobody has checked the code against the new words.", Command: "proofbound report drift", Link: at})
			case p.State == promiseNotKept:
				items = append(items, nowItem{Kind: "not-kept", Title: pc.Change + " " + p.ID + " is not kept", Why: "Its reviewer found the code does not keep it.", Command: "proofbound task start " + pc.Change, Link: at})
			case p.Unclear != "":
				items = append(items, nowItem{Kind: "unclear", Title: pc.Change + " " + p.ID + " is " + strings.ToLower(p.Unclear) + " to its reviewer", Why: p.Finding, Command: "edit the spec, then ask for a re-review", Link: at})
			}
		}
	}
	return items
}

// codeChangedItem is Now's item for one (intent, R) whose proven code changed (CLI-INV-144): named by
// the proving change (a slice's own name when the proof came Via it, so the parent's row and the
// slice's give one item), why naming the newest commit since and its relations.
func codeChangedItem(pc promiseChange, p promiseView, at string) nowItem {
	cs := p.CodeSinceProof
	change := pc.Change
	if pc.facts != nil && pc.facts.names[cs.Intent] != "" {
		change = pc.facts.names[cs.Intent]
	}
	why := "The code it was proven on has changed since " + short(cs.ProvedAt, 12) + ": "
	switch {
	case cs.ProofNotInHistory:
		why += wordsNotInHistory + "."
	case len(cs.Since) > 0:
		why += "newest " + sinceWords(cs.Since[0]) + "."
	default:
		why += strings.Join(cs.ChangedFiles, ", ") + " differ."
	}
	return nowItem{Kind: "code-changed", Title: change + ": its code changed after it was proven", Why: why + " Re-check the tests, then ask for a re-review if it matters.", Command: recheckCommand(pc.Change), Link: at}
}

// worktreeTask is one worktree and the agent task it holds.
type worktreeTask struct {
	Path   string `json:"path"`
	Branch string `json:"branch"`
	Task   string `json:"task"`
	Head   string `json:"head"`
}

func worktreeTasks(ctx context.Context, root string) []worktreeTask {
	var out []worktreeTask
	var cur *worktreeTask
	for _, line := range strings.Split(gitOutput(ctx, root, "worktree", "list", "--porcelain"), "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			out = append(out, worktreeTask{Path: strings.TrimPrefix(line, "worktree ")})
			cur = &out[len(out)-1]
		case cur != nil && strings.HasPrefix(line, "branch "):
			cur.Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		case cur != nil && strings.HasPrefix(line, "HEAD "):
			cur.Head = short(strings.TrimPrefix(line, "HEAD "), 12)
		}
	}
	for i := range out {
		task, err := currentTask(out[i].Path)
		switch err {
		case nil:
			out[i].Task = task
		case errNoTask:
			out[i].Task = ""
		default:
			out[i].Task = "unreadable task file"
		}
		out[i].Path = printableUnit(filepath.Base(out[i].Path))
		out[i].Branch = printableUnit(out[i].Branch)
	}
	return out
}

// eligible reports whether reviewer may review a commit (CLI-INV-47): not its author, an agent named
// on it, its verified signer, or an owner of a requirement it targets, by key name.
func eligible(reviewer string, c auditCommit, owners []string) (bool, string) {
	ok, note := independence(c, []string{reviewer}, owners)
	if ok {
		return true, ""
	}
	return false, strings.Replace(note, "reviewer "+reviewer+" is", "you are", 1)
}

// draftOwners are the requirement owners a ledger draft names.
func draftOwners(d draftFile) []string {
	var owners []string
	for _, r := range d.Reviews {
		if !containsString(owners, r.DeclaredOwner) {
			owners = append(owners, r.DeclaredOwner)
		}
	}
	// A carried revision's owner is still an owner of what the commit claims (CLI-INV-111, H1).
	for _, c := range d.ClarityReviewed {
		if !containsString(owners, c.DeclaredOwner) {
			owners = append(owners, c.DeclaredOwner)
		}
	}
	return owners
}

// localDraft reads a saved local draft for sha, if any.
func localDraft(root, sha string) (draftFile, bool) {
	raw, err := os.ReadFile(filepath.Join(draftDir(root, sha), "draft.json"))
	if err != nil {
		return draftFile{}, false
	}
	var d draftFile
	if json.Unmarshal(raw, &d) != nil {
		return draftFile{}, false
	}
	return d, true
}

// agentStep is one next step for an agent (CLI-INV-48).
type agentStep struct {
	Do      string `json:"do"`
	Command string `json:"command,omitempty"`
	Why     string `json:"why"`
	For     string `json:"for,omitempty"`
}

type agentBlock struct {
	Kind   string `json:"kind"`
	Commit string `json:"commit,omitempty"`
	Who    string `json:"who"`
	YouMay bool   `json:"you_may"`
}

type agentAnswer struct {
	Head      string         `json:"as_of_head"`
	Task      string         `json:"task"`
	Change    *promiseChange `json:"change"`
	Commits   []checkView    `json:"commits"`
	Uncovered []string       `json:"uncovered"`
	Blocking  []agentBlock   `json:"blocking"`
	// FixedForward are the change's commits a review of the whole change covered (CLI-INV-48).
	FixedForward []string    `json:"fixed_forward,omitempty"`
	Next         []agentStep `json:"next"`
}

type checkView struct {
	Commit string `json:"commit"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

// agentNext is the next-step rule for an agent holding task (CLI-INV-48).
func agentNext(rep auditReport, promises []promiseChange, task string) agentAnswer {
	ans := agentAnswer{Head: rep.Head, Task: task, Commits: []checkView{}, Uncovered: []string{}, Blocking: []agentBlock{}, Next: []agentStep{}}
	name := strings.TrimPrefix(task, "sdd:")
	for i := range promises {
		if promises[i].Change == name {
			ans.Change = &promises[i]
		}
	}
	covered := coveredCommits(rep)
	for _, c := range rep.Controls {
		if c.ID != "C1" {
			continue
		}
		for _, e := range c.Evidence {
			state, reason, _ := strings.Cut(e.Text, ": ")
			if state == checkPass {
				reason = ""
			}
			if ans.Change == nil || containsString(changeCommits(*ans.Change), e.Commit) {
				if state == checkFixedForward {
					ans.FixedForward = append(ans.FixedForward, e.Commit)
				}
				ans.Commits = append(ans.Commits, checkView{Commit: e.Commit, State: state, Reason: reason})
			}
		}
	}
	for _, e := range rep.Exceptions {
		if e.Kind == "uncovered" {
			ans.Uncovered = append(ans.Uncovered, e.Commit)
		}
	}
	if task == "" {
		ans.Next = append(ans.Next, agentStep{Do: "start_task", Command: "proofbound task start <change>", Why: "no task is active in this worktree; every commit that changes code must claim a spec"})
		return ans
	}
	if ans.Change == nil {
		ans.Next = append(ans.Next, agentStep{Do: "stop_and_ask_spec_owner", Why: "the task names a change Proofbound does not know; its spec may not be synced or may not exist"})
		return ans
	}
	if len(changeCommits(*ans.Change)) == 0 {
		ans.Next = append(ans.Next, agentStep{Do: "commit_code", Why: "no commit claims this change yet; with the task active, the hook adds the claim"})
	}
	unreviewed := false
	for _, cv := range ans.Commits {
		switch cv.State {
		case checkNoReview:
			if _, ok := covered[cv.Commit]; ok {
				continue // CLI-INV-139: covered by a whole-change review that does not pass
			}
			unreviewed = true
			ans.Blocking = append(ans.Blocking, agentBlock{Kind: "needs_independent_review", Commit: cv.Commit, Who: "not the author, not an agent on it, not the spec owner", YouMay: false})
		case checkBlocked:
			// GATE-INV-17: a reviewed commit can be BLOCKED with every promise proven, when the reviewer
			// recorded NEEDS_WORK (a rejected line outside the area or a part no test caught). Never "done".
			// It is fixed forward (CLI-INV-48 amended): a fix commit, then a review of the whole change.
			ans.Next = append(ans.Next, agentStep{Do: "fix_code", Why: short(cv.Commit, 12) + " is BLOCKED: " + cv.Reason, Command: "commit a fix with the task active"},
				agentStep{Do: "hand_off_for_re_review", For: "a reviewer agent or person in another session", Why: "a review of the fix covers the whole change, including " + short(cv.Commit, 12) + ", and fixes it forward when it passes",
					Command: "proofbound review draft <fix commit> --base <base>"})
			// A FIXED FORWARD commit adds no step: a passing review of the whole change covered it.
		}
	}
	for _, p := range ans.Change.Promises {
		switch {
		case p.Unclear != "":
			ans.Next = append(ans.Next, agentStep{Do: "stop_and_ask_spec_owner", Why: p.ID + " is " + strings.ToLower(p.Unclear) + ": " + p.Finding})
		case p.State == promiseNotKept:
			ans.Next = append(ans.Next, agentStep{Do: "fix_code", Why: p.ID + " was reviewed as not kept" + whySuffix(p.Why), Command: "commit a fix with the task active"})
		case p.State == promiseUnsure:
			// CLI-INV-138: the reviewer could not confirm it; the way out may be making it checkable.
			ans.Next = append(ans.Next, agentStep{Do: "fix_or_make_checkable", Why: p.ID + " was reviewed as inconclusive: the reviewer could not confirm it" + whySuffix(p.Why), Command: "commit a fix, or what makes it checkable (a test, run steps), with the task active"})
		case p.State == promiseStale:
			ans.Next = append(ans.Next, agentStep{Do: "hand_off_for_re_review", Why: p.ID + " changed after it was proven"})
		}
	}
	// P8 (CLI-INV-144): every promise proven, but code some proof covered changed since: re-check,
	// then ask for a re-review, never "done".
	allProven, changed := len(ans.Change.Promises) > 0, []string{}
	for _, p := range ans.Change.Promises {
		allProven = allProven && p.State == promiseProven
		if codeChanged(p) {
			changed = append(changed, p.ID)
		}
	}
	if allProven && len(changed) > 0 {
		ans.Next = append(ans.Next, agentStep{Do: "recheck_then_re_review", Command: recheckCommand(ans.Change.Change),
			Why: "every promise is proven, but the code " + strings.Join(changed, ", ") + " was proven on has changed since: re-check whether the tests still notice, then hand off for a re-review"})
	}
	if unreviewed {
		for _, b := range ans.Blocking {
			ans.Next = append(ans.Next, agentStep{Do: "hand_off", Command: "proofbound review draft " + short(b.Commit, 12), For: "a reviewer agent or person in another session", Why: "you may not review your own change"})
		}
	}
	if len(ans.Next) == 0 {
		ans.Next = append(ans.Next, agentStep{Do: "done", Why: "every promise of the change is proven by an independent review"})
	}
	return ans
}

// changeCommits are the commits that claim a change (every promise of it lists the same ones).
func changeCommits(pc promiseChange) []string {
	var out []string
	for _, p := range pc.Promises {
		for _, c := range p.Commits {
			if !containsString(out, c) {
				out = append(out, c)
			}
		}
	}
	return out
}

// reviewerFor checks that the local actor may review commit c, given the ledger draft's owners.
func reviewerFor(a actor, c auditCommit, d draftFile) error {
	if a.key == nil {
		return fmt.Errorf("%s", a.Problem)
	}
	if ok, why := eligible(a.Name, c, draftOwners(d)); !ok {
		return fmt.Errorf("you may not review this change: %s", why)
	}
	if pbwarranty.KeyName(a.Name) == "" {
		return fmt.Errorf("your key name is not usable")
	}
	return nil
}
