package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"sort"
	"strings"
)

// The page notices new work (docs/plans/ui-functional-spec.md 1i, CLI-INV-94), and the time rail's
// words (1h, CLI-INV-93).

// liveState is HEAD and a hash of the sorted paths and blob ids of HEAD's review, outcome and
// attestation records. Git only: no store, no sync, no lock. Agent sessions never move it.
type liveState struct {
	Head    string `json:"head"`
	Records string `json:"records"`
}

func readLiveState(ctx context.Context, root string) liveState {
	head := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", "HEAD"))
	var entries []string
	for _, line := range strings.Split(gitOutput(ctx, root, "-c", "core.quotePath=false", "ls-tree", "-r", "HEAD", "--", verdictsDir, outcomesDir+"/", attestationsDir+"/"), "\n") {
		meta, path, ok := strings.Cut(line, "\t")
		if f := strings.Fields(meta); ok && len(f) == 3 {
			entries = append(entries, path+"\x00"+f[2])
		}
	}
	sort.Strings(entries)
	sum := sha256.Sum256([]byte(strings.Join(entries, "\n")))
	return liveState{Head: head, Records: hex.EncodeToString(sum[:])}
}

// serveState answers GET /state. It never takes the request gate.
func (s *uiServer) serveState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, readLiveState(r.Context(), s.root))
}

// railPoint is one moment of the time rail with what happened at it.
type railPoint struct {
	Commit auditCommit
	Words  string
}

// railWords says what a commit of the period did, from its class and the records it adds.
func railWords(c auditCommit, added []string, reviewStatus func(path string) string) string {
	var words []string
	has := func(prefix string) bool {
		for _, p := range added {
			if strings.HasPrefix(p, prefix) {
				return true
			}
		}
		return false
	}
	for _, p := range added {
		if base, ok := strings.CutPrefix(p, verdictsDir+"OV-"); ok && strings.HasSuffix(base, ".md") {
			switch reviewStatus(p) {
			case "NEEDS_WORK":
				words = append(words, "review signed: needs work")
			case "ACCEPTABLE":
				words = append(words, "review signed: passed")
			default:
				words = append(words, "review recorded")
			}
			break
		}
	}
	agent := ""
	if len(c.Agents) > 0 {
		agent = "agent "
	}
	switch c.Class {
	case classClaimed:
		words = append(words, agent+"change")
	case classUncovered:
		words = append(words, agent+"change without a spec")
	case classWaived:
		words = append(words, "waived change")
	}
	switch {
	case has("docs/warranties/"):
		words = append(words, "warranty issued")
	case has(outcomesDir + "/"):
		words = append(words, "outcome recorded")
	case has(attestationsDir + "/"):
		words = append(words, "transcript countersigned")
	case has(waiversDir + "/"):
		words = append(words, "waiver signed")
	}
	if len(words) == 0 {
		switch {
		case has("specs/"), has("openspec/"):
			words = append(words, "spec written")
		case has(".proofbound/keys/"):
			words = append(words, "key declared")
		default:
			words = append(words, "docs or records")
		}
	}
	return strings.Join(words, ", ")
}

// railPoints are the period's commits for the time rail, each with its words, from one git log.
func railPoints(ctx context.Context, root string, rep auditReport) []railPoint {
	added := map[string][]string{}
	cur := ""
	for _, line := range strings.Split(gitOutput(ctx, root, "-c", "core.quotePath=false", "log", "--no-renames", "--diff-filter=AM", "--name-only", "--format=C%H", rep.Base+".."+rep.Head, "--"), "\n") {
		if sha, ok := strings.CutPrefix(line, "C"); ok && len(sha) == 40 {
			cur = sha
			continue
		}
		if line = strings.TrimSpace(line); line != "" && cur != "" {
			added[cur] = append(added[cur], line)
		}
	}
	out := make([]railPoint, 0, len(rep.Commits))
	for _, c := range rep.Commits {
		sha := c.Commit
		status := func(path string) string {
			data, err := gitBytes(ctx, root, "show", sha+":"+path)
			if err != nil {
				return ""
			}
			return ovStatus(path, data)
		}
		out = append(out, railPoint{Commit: c, Words: railWords(c, added[sha], status)})
	}
	return out
}
