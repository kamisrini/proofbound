package cli

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// An auditor takes the evidence away (docs/plans/ui-functional-spec.md 1e, CLI-INV-90): two CSV files
// with fixed columns, and the evidence pack, a zip of the committed records the audit read for the
// period's commits at the range's head. Nothing is signed; nothing outside the patterns is ever read.

// csvCell keeps a spreadsheet from reading a cell as a formula.
func csvCell(s string) string {
	if s != "" && strings.ContainsAny(s[:1], "=+-@\t\r") {
		return "'" + s
	}
	return s
}

func writeCSV(rows [][]string) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	for _, row := range rows {
		cells := make([]string, len(row))
		for i, c := range row {
			cells[i] = csvCell(c)
		}
		if err := w.Write(cells); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

// controlsCSV is controls.csv: control, question, state, count, basis, command.
func controlsCSV(rep auditReport) ([]byte, error) {
	rows := [][]string{{"control", "question", "state", "count", "basis", "command"}}
	for _, c := range rep.Controls {
		rows = append(rows, []string{c.ID, c.Question, c.State, c.Count, c.Basis, c.Command})
	}
	return writeCSV(rows)
}

// exceptionCause is an exception's cause without its quoted subject: 1b's words for a C1 exception,
// the exception's own text otherwise.
func exceptionCause(e auditException, subject string, states map[string]commitStateView) string {
	if e.Kind == "gate" {
		if sv, ok := states[e.Commit]; ok && len(sv.Causes) > 0 {
			var words []string
			for _, c := range sv.Causes {
				words = append(words, c.Words)
			}
			return strings.Join(words, " ")
		}
	}
	text := e.Text
	if q := strconv.Quote(subject); strings.HasPrefix(text, q) {
		text = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(text, q), ":"))
	}
	return text
}

// exceptionsCSV is exceptions.csv: exception_id, kind, control, commit, change, subject, cause,
// outcome, outcome_by.
func exceptionsCSV(rep auditReport, states map[string]commitStateView) ([]byte, error) {
	subjects := map[string]string{}
	for _, c := range rep.Commits {
		subjects[c.Commit] = c.Subject
	}
	rows := [][]string{{"exception_id", "kind", "control", "commit", "change", "subject", "cause", "outcome", "outcome_by"}}
	for _, e := range rep.Exceptions {
		outcome, by := "open", ""
		if e.Outcome != nil {
			outcome, by = e.Outcome.Outcome, e.Outcome.By
			if !e.Outcome.Verified {
				outcome = "record invalid"
			}
		}
		rows = append(rows, []string{e.ID, e.Kind, e.Control, e.Commit, states[e.Commit].Change, subjects[e.Commit], exceptionCause(e, subjects[e.Commit], states), outcome, by})
	}
	return writeCSV(rows)
}

var (
	packReviewRE  = regexp.MustCompile(`^docs/verification/verdicts/(?:OV|RR)-([0-9a-f]{12})-[1-9][0-9]*\.md(?:\.sig)?$`)
	packRecordRE  = regexp.MustCompile(`^docs/verification/verdicts/(?:AREA|TESTS|PROV|AGENT|FIXFWD)-([0-9a-f]{12})\.json$`)
	packGateRE    = regexp.MustCompile(`^gates/ready-([0-9a-f]{12})\.yaml$`)
	packOutcomeRE = regexp.MustCompile(`^\.proofbound/outcomes/[a-z]+(?:-[a-z]+)*-([0-9a-f]{12})\.json$`)
	packWaiverRE  = regexp.MustCompile(`^\.proofbound/waivers/([a-z0-9]+(?:-[a-z0-9]+)*)\.json$`)
	packKeyRE     = regexp.MustCompile(`^\.proofbound/keys/([^/]+)\.pub$`)
	waiverUsedRE  = regexp.MustCompile(`\(waiver ([a-z0-9]+(?:-[a-z0-9]+)*), until `)
)

// evidenceScope is what the pack may hold for one range.
type evidenceScope struct {
	commits      map[string]bool // the period's commits' 12-hex prefixes
	attestation  string          // .proofbound/attestations/<base12>-<head12>.json
	waivers      map[string]bool
	warrantyRoot string // docs/warranties/<x>/ of the issued release at the head, or ""
}

// packAllowed reports whether path matches one of the pack's exact patterns (never `..`, a leading
// `/`, or any other file under .proofbound/keys/).
func (sc evidenceScope) packAllowed(path string) bool {
	if strings.HasPrefix(path, "/") || strings.Contains(path, "..") || strings.Contains(path, "\\") {
		return false
	}
	for _, re := range []*regexp.Regexp{packReviewRE, packRecordRE, packGateRE, packOutcomeRE} {
		if m := re.FindStringSubmatch(path); m != nil {
			return sc.commits[m[1]]
		}
	}
	if m := packWaiverRE.FindStringSubmatch(path); m != nil {
		return sc.waivers[m[1]]
	}
	if m := packKeyRE.FindStringSubmatch(path); m != nil {
		return keyNameFileRE.MatchString(m[1])
	}
	if path == sc.attestation {
		return true
	}
	if sc.warrantyRoot != "" {
		rest, ok := strings.CutPrefix(path, sc.warrantyRoot+"/")
		return ok && rest != "" && !strings.Contains(rest, "/")
	}
	return false
}

// evidenceScopeOf is the scope of rep's range at its head.
func evidenceScopeOf(ctx context.Context, root string, rep auditReport) evidenceScope {
	sc := evidenceScope{commits: map[string]bool{}, waivers: map[string]bool{}, attestation: attestationsDir + "/" + rep.Base[:12] + "-" + rep.Head[:12] + ".json"}
	for _, c := range rep.Commits {
		sc.commits[c.Commit[:12]] = true
	}
	for _, c := range rep.Controls {
		if c.ID != "C2" {
			continue
		}
		for _, e := range c.Evidence {
			for _, m := range waiverUsedRE.FindAllStringSubmatch(e.Text, -1) {
				sc.waivers[m[1]] = true
			}
		}
	}
	sc.warrantyRoot = releasedAt(ctx, root, rep.Head)
	return sc
}

const evidenceReadme = `Proofbound evidence pack: %s..%s

This is an auditor's working copy of the records behind the audit of this period, each file exactly
as committed at %s (the range's head). It is not the buyer-facing signed warranty bundle, which is
included under docs/warranties/ when one was issued.

  transcript.json   every control, its answer and evidence, and each exception with its outcome
  controls.csv      one row per control: control, question, state, count, basis, command
  exceptions.csv    one row per exception: id, kind, control, commit, change, subject, cause, outcome
  docs/verification/verdicts/   review records (OV, RR with their .sig; AREA, TESTS, PROV, AGENT,
                    FIXFWD carry their signature inside)
  gates/            readiness gates
  .proofbound/      outcomes, the attestation of this range, waivers, declared public keys

How to check it: clone the repository at %s and run
  proofbound check %s
For an issued warranty:
  proofbound warranty verify <file> --repo <clone> --trust-key <fingerprint>
`

// evidencePack builds proofbound-evidence-<base12>-<head12>.zip. Every entry is `git show
// <head>:<path>` for an allowed path, plus the transcript, the CSVs and README.txt; names are sorted and
// every entry's modified time is the head's committer time.
func evidencePack(ctx context.Context, root string, rep auditReport, transcriptJSON, controls, exceptions []byte) (string, []byte, error) {
	head := rep.Head
	when, err := time.Parse(time.RFC3339, strings.TrimSpace(gitOutput(ctx, root, "log", "-1", "--format=%cI", head)))
	if err != nil {
		return "", nil, fmt.Errorf("evidence pack: cannot read the committer time of %s", short(head, 12))
	}
	sc := evidenceScopeOf(ctx, root, rep)
	files := map[string][]byte{
		"README.txt":      []byte(fmt.Sprintf(evidenceReadme, rep.Base[:12], head[:12], head, head, rep.Base[:12])),
		"transcript.json": transcriptJSON,
		"controls.csv":    controls,
		"exceptions.csv":  exceptions,
	}
	listing := gitOutput(ctx, root, "-c", "core.quotePath=false", "ls-tree", "-r", "--name-only", head, "--", verdictsDir, "gates/", outcomesDir+"/", attestationsDir+"/", waiversDir+"/", pbwarranty.KeysDir+"/", "docs/warranties/")
	for _, p := range strings.Split(listing, "\n") {
		if p = strings.TrimSpace(p); p == "" || !sc.packAllowed(p) {
			continue
		}
		data, err := gitBytes(ctx, root, "show", head+":"+p)
		if err != nil {
			return "", nil, fmt.Errorf("evidence pack: cannot read %s at %s", printableUnit(p), short(head, 12))
		}
		files[p] = data
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate, Modified: when})
		if err != nil {
			return "", nil, err
		}
		if _, err := w.Write(files[n]); err != nil {
			return "", nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("proofbound-evidence-%s-%s.zip", rep.Base[:12], head[:12]), buf.Bytes(), nil
}

// serveExport answers /export/controls.csv, /export/exceptions.csv and /export/evidence.zip, for the
// period and, with asof, for that moment.
func (s *uiServer) serveExport(w http.ResponseWriter, r *http.Request, what string) {
	var v uiView
	var status int
	var err error
	if asof := r.URL.Query().Get("asof"); asof != "" {
		v, status, err = s.viewAsOf(r.Context(), r.URL.Query().Get("base"), asof)
	} else {
		v, status, err = s.view(r.Context(), r.URL.Query().Get("base"))
	}
	if err != nil {
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	rep := v.Report
	controls, err := controlsCSV(rep)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	exceptions, err := exceptionsCSV(rep, v.States)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	name, body, ctype := "", []byte(nil), "text/csv; charset=utf-8"
	switch what {
	case "controls.csv":
		name, body = fmt.Sprintf("proofbound-controls-%s-%s.csv", rep.Base[:12], rep.Head[:12]), controls
	case "exceptions.csv":
		name, body = fmt.Sprintf("proofbound-exceptions-%s-%s.csv", rep.Base[:12], rep.Head[:12]), exceptions
	default:
		name, body, err = evidencePack(r.Context(), s.root, rep, v.transcript, controls, exceptions)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		ctype = "application/zip"
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(body)
}
