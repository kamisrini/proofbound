package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// modelLanes is P12 §3 for every lane at the report's point: closing event 7 for each in-scope
// commit of the key's model history that declares an unknown or foreign-family model (a person's
// re-declaration of the family dated at the policy commit and flagging nothing), the IDs cleared by
// independent person checks on 2 distinct changes (or legacy clearing before the first opt-in), the
// IDs still pending, and the lane's latest declared model.
func (rep *laneReport) modelLanes(ctx context.Context, root string, lanes map[string]*agentLane, sealed map[string]*laneSeal) {
	if rep.scope == nil {
		return
	}
	// Entries in first-parent order.
	entries := make([]*modelEntry, 0, len(rep.models))
	for _, e := range rep.models {
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool { return rep.pos[entries[j].Commit].after(rep.pos[entries[i].Commit]) })
	redeclared := map[string]string{}
	for _, e := range entries {
		l := lanes[e.Key]
		if l == nil || e.Clean {
			continue
		}
		if e.Scope == scopeIn {
			switch {
			case e.Info.State != modelKnown:
				o := rep.pos[e.Commit]
				l.Events = append(l.Events, laneEvent{Kind: closeModel, Commit: e.Commit, Subject: e.Commit,
					Words: fmt.Sprintf("%s %s", short(e.Commit, 12), modelWhy(e.Info)), Order: o, Landed: o})
			case e.Info.Family != l.Family:
				o := rep.pos[e.Commit]
				ev := laneEvent{Kind: closeModel, Commit: e.Commit, Subject: e.Commit, Order: o, Landed: o,
					Words: fmt.Sprintf("%s declares %s (%s), not %s's declared family %s", short(e.Commit, 12), e.Info.idList(), e.Info.Family, e.Key, l.Family)}
				if p := rep.scope.landingPolicy(e.Commit); p != nil && p.agentFamily(e.Key) == e.Info.Family {
					// A person re-declared the key's family after this commit landed (§3.1, r1 M7).
					since, ok := redeclared[e.Key]
					if !ok {
						since = rep.scope.familySince(e.Key, l.Family)
						redeclared[e.Key] = since
					}
					if since != "" {
						at := rep.pos[since]
						ev = laneEvent{Kind: closeModel, Commit: since, Subject: e.Commit, Order: at, Landed: at, noFlag: true,
							Words: fmt.Sprintf("a person re-declared %s as %s; %s's %s model no longer counts", e.Key, l.Family, short(e.Commit, 12), e.Info.Family)}
					}
				}
				l.Events = append(l.Events, ev)
			}
		}
		// The lane's latest declared model, as shown.
		l.Model, l.ModelSource, l.ModelOffAt = e.Info.Raw, "", ""
		switch {
		case e.Scope == scopeBefore:
			l.ModelState = scopeBefore
		case e.Scope == scopeOff:
			l.ModelState = scopeOff
			if rep.scope.firstOptIn >= 0 && rep.scope.firstOptIn < len(rep.scope.fp) {
				l.ModelOffAt = rep.scope.offSince(e.Commit)
			}
		default:
			l.ModelState = e.Info.State
		}
		if e.Info.State == modelKnown {
			l.ModelSource = "declared"
		}
	}
	// Clearing (§3.3): a person check is an independent person's ACCEPTABLE verdict on a change (a
	// unit, or a person-reviewed commit) holding the agent's in-scope commits; each change counts once.
	checks := map[string]map[string]map[string]bool{} // key -> id -> changes
	for r, vs := range rep.indep {
		ok := false
		for _, v := range vs {
			ok = ok || v.Status == "ACCEPTABLE"
		}
		if !ok {
			continue
		}
		unit := []string{r}
		if s := sealed[r]; s != nil && len(s.Commits) > 0 {
			unit = s.Commits
		}
		for _, c := range unit {
			e := rep.models[c]
			if e == nil || e.Clean || e.Info.State != modelKnown || lanes[e.Key] == nil || e.Info.Family != lanes[e.Key].Family {
				continue
			}
			l := lanes[e.Key]
			if l.cleared == nil {
				l.cleared = map[string]bool{}
			}
			switch e.Scope {
			case scopeBefore:
				// Legacy clearing (§1.5): an agent commit that earned a counting verdict before the first
				// opt-in clears its IDs.
				for _, id := range e.Info.IDs {
					l.cleared[id] = true
				}
			case scopeIn:
				if checks[e.Key] == nil {
					checks[e.Key] = map[string]map[string]bool{}
				}
				for _, id := range e.Info.IDs {
					if checks[e.Key][id] == nil {
						checks[e.Key][id] = map[string]bool{}
					}
					checks[e.Key][id][r] = true
				}
			}
		}
	}
	for key, ids := range checks {
		for id, changes := range ids {
			if len(changes) >= modelClears {
				lanes[key].cleared[id] = true
			}
		}
	}
	for _, l := range lanes {
		pending := map[string]bool{}
		for _, e := range entries {
			if e.Key != l.Key || e.Clean || e.Scope != scopeIn || e.Info.State != modelKnown || e.Info.Family != l.Family {
				continue
			}
			for _, id := range e.Info.IDs {
				if !l.cleared[id] {
					pending[id] = true
				}
			}
		}
		l.Pending = nil
		for _, id := range sortedKeys(pending) {
			l.Pending = append(l.Pending, pendingID{ID: id, Checks: len(checks[l.Key][id])})
		}
	}
}

// modelWhy is event 7's words for an unknown model.
func modelWhy(m modelInfo) string {
	if m.Why == "declares no model" {
		return "declares no model (Model: trailer missing)"
	}
	return m.Why
}

// landingPolicy is the person's policy at the first parent of c's landing.
func (m *modelScope) landingPolicy(c string) *fastLanePolicy {
	o, ok := m.pos[c]
	if !ok || o.Pos <= 0 || o.Pos > len(m.fp) {
		return nil
	}
	return m.policyAt(m.fp[o.Pos-1]).policy
}

// familySince is the oldest person's policy commit of the newest run, in X's history, in which key
// has been declared family (§3.1: a re-declaration is dated where it happened).
func (m *modelScope) familySince(key, family string) string {
	return m.familyRunSince(family, func(p *fastLanePolicy) string { return p.agentFamily(key) })
}

// verifierFamilySince is familySince for a verifier key (code round M1): the oldest person's policy
// commit of the newest run declaring it family; its clearings start there.
func (m *modelScope) verifierFamilySince(key, family string) string {
	return m.familyRunSince(family, func(p *fastLanePolicy) string {
		if v := p.verifier(key); v != nil {
			return v.ModelFamily
		}
		return ""
	})
}

func (m *modelScope) familyRunSince(family string, of func(p *fastLanePolicy) string) string {
	since := ""
	for _, c := range strings.Fields(gitOutput(m.ctx, m.root, "--literal-pathspecs", "log", "--format=%H", "--end-of-options", m.fp[len(m.fp)-1], "--", fastLanePath)) {
		if notAPersonCommit(m.ctx, m.root, m.sigs, c) {
			continue
		}
		data, err := gitBytes(m.ctx, m.root, "show", c+":"+fastLanePath)
		if err != nil {
			break
		}
		p, err := parseFastLanePolicy(data)
		if err != nil || of(&p) != family {
			break
		}
		since = c
	}
	return since
}

// offSince is the person's policy commit that turned model checks off for a commit landing at c's
// landing: the policy commit in force at that first parent.
func (m *modelScope) offSince(c string) string {
	o := m.pos[c]
	if o.Pos <= 0 || o.Pos > len(m.fp) {
		return ""
	}
	return m.policyAt(m.fp[o.Pos-1]).commit
}

// flProbation is one agent's entry in an FL record's probation field (§3.3).
type flProbation struct {
	Agent string   `json:"agent"`
	IDs   []string `json:"ids"`
}

// probationField is the FL record's probation field for unit u at the lane point: for each agent,
// the pending IDs its own commits in the unit declare, as canonical JSON ("[]" when none).
func probationField(lanes *laneReport, u flUnit) string {
	var out []flProbation
	agents := append([]string{}, u.Agents...)
	sort.Strings(agents)
	for _, a := range agents {
		l := lanes.lane(a)
		if l == nil {
			continue
		}
		pending := map[string]bool{}
		for _, p := range l.Pending {
			pending[p.ID] = true
		}
		ids := map[string]bool{}
		for _, c := range u.Commits {
			if e := lanes.models[c]; e != nil && e.Key == a && e.Scope == scopeIn {
				for _, id := range e.Info.IDs {
					if pending[id] {
						ids[id] = true
					}
				}
			}
		}
		if len(ids) > 0 {
			out = append(out, flProbation{Agent: a, IDs: sortedKeys(ids)})
		}
	}
	if out == nil {
		out = []flProbation{}
	}
	raw, _ := json.Marshal(out)
	return string(raw)
}

// probationForced reports whether an FL record's probation field forces a spot check (non-empty).
func probationForced(field string) bool {
	var p []flProbation
	return field != "" && json.Unmarshal([]byte(field), &p) == nil && len(p) > 0
}
