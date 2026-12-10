package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// The earned review fast lane (docs/plans/p9-fast-lane-spec.md, VD-p9-fast-lane-2026-12-07,
// CLI-INV-148..158): an independent verifier key, run in a protected CI job, may seal a "kept" review
// of an agent's small, fully tested change once that agent's lane is open. This file holds what every
// part reads: the key roles, the model-family table and the policy.

const (
	fastLanePath          = ".proofbound/fast-lane.json"
	fastLaneSchema        = "proofbound.fast-lane.v1"
	fastLaneRecordSchema  = "proofbound.fast-lane-record.v1"
	fastLaneSweepSchema   = "proofbound.fast-lane-sweep.v1"
	fastLaneAnswersSchema = "proofbound.fast-lane-answers.v1"
	fastLaneSampleTag     = "proofbound.fast-lane.sample.v1"
	fastLaneRecordPrefix  = verdictsDir + "FL-"
	verifierKeyPrefix     = "fl-"
	agentKeyPrefix        = "ag-"

	fastLaneDefaultEarnAfter = 5
	fastLaneMinEarnAfter     = 2
	fastLaneMaxEarnAfter     = 1000
	fastLaneDefaultLines     = 200
	fastLaneMaxLines         = 1000
	fastLaneDefaultSample    = 10
	// fastLanePauseAt is how many unchecked spot checks pause a lane (§2, round 1 M1).
	fastLanePauseAt = 2
)

func fastLaneRecordPath(sha string) string { return fastLaneRecordPrefix + sha[:12] + ".json" }

// isVerifierKey and isAgentKey read a key's role from its name alone (CLI-INV-148, round 1 H2): the
// policy never decides it, so deleting or editing the policy never turns either into a person's key.
func isVerifierKey(name string) bool { return strings.HasPrefix(name, verifierKeyPrefix) }
func isAgentKey(name string) bool    { return strings.HasPrefix(name, agentKeyPrefix) }

// isMachineKey is a key that never counts as a person's review, anywhere: a verifier's, an agent's,
// or an outcome key (P11, CLI-INV-169), which signs outcome records and nothing else.
func isMachineKey(name string) bool { return isVerifierKey(name) || isAgentKey(name) || isOpsKey(name) }

// modelFamily is one row of the closed family table (CLI-INV-156): the git authorship markers that
// name it and the model-name prefixes a verifier's reply may report. Adding a family is a code change.
type modelFamily struct {
	Name    string
	Markers []string
	Models  []string
}

var modelFamilies = []modelFamily{
	{Name: "anthropic", Markers: []string{"claude", "anthropic.com"}, Models: []string{"claude"}},
	{Name: "openai", Markers: []string{"codex", "openai"}, Models: []string{"gpt", "o1", "o3", "o4", "codex", "chatgpt"}},
	{Name: "google", Markers: []string{"gemini"}, Models: []string{"gemini"}},
}

// markerFamily is the family a git identity's agent marker names: "" when it names a coding agent
// with no family (Copilot, Cursor, Devin, Aider, Windsurf, [bot], Amazon Q) or markers of two
// families, and ok false when it names no coding agent at all.
func markerFamily(ident string) (family string, ok bool) {
	if !agentName(ident) {
		return "", false
	}
	l := strings.ToLower(ident)
	for _, f := range modelFamilies {
		for _, m := range f.Markers {
			if strings.Contains(l, m) {
				if family != "" && family != f.Name {
					return "", true
				}
				family = f.Name
			}
		}
	}
	return family, true
}

// modelFamilyOf maps a reported model name to its family ("" when no prefix matches). A reply that
// names several models (Claude Code's modelUsage) maps only when every one is of the same family.
func modelFamilyOf(model string) string {
	family := ""
	for _, m := range strings.Split(model, ",") {
		m = strings.ToLower(strings.TrimSpace(m))
		if m == "" {
			return ""
		}
		got := ""
		for _, f := range modelFamilies {
			for _, p := range f.Models {
				if m == p || strings.HasPrefix(m, p+"-") || strings.HasPrefix(m, p+".") {
					got = f.Name
				}
			}
		}
		if got == "" || (family != "" && got != family) {
			return ""
		}
		family = got
	}
	return family
}

// flVerifier and flAgent are the policy's entries.
type flVerifier struct {
	Key         string   `json:"key"`
	ModelFamily string   `json:"model_family"`
	Command     []string `json:"command"`
}

type flAgent struct {
	Key         string `json:"key"`
	ModelFamily string `json:"model_family"`
}

// fastLanePolicy is .proofbound/fast-lane.json (CLI-INV-148). The numbers are pointers on the wire so
// an absent one takes its default and an explicit 0 (sample_percent) stays 0.
type fastLanePolicy struct {
	Schema           string       `json:"schema"`
	Verifiers        []flVerifier `json:"verifiers"`
	Agents           []flAgent    `json:"agents"`
	Workflow         string       `json:"workflow"`
	EarnAfterRaw     *int         `json:"earn_after,omitempty"`
	MaxLinesRaw      *int         `json:"max_changed_lines,omitempty"`
	SamplePercentRaw *int         `json:"sample_percent,omitempty"`
	// P12 (CLI-INV-176, CLI-INV-177): the opt-in point and the repository's family map.
	ModelRequired bool                `json:"model_required,omitempty"`
	ModelFamilies map[string][]string `json:"model_families,omitempty"`
	// Filled from the raw values (or their defaults) by parseFastLanePolicy.
	EarnAfter     int `json:"-"`
	MaxLines      int `json:"-"`
	SamplePercent int `json:"-"`
	// Blob is the policy file's blob id, Commit the commit that last set it (a person's).
	Blob   string `json:"-"`
	Commit string `json:"-"`
	// models is the effective family table (built-in plus model_families).
	models modelTable
}

// modelTable is the policy's effective family table (the built-in one for a zero policy).
func (p *fastLanePolicy) modelTable() modelTable {
	if p == nil || p.models.fams == nil {
		return builtinModelTable()
	}
	return p.models
}

// verifier is the policy's verifier entry for key, nil when it lists none.
func (p *fastLanePolicy) verifier(key string) *flVerifier {
	for i := range p.Verifiers {
		if p.Verifiers[i].Key == key {
			return &p.Verifiers[i]
		}
	}
	return nil
}

// agentFamily is the declared family of agent key, "" when the policy lists none.
func (p *fastLanePolicy) agentFamily(key string) string {
	for _, a := range p.Agents {
		if a.Key == key {
			return a.ModelFamily
		}
	}
	return ""
}

func checkCommandWords(words []string) error {
	if len(words) == 0 {
		return errors.New("command is empty")
	}
	if len(words) > agentMaxArgs {
		return fmt.Errorf("command has more than %d words", agentMaxArgs)
	}
	for i, a := range words {
		if (i == 0 && strings.TrimSpace(a) == "") || strings.ContainsAny(a, "\n\r\x00") {
			return fmt.Errorf("command word %d must be one line (and the first not empty)", i+1)
		}
	}
	return nil
}

// parseFastLanePolicy reads the policy strictly: unknown fields, an unknown family, a key without its
// role's prefix, a duplicate key and an out-of-range number are all refused.
func parseFastLanePolicy(raw []byte) (fastLanePolicy, error) {
	var p fastLanePolicy
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return p, fmt.Errorf("%s is invalid: %v", fastLanePath, err)
	}
	if dec.More() {
		return p, fmt.Errorf("%s is invalid: trailing data", fastLanePath)
	}
	bad := func(format string, a ...any) (fastLanePolicy, error) {
		return p, fmt.Errorf("%s is invalid: "+format, append([]any{fastLanePath}, a...)...)
	}
	if p.Schema != fastLaneSchema {
		return bad("schema must be %q", fastLaneSchema)
	}
	if len(p.Verifiers) == 0 {
		return bad("it lists no verifier")
	}
	table, err := buildModelTable(p.ModelFamilies)
	if err != nil {
		return bad("%v", err)
	}
	p.models = table
	knownFamily := func(name string) bool { return name != aliasFamily && table.known(name) }
	familyNames := table.names
	seen := map[string]bool{}
	for _, v := range p.Verifiers {
		switch {
		case !isVerifierKey(v.Key) || !keyNameFileRE.MatchString(v.Key):
			return bad("verifier key %q must be a key name starting %q", printableUnit(v.Key), verifierKeyPrefix)
		case seen[v.Key]:
			return bad("key %s is listed twice", v.Key)
		case !knownFamily(v.ModelFamily):
			return bad("verifier %s has unknown model_family %q (known: %s)", v.Key, printableUnit(v.ModelFamily), familyNames())
		}
		if err := checkCommandWords(v.Command); err != nil {
			return bad("verifier %s: %v", v.Key, err)
		}
		seen[v.Key] = true
	}
	for _, a := range p.Agents {
		switch {
		case !isAgentKey(a.Key) || !keyNameFileRE.MatchString(a.Key):
			return bad("agent key %q must be a key name starting %q", printableUnit(a.Key), agentKeyPrefix)
		case seen[a.Key]:
			return bad("key %s is listed twice", a.Key)
		case !knownFamily(a.ModelFamily):
			return bad("agent %s has unknown model_family %q (known: %s)", a.Key, printableUnit(a.ModelFamily), familyNames())
		}
		seen[a.Key] = true
	}
	if !strings.HasPrefix(p.Workflow, ".github/workflows/") || checkAreaPattern(p.Workflow) != nil || strings.HasSuffix(p.Workflow, "/") {
		return bad("workflow must name a file under .github/workflows/")
	}
	p.EarnAfter, p.MaxLines, p.SamplePercent = fastLaneDefaultEarnAfter, fastLaneDefaultLines, fastLaneDefaultSample
	if p.EarnAfterRaw != nil {
		p.EarnAfter = *p.EarnAfterRaw
	}
	if p.MaxLinesRaw != nil {
		p.MaxLines = *p.MaxLinesRaw
	}
	if p.SamplePercentRaw != nil {
		p.SamplePercent = *p.SamplePercentRaw
	}
	switch {
	case p.EarnAfter < fastLaneMinEarnAfter || p.EarnAfter > fastLaneMaxEarnAfter:
		return bad("earn_after must be %d..%d", fastLaneMinEarnAfter, fastLaneMaxEarnAfter)
	case p.MaxLines < 1 || p.MaxLines > fastLaneMaxLines:
		return bad("max_changed_lines must be 1..%d", fastLaneMaxLines)
	case p.SamplePercent < 0 || p.SamplePercent > 100:
		return bad("sample_percent must be 0..100")
	}
	return p, nil
}

// fastLaneSigs memoizes signaturesAt over a point's whole history, by repository and point: a lane,
// a person's version and an eligibility check at the same point share one git call.
var fastLaneSigs = struct {
	sync.Mutex
	m map[string]map[string][2]string
}{m: map[string]map[string][2]string{}}

// historySignatures is every commit reachable from point, checked against point's keys.
func historySignatures(ctx context.Context, root, point string) map[string][2]string {
	if sha, err := resolveCommit(ctx, root, point); err == nil {
		point = sha // the memo is by commit id, never by a name such as HEAD that moves
	}
	k := root + "\x00" + point
	fastLaneSigs.Lock()
	if s, ok := fastLaneSigs.m[k]; ok {
		fastLaneSigs.Unlock()
		return s
	}
	fastLaneSigs.Unlock()
	s, err := signaturesAt(ctx, root, point, []string{point})
	if err != nil {
		return map[string][2]string{}
	}
	fastLaneSigs.Lock()
	if len(fastLaneSigs.m) > 256 {
		fastLaneSigs.m = map[string]map[string][2]string{}
	}
	fastLaneSigs.m[k] = s
	fastLaneSigs.Unlock()
	return s
}

// machineSigned is the ag- or fl- key that verifiably signed c ("" when none did), by point's keys.
func machineSigned(sigs map[string][2]string, c string) string {
	if s := sigs[c]; s[0] == sigVerified && isMachineKey(s[1]) {
		return s[1]
	}
	return ""
}

// notAPersonCommit is the fast-lane rule for whose version counts (round 2 M-f): a commit that names
// a coding agent, or that an ag- or fl- key signed, is never a person's (the marker alone is
// self-declared, so a signature without one still counts against it).
func notAPersonCommit(ctx context.Context, root string, sigs map[string][2]string, c string) bool {
	return commitHasAgent(ctx, root, c) || machineSigned(sigs, c) != ""
}

// fastLanePersonVersionAt is personVersionAt's fast-lane variant (§3.1): path as a person last
// committed it at or before rev, skipping commits that name an agent and commits signed by an ag- or
// fl- key (checked against rev's keys). setter is the newest commit passed over, "" when none.
func fastLanePersonVersionAt(ctx context.Context, root, rev, path string) (raw []byte, found bool, setter string) {
	sigs := historySignatures(ctx, root, rev)
	for _, c := range strings.Fields(gitOutput(ctx, root, "--literal-pathspecs", "log", "--format=%H", "--end-of-options", rev, "--", path)) {
		if notAPersonCommit(ctx, root, sigs, c) {
			if setter == "" {
				setter = c
			}
			continue
		}
		data, err := gitBytes(ctx, root, "show", c+":"+path)
		if err != nil {
			return nil, false, setter // a person deleted it
		}
		return data, true, setter
	}
	return nil, false, setter
}

// fastLanePolicyAt is the policy as a person last committed it at rev (CLI-INV-148): found false
// means the fast lane is off; err is an invalid person's file, which closes every lane.
func fastLanePolicyAt(ctx context.Context, root, rev string) (p fastLanePolicy, found bool, err error) {
	raw, found, _ := fastLanePersonVersionAt(ctx, root, rev, fastLanePath)
	if !found {
		return p, false, nil
	}
	p, err = parseFastLanePolicy(raw)
	p.Blob = blobID(ctx, root, raw)
	return p, true, err
}

// blobID is git's blob id of data in root's object format.
func blobID(ctx context.Context, root string, data []byte) string {
	out, err := gitBytesInput(ctx, root, string(data), "hash-object", "--stdin")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// sortedKeys returns a map's keys, sorted.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// keyNameOf is the key name a reviewer field names.
func keyNameOf(reviewer string) string { return pbwarranty.KeyName(reviewer) }
