package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kamisrini/proofbound/kernel/internal/store"
)

// `proofbound ui` (U1, docs/plans/ui-u1-audit-room-spec.md, CLI-INV-37..41): a loopback server for the
// Audit room. It holds the store only while it answers one request.

//go:embed uikit
var uiKit embed.FS

// controlWord is the reader's word for a control state (also the regulatory dossier's).
func controlWord(state string) string {
	return map[string]string{auditHeld: "Passed", auditExcepted: "Exception", auditListed: "Disclosed", auditNone: "Not assessed"}[state]
}

// outcomeWord is the reader's word for an exception's outcome.
func outcomeWord(o string) string {
	return map[string]string{"accepted": "Risk accepted", "fixed": "Fixed", "reverted": "Reverted", outcomeFixedForward: "Fixed forward"}[o]
}

var uiPage = template.Must(template.New("audit.html").Funcs(template.FuncMap{
	"short": func(s string) string { return short(s, 12) },
	// headline is what a collapsed section shows on its closed line (CLI-INV-126).
	"headline": headline,
	// printable is printableUnit for text an agent wrote (CLI-INV-127).
	"printable": printableUnit,
	// inc numbers a 0-based index from 1 (the See it yourself steps, CLI-INV-134).
	"inc":   func(i int) int { return i + 1 },
	"lower": strings.ToLower,
	// label is the reader's word for a control state; the JSON keeps the state itself.
	"label":        controlWord,
	"outcomeLabel": outcomeWord,
	// kindLabel names an exception kind; a C1 ("gate") exception is titled by its cause (c1Label).
	"kindLabel": func(k string) string {
		return map[string]string{"gate": "Claiming commit not passing", "uncovered": "Code without a spec", "warranty": "Warranty does not verify", "trust": "Change to signing or the check", "order": "Spec written with or after its code", "self-review": "Reviewed by its own author or owner", "signature": "Signature does not verify", "area": "Change outside its declared area", "tests": "Change its tests do not catch", "provenance": "Provenance record does not verify"}[k]
	},
	"join":         func(xs []string) string { return strings.Join(xs, ", ") },
	"lineID":       lineID,
	"codeSegs":     codeSegs,
	"anchor":       commitAnchor,
	"gt10":         func(n int) bool { return n > 10 },
	"jumpLine":     jumpLineOf,
	"testsSummary": testsSummary,
	"agentWord":    agentWord,
	"seenWords":    seenWords,
	// decidedAt is "decided before" for a question key (CLI-INV-161).
	"decidedAt": func(by map[string]*decidedBefore, format string, a ...any) *decidedBefore {
		return by[fmt.Sprintf(format, a...)]
	},
	// agentAt is the agent's answer to a question key, if any (agent-reviewer-spec §1.3).
	"agentAt": func(by map[string]agentItem, format string, a ...any) *agentItem {
		if it, ok := by[fmt.Sprintf(format, a...)]; ok {
			return &it
		}
		return nil
	},
	// mapReason is the one-line reason a control maps to a criterion (frameworks.go, CLI-INV-65).
	"mapReason": func(control string, ref frameworkRef) string {
		for _, e := range frameworkMap[control] {
			if e.frameworkRef == ref {
				return e.Reason
			}
		}
		return ""
	},
	"frameworkCaveat": func() string { return frameworkCaveat },
	"frameworkDocURL": func() string { return frameworkDocURL },
	"dict": func(kv ...any) map[string]any {
		m := map[string]any{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	},
	"stateClass": func(state string) string {
		switch state {
		case promiseProven:
			return "passed"
		case promiseNotKept:
			return "exception"
		case promiseStale, promiseUnsure:
			return "disclosed"
		case promiseCodeChanged:
			return "codechanged" // its own class, never "none" (CLI-INV-144)
		case promiseNotKeptProduction:
			return "exception"
		}
		if strings.HasPrefix(state, promiseSuspect) {
			return "suspect" // P11: an open suspect in production (CLI-INV-174)
		}
		return "none"
	},
}).ParseFS(uiKit, "uikit/*.html"))

const uiMaxBody = 16 << 10

// uiMaxReviewBody bounds a Review bench request: promises plus at most areaMaxTotal area decisions.
const uiMaxReviewBody = 1 << 20

type uiOptions struct {
	base string
	port int
	open bool
	// bundle, trustKey and repo are `ui --bundle <dir> [--trust-key <fp>] [--repo <clone>]` (CLI-INV-60).
	bundle, trustKey, repo string
	// agentReview is `--agent-review`, accepted and a no-op since the agent reviewer is on by default;
	// noAgentReview is `--no-agent-review`: this session never asks it
	// (VD-agent-reviewer-on-by-default-d6238a).
	agentReview, noAgentReview bool
	// keys are `--key <file>`, repeatable: more keys this person may act with (CLI-INV-130).
	keys []string
}

// agentOnFor is whether a `ui` session may ask the agent reviewer: on by default, off with
// --no-agent-review or for a bundle (VD-agent-reviewer-on-by-default-d6238a). newUIServer leaves it
// off; runUI sets it from here.
func agentOnFor(opts uiOptions) bool { return !opts.noAgentReview && opts.bundle == "" }

// parseUI accepts `ui [--base <ref>] [--port <n>] [--open]`, each flag at most once.
func parseUI(args []string) (uiOptions, bool) {
	opts := uiOptions{}
	if len(args) == 0 || args[0] != "ui" {
		return opts, false
	}
	seen := map[string]bool{}
	rest := args[1:]
	for len(rest) > 0 {
		flag := rest[0]
		if flag == "--key" { // repeatable (CLI-INV-130)
			if len(rest) < 2 || rest[1] == "" || strings.HasPrefix(rest[1], "-") {
				return opts, false
			}
			opts.keys = append(opts.keys, rest[1])
			rest = rest[2:]
			continue
		}
		if seen[flag] {
			return opts, false
		}
		seen[flag] = true
		switch flag {
		case "--open":
			opts.open = true
			rest = rest[1:]
		case "--agent-review": // on by default since VD-agent-reviewer-on-by-default-d6238a; still accepted
			opts.agentReview = true
			rest = rest[1:]
		case "--no-agent-review":
			opts.noAgentReview = true
			rest = rest[1:]
		case "--bundle", "--trust-key", "--repo":
			if len(rest) < 2 || rest[1] == "" || strings.HasPrefix(rest[1], "-") {
				return opts, false
			}
			switch flag {
			case "--bundle":
				opts.bundle = rest[1]
			case "--trust-key":
				opts.trustKey = rest[1]
			default:
				opts.repo = rest[1]
			}
			rest = rest[2:]
		case "--base", "--port":
			if len(rest) < 2 || rest[1] == "" || strings.HasPrefix(rest[1], "-") {
				return opts, false
			}
			if flag == "--base" {
				opts.base = rest[1]
			} else {
				n, err := strconv.Atoi(rest[1])
				if err != nil || n < 0 || n > 65535 || strconv.Itoa(n) != rest[1] {
					return opts, false
				}
				opts.port = n
			}
			rest = rest[2:]
		default:
			return opts, false
		}
	}
	// --trust-key and --repo only mean something for a bundle; a bundle has no period (CLI-INV-60) and
	// nobody acts on it, so it takes no --key (CLI-INV-130).
	if opts.bundle != "" && len(opts.keys) > 0 {
		return opts, false
	}
	if opts.bundle == "" && (opts.trustKey != "" || opts.repo != "") || opts.bundle != "" && (opts.base != "" || opts.agentReview || opts.noAgentReview) || opts.agentReview && opts.noAgentReview {
		return opts, false
	}
	return opts, true
}

type uiServer struct {
	// token opens the page for the person (the terminal link); agentToken only reads, by bearer, and
	// is what .proofbound/ui.json holds (review ui-u2-review-20261122 F1).
	root, databaseURL, defaultBase, token, agentToken string
	port                                              int
	// agentReview: the agent reviewer may be asked (false with --no-agent-review or a bundle;
	// VD-agent-reviewer-on-by-default-d6238a).
	agentReview bool
	// keyPaths are --key's files (CLI-INV-130); empty, the page acts with the machine's key alone.
	keyPaths []string
	// gate lets one request compute at a time; a later one waits up to wait for it, then gets 503,
	// so a reload during a slow first sync shows the answer instead of "busy" (owner try-out).
	gate chan struct{}
	wait time.Duration
	// compute syncs and computes the audit and the promises of a resolved base; tests replace it.
	compute func(ctx context.Context, base string) (ledgerView, string, error)
	// carry is CLI-INV-111 for the bench (nil: nothing carried, as in tests that stub the ledger);
	// carryMemo keeps its results by repository state, commit, base and covers (code review M1).
	carry     clarityCarry
	carryMu   sync.Mutex
	carryMemo map[string]map[string][]clarityRecord
	// cache keeps compute's output between requests (CLI-INV-101); every POST clears it.
	cache uiCache
	// drafts builds the ledger review drafts of commits (one store open); tests replace it.
	drafts func(ctx context.Context, shas []string) (map[string]draftFile, error)
	// seal runs `review seal` on a draft folder with an open store, with the caller's fresh test run
	// when given; tests replace it.
	seal func(ctx context.Context, dir string, ran *sealTestsRun, output io.Writer) error
	// runTests runs a commit's declared tests, reporting each run; tests replace it.
	runTests func(ctx context.Context, u reviewUnit, say func(string)) (testsResult, error)
	// jobs is the bench's one background job; life is the server's own context, cancelled when it
	// stops, so a job outlives its request but not the server (ui-reviewer-spec §1.1, F6).
	// issueCompute builds the release bundle in memory for Issue (R2.2); tests replace it.
	issueCompute func(ctx context.Context, base string) (bundleIndex, map[string][]byte, error)
	jobs         *benchJobs
	life         context.Context
	stopLife     context.CancelFunc
	// asOf computes the audit of base..commit from a checkout of commit; tests replace it.
	asOf    func(ctx context.Context, base, commit string) (ledgerView, string, error)
	asOfMem map[string]ledgerView
	now     func() time.Time
	// bundle, when set, makes this a read-only bundle server: only / and /static/ (CLI-INV-60).
	bundle *bundleView
	// records reads a claiming commit's verdict status, AREA and TESTS records at HEAD for 1b's
	// causes (CLI-INV-87); tests replace it.
	records func(ctx context.Context, sha string, verdicts []string) causeInput
}

// ledgerView is what one store opening computes.
type ledgerView struct {
	Report   auditReport
	Promises []promiseChange
	// drafts are the ledger drafts read in the same store session, for every claiming commit in
	// prefetched (each one not PASS); folds are the queue's candidate folds; at is when it was
	// computed (CLI-INV-101, CLI-INV-102). A test's compute leaves them empty.
	drafts     map[string]draftFile
	prefetched map[string]bool
	folds      map[string]queueFold
	// carries are the prefetched clarity carries, by carryKey (CLI-INV-111).
	carries map[string]map[string][]clarityRecord
	at      time.Time
}

// uiCookie names the cookie per port, so this server's token is never offered to another (code
// review F8: cookies are not port-scoped).
func (s *uiServer) cookieName() string { return "proofbound_ui_" + strconv.Itoa(s.port) }

// uiView is what one audit request computed: the transcript report plus this machine's view.
type uiView struct {
	Report  auditReport `json:"report"`
	BaseRef string      `json:"base_ref"`
	Actor   actor       `json:"actor"`
	// Keys are the keys this page may act with and ActingFingerprint the one it acts with (CLI-INV-130),
	// set only when the page was started with --key; OneMachine is the notice when they hold more than
	// one role of a change.
	Keys              []offeredKey      `json:"keys,omitempty"`
	ActingFingerprint string            `json:"acting_fingerprint,omitempty"`
	OneMachine        string            `json:"one_machine,omitempty"`
	KeyNotices        []string          `json:"key_notices,omitempty"`
	Attestations      []attestationView `json:"attestations"`
	SyncError         string            `json:"sync_error,omitempty"`
	Tags              []string          `json:"-"`
	// Page-only: the repository's folder name, when this page was computed, and the summary tiles.
	Repo      string `json:"-"`
	BaseLabel string `json:"-"` // "v0.3.2", or "the first commit (6ad247c8a3d9)", or a short id
	// AsOf is set when the page shows a past moment (the time rail); Report is then that moment's.
	AsOf *asOfInfo `json:"as_of,omitempty"`
	// Rail is the period's commits for the time rail, oldest first (page only).
	Rail       []auditCommit   `json:"-"`
	Generated  string          `json:"-"`
	Summary    viewSummary     `json:"-"`
	Actors     []actorRow      `json:"-"`
	Track      trackReport     `json:"-"`
	TrackNotes []string        `json:"-"`
	Promises   []promiseChange `json:"-"`
	transcript []byte
	// States are the claiming commits' C1 states with 1b's causes and 1c's labels (CLI-INV-87, 88),
	// outside the transcript.
	States map[string]commitStateView `json:"states"`
	// ReadOnly is the read-only box (CLI-INV-92); Live is HEAD and its records for /state (CLI-INV-94);
	// RailPoints are the time rail's moments with their words (CLI-INV-93).
	ReadOnly   *readOnlyBox `json:"read_only,omitempty"`
	Live       liveState    `json:"-"`
	RailPoints []railPoint  `json:"-"`
	// Steps are each change's next step for this viewer (CLI-INV-89), by change name (page only).
	Steps map[string]personStep `json:"-"`
	// drafts, prefetched and folds are the compute's (CLI-INV-101, CLI-INV-102).
	drafts     map[string]draftFile
	prefetched map[string]bool
	folds      map[string]queueFold
	// carries are the prefetched clarity carries, by carryKey (CLI-INV-111).
	carries map[string]map[string][]clarityRecord
}

// withSteps fills each change's next step (the Changes page's rule).
func (s *uiServer) withSteps(ctx context.Context, v *uiView) {
	v.Steps = map[string]personStep{}
	for _, cv := range s.buildChanges(ctx, *v) {
		v.Steps[cv.Name] = cv.Next
	}
}

// Link is the page's internal link (CLI-INV-86): it carries the period's base, and from a past moment
// of the Audit room its asof, to another /audit view or an export.
func (v uiView) Link(path string, pairs ...string) string {
	if v.AsOf != nil && (path == "/audit" || strings.HasPrefix(path, "/export/")) {
		has := false
		for i := 0; i+1 < len(pairs); i += 2 {
			has = has || pairs[i] == "asof"
		}
		if !has {
			pairs = append([]string{"asof", v.AsOf.Commit}, pairs...)
		}
	}
	return uiLink(v.Report.Base, path, pairs...)
}

// ShowLine opens the reviewed commit at the first line its area ("area") or tests ("tests") record
// rejected, or at the top when it rejected none.
func (v uiView) ShowLine(sha, kind string) string {
	want := map[string]string{"area": causeAreaRejected, "tests": causeTestsRejected}[kind]
	for _, c := range v.States[sha].Causes {
		if c.Kind == want && c.Path != "" {
			return uiLink(v.Report.Base, "/review", "commit", sha, "#", lineID(c.Path, c.Line))
		}
	}
	return uiLink(v.Report.Base, "/review", "commit", sha)
}

// LinkNow is a link to the present: the period's base and never an asof.
func (v uiView) LinkNow(path string, pairs ...string) string {
	return uiLink(v.Report.Base, path, pairs...)
}

// CommitLink is where a commit id leads: a claiming commit to its change, any other to its row on Now.
func (v uiView) CommitLink(sha string) string {
	if st, ok := v.States[sha]; ok && st.Change != "" {
		return uiLink(v.Report.Base, "/change", "claim", st.Change, "#", commitAnchor(sha))
	}
	for _, c := range v.Report.Commits {
		if c.Commit == sha {
			return uiLink(v.Report.Base, "/now", "#", commitAnchor(sha))
		}
	}
	return uiLink(v.Report.Base, "/now") // outside the period: Now has no row for it
}

type viewSummary struct{ Held, Tests, Exceptions, Closed, Disclosed, NotAssessed int }

func summarize(rep auditReport) viewSummary {
	var sum viewSummary
	for _, c := range rep.Controls {
		switch c.State {
		case auditHeld:
			sum.Held++
			sum.Tests++
		case auditExcepted:
			sum.Tests++
		case auditListed:
			sum.Disclosed++
		default:
			sum.NotAssessed++
		}
	}
	sum.Exceptions = len(rep.Exceptions)
	for _, e := range rep.Exceptions {
		if e.Outcome != nil && e.Outcome.Verified {
			sum.Closed++
		}
	}
	return sum
}

// actorRow is one author or agent's share of the period (the "Who did the work" section).
type actorRow struct {
	Name, Kind                                            string
	Commits, Claimed, Uncovered, Signed, Exceptions, Open int
}

// actorRows counts each commit for its author and for each agent named on it; agents first, then by
// commits. Names are git's self-declared identities.
func actorRows(rep auditReport) []actorRow {
	rows := map[string]*actorRow{}
	get := func(name, kind string) *actorRow {
		key := kind + "\x00" + name
		if rows[key] == nil {
			rows[key] = &actorRow{Name: name, Kind: kind}
		}
		return rows[key]
	}
	exc, open := map[string]int{}, map[string]int{}
	for _, e := range rep.Exceptions {
		exc[e.Commit]++
		if e.Outcome == nil || !e.Outcome.Verified {
			open[e.Commit]++
		}
	}
	for _, c := range rep.Commits {
		var who []*actorRow
		agentAuthor := false
		for _, a := range c.Agents {
			who = append(who, get(a, "agent"))
			agentAuthor = agentAuthor || a == c.Author
		}
		if !agentAuthor && c.Author != "" {
			who = append(who, get(c.Author, "person"))
		}
		for _, r := range who {
			r.Commits++
			if c.Signature == sigVerified {
				r.Signed++
			}
			r.Exceptions += exc[c.Commit]
			r.Open += open[c.Commit]
			switch c.Class {
			case classClaimed:
				r.Claimed++
			case classUncovered:
				r.Uncovered++
			}
		}
	}
	out := make([]actorRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind == "agent"
		}
		if out[i].Commits != out[j].Commits {
			return out[i].Commits > out[j].Commits
		}
		return out[i].Name < out[j].Name
	})
	return out
}

var errLedgerBusy = errors.New("the ledger is busy: another proofbound command is running; reload in a few seconds")

func runUI(ctx context.Context, root, databaseURL string, args []string, output io.Writer) error {
	opts, _ := parseUI(args)
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(opts.port)))
	if err != nil {
		return fmt.Errorf("ui: %w", err)
	}
	s := newUIServer(root, databaseURL, opts.base, listener.Addr().(*net.TCPAddr).Port)
	s.agentReview = agentOnFor(opts)
	s.keyPaths = opts.keys
	if len(s.keyPaths) > 0 {
		keys, skipped := s.offeredKeys(ctx)
		for _, k := range keys {
			fmt.Fprintf(output, "ui: may act as %s (key %s)\n", k.Name, k.Fingerprint)
		}
		for _, why := range skipped {
			fmt.Fprintf(output, "ui: not offered: %s\n", why)
		}
		if len(keys) > 1 {
			fmt.Fprintf(output, "ui: %s\n", oneMachineWords(keys))
		}
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/?k=%s", s.port, s.token)
	if _, err := fmt.Fprintf(output, "ui %s (Ctrl-C to stop; the link is your key to this page, do not share it)\n", url); err != nil {
		listener.Close()
		return err
	}
	if opts.open {
		if err := openBrowser(url); err != nil {
			fmt.Fprintf(output, "note: could not open a browser (%v); open %s yourself\n", err, url)
		}
	}
	// The discovery file lets this user's agents find the server and read it (U2 spec section 4).
	discovery := filepath.Join(stateRoot(root), "ui.json")
	if raw, err := json.Marshal(map[string]any{"url": fmt.Sprintf("http://127.0.0.1:%d/", s.port), "token": s.agentToken, "pid": os.Getpid()}); err == nil {
		if err := os.MkdirAll(stateRoot(root), 0o755); err == nil && os.WriteFile(discovery, append(raw, '\n'), 0o600) == nil {
			_ = os.Chmod(discovery, 0o600)
			defer os.Remove(discovery)
		}
	}
	// Stopping the server stops a running test job (its processes killed, its copy removed).
	defer func() {
		s.stopLife()
		s.jobs.wg.Wait()
	}()
	server := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func newUIServer(root, databaseURL, base string, port int) *uiServer {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		panic(err)
	}
	agentToken := make([]byte, 32)
	if _, err := rand.Read(agentToken); err != nil {
		panic(err)
	}
	s := &uiServer{root: root, databaseURL: databaseURL, defaultBase: base, port: port, token: hex.EncodeToString(token), agentToken: hex.EncodeToString(agentToken), now: time.Now,
		gate: make(chan struct{}, 1), wait: 2 * time.Minute}
	// One store session per request, its output cached while the repository stands still (CLI-INV-101).
	s.compute = s.cachedCompute(s.storeCompute)
	s.drafts = func(ctx context.Context, shas []string) (map[string]draftFile, error) {
		ledger, err := openStore(ctx, root, databaseURL)
		if err != nil {
			return nil, err
		}
		out := map[string]draftFile{}
		for _, sha := range shas {
			if d, err := ledgerDraft(ctx, ledger, sha); err == nil {
				out[sha] = d
			}
		}
		return out, closeStore(ledger)
	}
	s.carry = func(ctx context.Context, sha, base string, covers []string) (map[string][]clarityRecord, error) {
		ledger, err := openStore(ctx, root, databaseURL)
		if err != nil {
			return nil, err
		}
		carried, err := carriedClarity(ctx, root, ledger, sha, base, covers)
		return carried, errors.Join(err, closeStore(ledger))
	}
	s.asOfMem = map[string]ledgerView{}
	s.asOf = func(ctx context.Context, base, commit string) (ledgerView, string, error) {
		return asOfCompute(ctx, root, databaseURL, base, commit)
	}
	s.seal = func(ctx context.Context, dir string, ran *sealTestsRun, output io.Writer) error {
		ledger, err := openStore(ctx, root, databaseURL)
		if err != nil {
			return err
		}
		fresh := func(ctx context.Context, sha string) (draftFile, error) { return ledgerDraft(ctx, ledger, sha) }
		cover := func(ctx context.Context, base string) ([]checkLine, error) {
			return classifiedRange(ctx, root, ledger, base)
		}
		return errors.Join(reviewSealCarry(ctx, root, dir, ran, fresh, cover, ledgerClarityCarry(root, ledger), output), closeStore(ledger))
	}
	s.runTests = func(ctx context.Context, u reviewUnit, say func(string)) (testsResult, error) {
		sha := u.Commit
		parent := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", sha+"^1"))
		if cfg, found, err := readTestsConfig(ctx, root, parent); found && err == nil {
			say(fmt.Sprintf("tests: running `%s` with each hunk of code undone (this runs the commit's own code)", printableUnit(cfg.Run)))
		}
		return unitTestsProgress(ctx, root, u, say)
	}
	s.issueCompute = issueComputeDefault(root, databaseURL)
	s.records = func(ctx context.Context, sha string, verdicts []string) causeInput {
		return recordInputs(ctx, root, "HEAD", sha, verdicts)
	}
	s.jobs = &benchJobs{}
	s.life, s.stopLife = context.WithCancel(context.Background())
	return s
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

func (s *uiServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	port := strconv.Itoa(s.port)
	if r.Host != "127.0.0.1:"+port && r.Host != "localhost:"+port {
		http.Error(w, "this server answers only on its loopback address", http.StatusMisdirectedRequest)
		return
	}
	// The token reaches the browser only through the link printed in the terminal; it is then kept in
	// a SameSite=Strict, HttpOnly cookie and never written into a page (spec review F1).
	if k := r.URL.Query().Get("k"); k != "" && r.Method == http.MethodGet {
		if !constantEqual(k, s.token) {
			http.Error(w, "this link is not the one printed in the terminal", http.StatusForbidden)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: s.cookieName(), Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		target := "/audit"
		if s.bundle != nil {
			target = "/"
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/static/") {
		c, err := r.Cookie(s.cookieName())
		bearer, hasBearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		// Agents read with the token from .proofbound/ui.json (GET only: agents read, people act).
		readByAgent := hasBearer && r.Method == http.MethodGet && s.bundle == nil && constantEqual(bearer, s.agentToken)
		if !readByAgent && (err != nil || !constantEqual(c.Value, s.token)) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, "Open the link `proofbound ui` printed in your terminal.\n")
			return
		}
	}
	if r.Method == http.MethodPost {
		origin := r.Header.Get("Origin")
		if origin != "http://127.0.0.1:"+port && origin != "http://localhost:"+port {
			http.Error(w, "refused: not a request from this page", http.StatusForbidden)
			return
		}
		// Every act may change what the pages show: it never reads a cached compute (CLI-INV-101).
		s.cache.clear()
	}
	if s.bundle != nil {
		// A bundle page is read-only: no act, no other workspace (CLI-INV-60).
		switch {
		case r.URL.Path == "/" && r.Method == http.MethodGet:
			s.serveBundle(w, r)
		case strings.HasPrefix(r.URL.Path, "/static/") && r.Method == http.MethodGet:
			sub, _ := fs.Sub(uiKit, "uikit/static")
			http.StripPrefix("/static/", http.FileServer(http.FS(sub))).ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
		return
	}
	// The acting key (CLI-INV-130/131): chosen per request from the offered keys; every act says which
	// one its page was rendered with, so a switch made in another tab never signs here unseen.
	if len(s.keyPaths) > 0 && !strings.HasPrefix(r.URL.Path, "/static/") {
		keys, skipped := s.offeredKeys(r.Context())
		k := s.chooseKey(r, keys)
		k.offered, k.skipped = keys, skipped
		acting := ""
		for _, o := range keys {
			if o.path == k.path && k.stale == "" {
				acting = o.Fingerprint
			}
		}
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/act/") && (r.URL.Path != "/act/actor" || acting != "") {
			if got := r.Header.Get(actorHeader); !constantEqual(got, acting) {
				name := "another key"
				for _, o := range keys {
					if o.Fingerprint == acting {
						name = o.Name
					}
				}
				writeJSON(w, http.StatusConflict, map[string]string{"error": "you switched to " + name + " in another tab: reload this page"})
				return
			}
		}
		r = r.WithContext(withActingKey(r.Context(), k))
	}
	if r.URL.Path == "/act/actor" && r.Method == http.MethodPost {
		s.serveActor(w, r)
		return
	}
	switch {
	case r.URL.Path == "/" && r.Method == http.MethodGet:
		http.Redirect(w, r, "/audit", http.StatusSeeOther)
	case r.URL.Path == "/audit" && r.Method == http.MethodGet:
		s.serveAudit(w, r)
	case r.URL.Path == "/now" && r.Method == http.MethodGet:
		s.serveNow(w, r)
	case r.URL.Path == "/promises" && r.Method == http.MethodGet:
		s.servePromises(w, r)
	case r.URL.Path == "/review" && r.Method == http.MethodGet:
		s.serveReview(w, r)
	case r.URL.Path == "/agent" && r.Method == http.MethodGet:
		s.serveAgentDoc(w, r)
	case r.URL.Path == "/agent/next" && r.Method == http.MethodGet:
		s.serveAgentNext(w, r)
	case r.URL.Path == "/change" && r.Method == http.MethodGet:
		s.serveChange(w, r)
	case r.URL.Path == "/accept" && r.Method == http.MethodGet:
		s.serveAccept(w, r)
	case r.URL.Path == "/act/accept-sign" && r.Method == http.MethodPost:
		s.serveAcceptAct(w, r)
	case r.URL.Path == "/act/issue" && r.Method == http.MethodPost:
		s.serveIssue(w, r)
	case r.URL.Path == "/review/job" && r.Method == http.MethodGet:
		s.serveJob(w, r)
	case (r.URL.Path == "/act/review-draft" || r.URL.Path == "/act/review-preview" || r.URL.Path == "/act/review-tests" || r.URL.Path == "/act/review-agent" || r.URL.Path == "/act/review-seal") && r.Method == http.MethodPost:
		s.serveReviewAct(w, r, strings.TrimPrefix(r.URL.Path, "/act/review-"))
	case r.URL.Path == "/transcript" && r.Method == http.MethodGet:
		s.serveTranscript(w, r)
	case r.URL.Path == "/state" && r.Method == http.MethodGet:
		s.serveState(w, r)
	case (r.URL.Path == "/export/controls.csv" || r.URL.Path == "/export/exceptions.csv" || r.URL.Path == "/export/evidence.zip") && r.Method == http.MethodGet:
		s.serveExport(w, r, strings.TrimPrefix(r.URL.Path, "/export/"))
	case (r.URL.Path == "/act/preview" || r.URL.Path == "/act/sign") && r.Method == http.MethodPost:
		s.serveAct(w, r, r.URL.Path == "/act/sign")
	case strings.HasPrefix(r.URL.Path, "/static/") && r.Method == http.MethodGet:
		sub, _ := fs.Sub(uiKit, "uikit/static")
		http.StripPrefix("/static/", http.FileServer(http.FS(sub))).ServeHTTP(w, r)
	default:
		http.NotFound(w, r)
	}
}

// acquire takes the request gate, waiting at most s.wait and never past the request's own end.
func (s *uiServer) acquire(ctx context.Context) bool {
	timer := time.NewTimer(s.wait)
	defer timer.Stop()
	select {
	case s.gate <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	case <-timer.C:
		return false
	}
}

func (s *uiServer) release() { <-s.gate }

// view takes the request gate and computes the audit.
func (s *uiServer) view(ctx context.Context, baseRef string) (uiView, int, error) {
	if !s.acquire(ctx) {
		return uiView{}, http.StatusServiceUnavailable, errLedgerBusy
	}
	defer s.release()
	v, status, err := s.viewLocked(ctx, baseRef)
	// Another proofbound command may hold the ledger for a moment: retry for a short while.
	for tries := 0; errors.Is(err, errLedgerBusy) && tries < 10 && ctx.Err() == nil; tries++ {
		time.Sleep(time.Second)
		v, status, err = s.viewLocked(ctx, baseRef)
	}
	return v, status, err
}

// viewLocked syncs, opens the store, computes the audit and closes it; the gate is held.
func (s *uiServer) viewLocked(ctx context.Context, baseRef string) (uiView, int, error) {
	if baseRef == "" {
		baseRef = s.defaultBase
	}
	if baseRef == "" {
		baseRef = benchDefaultBase(ctx, s.root)
	}
	v := uiView{BaseRef: baseRef, Attestations: []attestationView{}}
	base, err := resolveCommit(ctx, s.root, baseRef)
	if err != nil {
		return v, http.StatusBadRequest, fmt.Errorf("base %q is not a commit in this repository", printableUnit(baseRef))
	}
	if _, err := gitBytes(ctx, s.root, "merge-base", "--is-ancestor", base, "HEAD"); err != nil {
		return v, http.StatusBadRequest, fmt.Errorf("base %q is not an ancestor of HEAD", printableUnit(baseRef))
	}
	lv, syncNote, err := s.compute(ctx, base)
	rep := lv.Report
	v.Promises = lv.Promises
	if v.Promises == nil {
		v.Promises = []promiseChange{}
	}
	v.SyncError = syncNote
	v.drafts, v.prefetched, v.folds, v.carries = lv.drafts, lv.prefetched, lv.folds, lv.carries
	if errors.Is(err, store.ErrLocked) {
		return v, http.StatusServiceUnavailable, errLedgerBusy
	}
	if err != nil {
		return v, http.StatusInternalServerError, err
	}
	attachOutcomes(ctx, s.root, &rep)
	withReviewProofs(ctx, s.root, &rep)
	v.Report = rep
	v.Rail = rep.Commits
	if v.transcript, err = transcript(rep); err != nil {
		return v, http.StatusInternalServerError, err
	}
	v.Attestations = readAttestations(ctx, s.root, rep)
	v.Actor = localActor(ctx, s.root)
	v.Repo = filepath.Base(s.root)
	v.BaseLabel = printableUnit(baseRef)
	if roots := strings.Fields(gitOutput(ctx, s.root, "rev-list", "--max-parents=0", "HEAD")); containsString(roots, rep.Base) {
		v.BaseLabel = "the first commit (" + short(rep.Base, 12) + ")"
	} else if sha40RE.MatchString(baseRef) {
		v.BaseLabel = short(baseRef, 12)
	}
	generated := lv.at
	if generated.IsZero() {
		generated = s.now()
	}
	v.Generated = generated.Format("2 Jan 2006, 15:04 MST")
	if v.folds == nil {
		// A test's compute: the folds are read here instead (CLI-INV-102).
		v.folds = queueFolds(ctx, s.root, rep)
	}
	v.Summary = summarize(rep)
	v.Actors = actorRows(rep)
	v.Track, v.TrackNotes = computeTrack(ctx, s.root, rep), trackNotes
	v.States = commitStates(ctx, s.root, rep, v.Promises, s.records)
	s.withExcerpts(ctx, &v)
	v.ReadOnly = readOnlyFor(ctx, s.root, v.Actor)
	if k, ok := actingKeyOf(ctx); ok && len(s.keyPaths) > 0 {
		for _, o := range k.offered {
			o.Roles, o.changes = keyRoles(v, o.Name)
			o.Acting = k.stale == "" && o.path == k.path
			if o.Acting {
				v.ActingFingerprint = o.Fingerprint
			}
			v.Keys = append(v.Keys, o)
		}
		v.OneMachine = oneMachine(v, v.Keys)
		v.KeyNotices = k.skipped
	}
	v.Live = readLiveState(ctx, s.root)
	v.RailPoints = railPoints(ctx, s.root, rep)
	for _, t := range strings.Split(gitOutput(ctx, s.root, "tag", "--sort=-creatordate", "--merged", "HEAD"), "\n") {
		if t = strings.TrimSpace(t); t != "" && len(v.Tags) < 30 {
			v.Tags = append(v.Tags, t)
		}
	}
	return v, http.StatusOK, nil
}

func constantEqual(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// viewAsOf computes now (for the rail and the comparison) and the moment asof, a commit of the
// period, from its own checkout and record (CLI-INV-50); cached per base and commit.
func (s *uiServer) viewAsOf(ctx context.Context, baseRef, asof string) (uiView, int, error) {
	if !s.acquire(ctx) {
		return uiView{}, http.StatusServiceUnavailable, errLedgerBusy
	}
	defer s.release()
	v, status, err := s.viewLocked(ctx, baseRef)
	if err != nil {
		return v, status, err
	}
	commit, err := resolveCommit(ctx, s.root, asof)
	inPeriod := false
	if err == nil {
		for _, c := range v.Report.Commits {
			inPeriod = inPeriod || c.Commit == commit
		}
	}
	if !inPeriod {
		return v, http.StatusBadRequest, fmt.Errorf("%q is not a commit of this period", printableUnit(asof))
	}
	key := v.Report.Base + ".." + commit
	then, ok := s.asOfMem[key]
	note := ""
	if !ok {
		if then, note, err = s.asOf(ctx, v.Report.Base, commit); err != nil {
			return v, http.StatusInternalServerError, err
		}
		// Only a moment whose record was built without error is kept (review ui-u3-review-20261122 F2).
		if note == "" {
			s.asOfMem[key] = then
		}
	}
	changed, onlyThen, onlyNow := compareMoments(then.Report, v.Report)
	info := &asOfInfo{Commit: commit, Changed: changed, OnlyThen: onlyThen, OnlyNow: onlyNow, SyncNote: note}
	for _, c := range v.Report.Commits {
		if c.Commit == commit {
			info.Date = c.Date
		}
	}
	v.AsOf = info
	v.Report = then.Report
	v.Promises = then.Promises
	v.Summary = summarize(then.Report)
	v.Actors = actorRows(then.Report)
	v.Track, v.TrackNotes = computeTrack(ctx, s.root, then.Report), trackNotes
	// The moment's causes come from its own C1 lines and the verdicts at that commit (its AREA and
	// TESTS records are read only for the present).
	v.States = commitStates(ctx, s.root, then.Report, then.Promises, func(ctx context.Context, sha string, _ []string) causeInput {
		verdicts := strings.Split(strings.TrimSpace(gitOutput(ctx, s.root, "ls-tree", "-r", "--name-only", commit, "--", verdictsDir)), "\n")
		in := causeInput{Commit: sha, LinesNotRead: true}
		in.Status, _ = reviewStatus(ctx, s.root, commit, sha, verdicts)
		return in
	})
	v.Attestations = []attestationView{}
	if v.transcript, err = transcript(then.Report); err != nil {
		return v, http.StatusInternalServerError, err
	}
	return v, http.StatusOK, nil
}

// benchDefaultBase is the period's base when neither --base nor the request names one (CLI-INV-110):
// with a branch other than the default branch checked out (or a detached HEAD) ahead of the default
// branch, its merge base with it (the pull request's commits, as `review draft` takes them);
// otherwise, the default branch itself included even with unpushed commits, defaultAuditBase.
func benchDefaultBase(ctx context.Context, root string) string {
	if up, name := defaultBranch(ctx, root); up != "" {
		current := strings.TrimSpace(gitOutput(ctx, root, "symbolic-ref", "-q", "--short", "HEAD"))
		head := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "-q", "HEAD^{commit}"))
		if name != "" && current != name {
			if mb := strings.TrimSpace(gitOutput(ctx, root, "merge-base", "HEAD", up)); len(mb) == 40 && mb != head {
				return mb
			}
		}
	}
	return defaultAuditBase(ctx, root)
}

// defaultAuditBase is the newest tag reachable from HEAD^, else the root commit.
func defaultAuditBase(ctx context.Context, root string) string {
	if tag := strings.TrimSpace(gitOutput(ctx, root, "describe", "--tags", "--abbrev=0", "HEAD^")); tag != "" {
		return tag
	}
	roots := strings.Fields(gitOutput(ctx, root, "rev-list", "--max-parents=0", "HEAD"))
	if len(roots) > 0 {
		return roots[len(roots)-1]
	}
	return "HEAD"
}

func wantsJSON(r *http.Request) bool {
	return r.URL.Query().Get("format") == "json" || strings.Contains(r.Header.Get("Accept"), "application/json")
}

func (s *uiServer) serveAudit(w http.ResponseWriter, r *http.Request) {
	var v uiView
	var status int
	var err error
	if asof := r.URL.Query().Get("asof"); asof != "" {
		v, status, err = s.viewAsOf(r.Context(), r.URL.Query().Get("base"), asof)
	} else {
		v, status, err = s.view(r.Context(), r.URL.Query().Get("base"))
	}
	if err != nil {
		if wantsJSON(r) {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		_ = uiPage.ExecuteTemplate(w, "error", map[string]string{"Message": err.Error()})
		return
	}
	if wantsJSON(r) {
		writeJSON(w, http.StatusOK, v)
		return
	}
	if v.AsOf == nil {
		s.withSteps(r.Context(), &v)
	}
	var page bytes.Buffer
	if err := uiPage.ExecuteTemplate(&page, "audit.html", v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page.Bytes())
}

func (s *uiServer) serveTranscript(w http.ResponseWriter, r *http.Request) {
	v, status, err := s.view(r.Context(), r.URL.Query().Get("base"))
	if err != nil {
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="proofbound-transcript-%s-%s.json"`, v.Report.Base[:12], v.Report.Head[:12]))
	_, _ = w.Write(v.transcript)
}

func (s *uiServer) serveAct(w http.ResponseWriter, r *http.Request, sign bool) {
	var req actRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, uiMaxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	if !s.acquire(r.Context()) {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": errLedgerBusy.Error()})
		return
	}
	defer s.release()
	// The audit, the validation and the write happen under one lock, so HEAD cannot move between them
	// from this server (spec review F10).
	v, status, err := s.viewLocked(r.Context(), req.Base)
	if err != nil {
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	at := s.now()
	if sign {
		if at, err = signTime(req.At, s.now()); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
			return
		}
	}
	rel, fields, err := buildAct(r.Context(), s.root, v.Report, v.transcript, v.Actor, req, at)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	digest, err := recordDigest(fields)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if sign && req.Digest != digest {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "the record changed since you reviewed it (the repository moved); review what will be written again"})
		return
	}
	if !sign {
		unsigned, err := canonicalJSON(fields)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		var pretty bytes.Buffer
		_ = json.Indent(&pretty, unsigned, "", "  ")
		writeJSON(w, http.StatusOK, map[string]string{"path": rel, "record": pretty.String(), "at": fields["at"].(string), "digest": digest, "signer": v.Actor.Name + " (key " + v.Actor.Fingerprint + ")"})
		return
	}
	data, err := signRecord(fields, v.Actor.key)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	kind := "exception outcome " + req.Exception
	if req.Kind == "attestation" {
		kind = "audit attestation " + v.Report.Base[:12] + ".." + v.Report.Head[:12]
	}
	committed, note, err := writeAndCommit(r.Context(), s.root, rel, data, "proofbound: "+kind)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": rel, "committed": committed, "note": note})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

// headline is a text's first non-empty line, at most headlineMax runes: longer, it is cut at the last
// space after half of that (a hard cut when there is none); "…" ends it whenever anything is left out.
// A collapsed section shows it, so a person knows what is inside without expanding (R2-F27,
// CLI-INV-126).
func headline(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	line := strings.TrimSpace(lines[0])
	more := len(lines) > 1
	r := []rune(line)
	if len(r) > headlineMax {
		cut := r[:headlineMax-1] // with "…", at most headlineMax runes (code review LOW-2)
		for i := len(cut) - 1; i > headlineMax/2; i-- {
			if cut[i] == ' ' {
				cut = cut[:i]
				break
			}
		}
		line, more = strings.TrimRight(string(cut), " ,;:"), true
	}
	if more {
		return line + "…"
	}
	return line
}

const headlineMax = 100
