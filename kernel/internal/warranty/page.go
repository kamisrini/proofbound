package warranty

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

// PageResult is what the verify page (proofbound-verify.html, docs/plans/ui-reviewer-spec.md §2.3)
// shows for one warranty file.
type PageResult struct {
	State  string `json:"state"` // "SIGNATURE ONLY" or "INVALID"
	Reason string `json:"reason,omitempty"`
	Commit string `json:"commit,omitempty"`
	Change string `json:"change,omitempty"`
	Issuer string `json:"issuer,omitempty"`
	Key    string `json:"key,omitempty"`
	Claims int    `json:"obligations,omitempty"`
	// From a v2 body (W-INV-14): the commits it fixed forward, the promises it dropped (commit,
	// requirement, obligation), and the records it cites (path and sha256). Shown as lists; the
	// check is unchanged.
	Covers  []string `json:"covers,omitempty"`
	Dropped []string `json:"dropped,omitempty"`
	Records []string `json:"records,omitempty"`
}

var trustKeyRE = regexp.MustCompile(`^[0-9a-f]{16}$`)

// PageCheck verifies one warranty file with no repository against the trust key the reader typed
// (W-INV-13): Parse, then Verify, so the page runs this package's rule and nothing else. The key is
// never taken from the file; with no valid key typed, nothing is checked. The best answer without a
// repository is SIGNATURE ONLY, never VALID (W-INV-4).
func PageCheck(data []byte, trustKey string) PageResult {
	trustKey = strings.ToLower(strings.TrimSpace(trustKey))
	if !trustKeyRE.MatchString(trustKey) {
		return PageResult{State: "INVALID", Reason: "type the trust key: the 16-character fingerprint the vendor gave you by another channel (never the one printed inside the bundle)"}
	}
	f, err := Parse(data)
	if err != nil {
		return PageResult{State: "INVALID", Reason: "not a well-formed warranty: " + err.Error()}
	}
	res := PageResult{Commit: f.Body.Commit, Change: f.Body.ChangeName, Issuer: f.Body.Issuer}
	if pub, err := f.PublicKey(); err == nil {
		res.Key = Fingerprint(pub)
	}
	for _, v := range f.Body.Verdicts {
		res.Claims += len(v.Obligations)
	}
	res.Covers = append(res.Covers, f.Body.Covers...)
	for _, d := range f.Body.Dropped {
		res.Dropped = append(res.Dropped, d.Commit+" "+d.Requirement+" "+d.Obligation)
	}
	refs := append([]RecordRef{}, f.Body.Records...)
	if ff := f.Body.FixFwdRecord; ff != nil && !containsRef(refs, *ff) {
		refs = append(refs, *ff)
	}
	for _, r := range refs {
		res.Records = append(res.Records, r.Path+" sha256:"+r.SHA256)
	}
	err = Verify(context.Background(), f, "", trustKey)
	if !errors.Is(err, ErrUnverified) {
		// Nothing from a file that does not check out is listed.
		res.State, res.Reason, res.Covers, res.Dropped, res.Records = "INVALID", err.Error(), nil, nil, nil
		return res
	}
	res.State = "SIGNATURE ONLY"
	return res
}

func containsRef(refs []RecordRef, r RecordRef) bool {
	for _, x := range refs {
		if x == r {
			return true
		}
	}
	return false
}
