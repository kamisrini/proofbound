package cli

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Model-change awareness (P12, docs/plans/p12-model-change-awareness-spec.md, CLI-INV-176..180): an
// agent's commit declares its model in a signed `Model:` trailer; model IDs normalize to a family and
// an ID set through the built-in table plus the repository's `model_families`; the lane closes on an
// unknown or foreign-family model (event 7) and forces spot checks while a new ID is pending; a
// verifier is strict when new, on probation for a new ID. Everything applies only to commits and
// seals in scope: after a person's policy sets `model_required` (§1.5).

const (
	modelKnown   = "known"
	modelUnknown = "unknown"
	// Scopes of a commit or seal (§1.5).
	scopeIn     = "in"
	scopeBefore = "before"
	scopeOff    = "off"
	// aliasFamily is the reserved family of exact alias IDs (§2.1, r2 M9).
	aliasFamily = "alias"
	// modelClears is how many person checks on distinct changes clear an agent's ID (§3.3).
	modelClears = 2
)

var (
	modelIDRE       = regexp.MustCompile(`^[a-z0-9._:/@\[\]-]{1,128}$`)
	modelFamilyRE   = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
	modelPrefixRE   = regexp.MustCompile(`^[a-z0-9._:/@\[\]-]{1,128}$`)
	modelTrailerRE  = regexp.MustCompile(`^([A-Za-z0-9-]+): (.+)$`)
	modelAliasParts = map[string]bool{"latest": true, "auto": true, "default": true, "preview": true}
)

// modelTable is the effective family table (§2.1): the built-in rows with the repository's prefixes,
// and the repository's exact alias IDs.
type modelTable struct {
	fams  []modelFamily
	alias map[string]bool
}

func builtinModelTable() modelTable {
	return modelTable{fams: append([]modelFamily{}, modelFamilies...), alias: map[string]bool{}}
}

// known reports whether name is a family of the table (never `alias`).
func (t modelTable) known(name string) bool {
	for _, f := range t.fams {
		if f.Name == name {
			return true
		}
	}
	return false
}

func (t modelTable) names() string {
	var out []string
	for _, f := range t.fams {
		out = append(out, f.Name)
	}
	return strings.Join(out, ", ")
}

// prefixMatches is modelFamilyOf's rule: id equals p, or continues it at `-` or `.`.
func prefixMatches(id, p string) bool {
	return id == p || strings.HasPrefix(id, p+"-") || strings.HasPrefix(id, p+".")
}

// buildModelTable applies a policy's model_families to the built-in table, refusing overlapping
// prefixes, moved built-in prefixes and malformed entries (§2.1, r1 M1, M2, r2 M9).
func buildModelTable(m map[string][]string) (modelTable, error) {
	t := builtinModelTable()
	builtin := map[string]string{} // built-in prefix -> family
	for _, f := range modelFamilies {
		for _, p := range f.Models {
			builtin[p] = f.Name
		}
	}
	for _, name := range sortedKeys(m) {
		list := m[name]
		if !modelFamilyRE.MatchString(name) {
			return t, fmt.Errorf("model_families: family %q must be 1-32 lowercase letters, digits or -", printableUnit(name))
		}
		if len(list) == 0 {
			return t, fmt.Errorf("model_families: family %s lists no model", name)
		}
		for _, p := range list {
			if !modelPrefixRE.MatchString(p) {
				return t, fmt.Errorf("model_families: %s lists %q, which is not a lowercase model ID", name, printableUnit(p))
			}
		}
		if name == aliasFamily {
			for _, p := range list {
				t.alias[p] = true
			}
			continue
		}
		replaced := false
		for i := range t.fams {
			if t.fams[i].Name == name {
				t.fams[i].Models, replaced = append([]string{}, list...), true
			}
		}
		if !replaced {
			t.fams = append(t.fams, modelFamily{Name: name, Models: append([]string{}, list...)})
		}
	}
	// No ID may match two families, and a built-in prefix (or an extension of one) stays in its family.
	for i, a := range t.fams {
		for _, p := range a.Models {
			for bp, bf := range builtin {
				if bf != a.Name && prefixMatches(p, bp) {
					return t, fmt.Errorf("model_families: %s lists %s, a model of the built-in family %s", a.Name, p, bf)
				}
			}
			for j, b := range t.fams {
				if i == j {
					continue
				}
				for _, q := range b.Models {
					if prefixMatches(p, q) || prefixMatches(q, p) {
						return t, fmt.Errorf("model_families: %s's %s and %s's %s overlap", a.Name, p, b.Name, q)
					}
				}
			}
		}
	}
	return t, nil
}

// modelInfo is a normalized declaration (§2.2).
type modelInfo struct {
	Raw    string   `json:"declared"`
	State  string   `json:"state"`
	Family string   `json:"family,omitempty"`
	IDs    []string `json:"ids,omitempty"`
	Why    string   `json:"why,omitempty"`
}

func (m modelInfo) idList() string { return strings.Join(m.IDs, ",") }

// modelOf normalizes a declaration: grammar holds the agent's trailer to §1.1's alphabet; a verifier's
// reported model is split and lowercased only (§1.4).
func modelOf(value string, t modelTable, grammar bool) modelInfo {
	info := modelInfo{Raw: value, State: modelUnknown}
	if strings.TrimSpace(value) == "" {
		info.Why = "declares no model"
		return info
	}
	parts := strings.Split(value, ",")
	if grammar && len(parts) > 8 {
		info.Why = "declares more than 8 models"
		return info
	}
	seen := map[string]bool{}
	family := ""
	for _, part := range parts {
		id := strings.ToLower(strings.TrimSpace(part))
		if id == "" {
			info.Why = "declares an empty model"
			return info
		}
		if grammar && !modelIDRE.MatchString(id) {
			info.Why = fmt.Sprintf("declares %q, which is not a model ID", printableUnit(part))
			return info
		}
		if t.alias[id] {
			info.Why = fmt.Sprintf("declares %s, an alias that names no fixed model", id)
			return info
		}
		match := id
		if i := strings.LastIndex(match, "/"); i >= 0 {
			match = match[i+1:]
		}
		if last := match[strings.LastIndexAny(match, "-.@:")+1:]; modelAliasParts[last] {
			info.Why = fmt.Sprintf("declares %s, an alias that names no fixed model", id)
			return info
		}
		got := ""
		for _, f := range t.fams {
			for _, p := range f.Models {
				if prefixMatches(match, p) {
					got = f.Name
				}
			}
		}
		if got == "" {
			info.Why = fmt.Sprintf("declares %s, which matches no model family", id)
			return info
		}
		if family != "" && got != family {
			info.Why = "declares models of two families"
			return info
		}
		family = got
		if !seen[id] {
			seen[id] = true
			info.IDs = append(info.IDs, id)
		}
	}
	sort.Strings(info.IDs)
	info.State, info.Family = modelKnown, family
	return info
}

// modelTrailer is the commit message's `Model:` declaration, read with the kernel's trailer grammar
// (the final block of `Key: value` lines after a blank line, as `Intent:` is bound): the value, how
// many Model trailers the block holds, and the Model-Config and Model-Attestation values.
func modelTrailer(body string) (value string, count int, config, attestation string) {
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	if len(lines) < 3 {
		return "", 0, "", ""
	}
	i := len(lines) - 1
	var found []string
	for ; i >= 0; i-- {
		m := modelTrailerRE.FindStringSubmatch(lines[i])
		if m == nil {
			break
		}
		switch m[1] {
		case "Model":
			found = append(found, m[2])
		case "Model-Config":
			config = m[2]
		case "Model-Attestation":
			attestation = m[2]
		}
	}
	if i < 0 || lines[i] != "" {
		return "", 0, "", ""
	}
	if len(found) == 1 {
		value = found[0]
	}
	return value, len(found), config, attestation
}

// declaredModel is commit body's normalized declaration under table t (two Model trailers are
// unparseable, so unknown).
func declaredModel(body string, t modelTable) modelInfo {
	value, n, _, _ := modelTrailer(body)
	if n > 1 {
		return modelInfo{Raw: value, State: modelUnknown, Why: "declares Model more than once"}
	}
	return modelOf(value, t, true)
}

// verifierModelIDs is a verifier's reported model as an ID set (§1.4): split on `,`, trimmed and
// lowercased, sorted and unique.
func verifierModelIDs(model string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range strings.Split(model, ",") {
		if id := strings.ToLower(strings.TrimSpace(p)); id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// modelScope judges scope at a point X (§1.5): the person's fast-lane policy at any revision, read
// once per revision with X's signatures, and the first opt-in in X's first-parent history.
type modelScope struct {
	ctx        context.Context
	root       string
	sigs       map[string][2]string
	pos        map[string]laneOrder
	fp         []string
	memo       map[string]*flPolicyAt
	firstOptIn int // the first-parent index of the first opt-in, -1 when none
}

type flPolicyAt struct {
	policy *fastLanePolicy // nil when there is no person's version, or it is invalid
	commit string          // the person's commit that set it
}

func newModelScope(ctx context.Context, root, x string, sigs map[string][2]string, pos map[string]laneOrder) *modelScope {
	m := &modelScope{ctx: ctx, root: root, sigs: sigs, pos: pos, memo: map[string]*flPolicyAt{}, firstOptIn: -1}
	m.fp = strings.Fields(gitOutput(ctx, root, "rev-list", "--first-parent", "--reverse", x))
	// Person versions change only where a person's policy commit lands, so the first opt-in is the
	// earliest such landing whose first-parent commit has model_required.
	for _, c := range strings.Fields(gitOutput(ctx, root, "--literal-pathspecs", "log", "--format=%H", "--end-of-options", x, "--", fastLanePath)) {
		o, ok := pos[c]
		if !ok || o.Pos < 0 || o.Pos >= len(m.fp) {
			continue
		}
		if p := m.policyAt(m.fp[o.Pos]).policy; p != nil && p.ModelRequired && (m.firstOptIn < 0 || o.Pos < m.firstOptIn) {
			m.firstOptIn = o.Pos
		}
	}
	return m
}

// policyAt is the person's fast-lane policy at rev, judged with X's signatures (as P11 reads its
// policy versions).
func (m *modelScope) policyAt(rev string) *flPolicyAt {
	if p, ok := m.memo[rev]; ok {
		return p
	}
	res := &flPolicyAt{}
	for _, c := range strings.Fields(gitOutput(m.ctx, m.root, "--literal-pathspecs", "log", "--format=%H", "--end-of-options", rev, "--", fastLanePath)) {
		if notAPersonCommit(m.ctx, m.root, m.sigs, c) {
			continue
		}
		res.commit = c
		if data, err := gitBytes(m.ctx, m.root, "show", c+":"+fastLanePath); err == nil {
			if p, err := parseFastLanePolicy(data); err == nil {
				res.policy = &p
			}
		}
		break
	}
	m.memo[rev] = res
	return res
}

// required reports whether the person's policy at rev sets model_required.
func (m *modelScope) required(rev string) bool {
	p := m.policyAt(rev).policy
	return p != nil && p.ModelRequired
}

// commitScope is a commit's scope at X: in when the person's policy at its landing's first parent
// sets model_required; else before the first opt-in, or off after it.
func (m *modelScope) commitScope(c string) string {
	o, ok := m.pos[c]
	if !ok || o.Pos <= 0 || o.Pos > len(m.fp) {
		return scopeBefore
	}
	if m.required(m.fp[o.Pos-1]) {
		return scopeIn
	}
	if m.firstOptIn >= 0 && o.Pos-1 >= m.firstOptIn {
		return scopeOff
	}
	return scopeBefore
}

// sealScope is a seal's scope: in when the person's policy at its S^1 sets model_required, else as a
// commit landing at S is (before or off).
func (m *modelScope) sealScope(sealedIn string) string {
	parent := strings.TrimSpace(gitOutput(m.ctx, m.root, "rev-parse", "--verify", "--quiet", sealedIn+"^1"))
	if len(parent) == 40 && m.required(parent) {
		return scopeIn
	}
	if s := m.commitScope(sealedIn); s != scopeIn {
		return s
	}
	return scopeOff
}

// cleanMerge reports whether c is a two-parent merge whose tree is exactly git's automatic merge of
// its parents (§1.2, r2 M1): written by git, so it carries no model of its own.
func cleanMerge(ctx context.Context, root, c string) bool {
	f := strings.Fields(gitOutput(ctx, root, "rev-list", "--parents", "-n", "1", c))
	return len(f) == 3 && mergeTreeClean(ctx, root, c, f[1], f[2])
}
