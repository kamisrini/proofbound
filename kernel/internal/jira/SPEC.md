# SPEC: `internal/jira`

**Status:** written before the code (Build Law 6), P18.
**Authority:** [docs/plans/p18-jira-promises-spec.md](../../../docs/plans/p18-jira-promises-spec.md) §1, §3, §7,
§8 (approved for code 2027-01-01) · `VD-p18-jira-promises-2026-12-30`.

Reads one Jira Cloud site and turns a ticket's structured text into criteria. It decides nothing, writes
nothing, prints nothing and knows nothing of promises, git or the ledger: `internal/cli` does that.

## 1. Interface

```go
func New(site, email, token string, rt http.RoundTripper) (*Client, error) // rt nil: the default transport
func (c *Client) Issue(ctx, key string, fields ...string) (Issue, error)
func (c *Client) Comments(ctx, key string) ([]Comment, int, error)         // the comments and Jira's total
func (c *Client) Children(ctx, key string) ([]Issue, error)
func (c *Client) FieldNames(ctx) ([]Field, error)
func ValidSite(string) bool
func ValidKey(string) bool
func Parse(raw json.RawMessage) Doc        // a structured document, a plain string, or a list of options
func (Doc) Section(heading string) (Doc, bool)
func (Doc) Text() string
func (Doc) Criteria() Criteria             // Items and NotRead
func Visible(string) string                // hidden characters as escapes
func Hidden(string) bool
```

## 2. Invariants

| ID | Invariant | Proved by |
|---|---|---|
| JIRA-INV-1 | A client exists only for a site that is exactly `<name>.atlassian.net`; every request is a GET over HTTPS to that host, and a redirect is an error, never followed | client_test.go::TestOnlyTheSite |
| JIRA-INV-2 | The token and the e-mail address are in the Authorization header and nowhere else: no error holds them, nor any part of a response body | client_test.go::TestErrorsSayLittle |
| JIRA-INV-3 | A refused login, a ticket that is missing or not visible, a rate limit and a server that is down are four different errors | client_test.go::TestErrorsSayLittle |
| JIRA-INV-4 | Every page of comments and of an epic's issues is read; when Jira stops early or the limit is reached, the total says how many there are | client_test.go::TestPages |
| JIRA-INV-5 | The level is the issue type's `hierarchyLevel`, never its name; an answer without one is an error | client_test.go::TestLevel |
| JIRA-INV-6 | Every word of a criteria value is in an item or in `NotRead`; an unknown node is named there and its text kept | criteria_test.go::TestNothingIsLost |
| JIRA-INV-7 | An item is a top-level list item with everything nested in it, a Given/When/Then block, or a clause of a one-line value; each is one line, its words unchanged | criteria_test.go::TestItems |
| JIRA-INV-8 | `Visible` shows control characters, the marks that reorder or hide text, and characters that draw nothing as escapes, and changes nothing else; an emoji's own selector, a joiner that a script or emoji needs, and the form selectors of Mongolian letters and ideographs are left | criteria_test.go::TestVisible |
| JIRA-INV-9 | Nothing withdrawn or set apart is an item: crossed-out words, and a list under a bold title that does not say "criteria", are named in `Unread` or `NotRead`; items are joined as Given/When/Then only when each is one step and one is the Then | criteria_test.go::TestSectionWithBoldTitles |

## 3. Non-goals

Writing to Jira; Data Center; OAuth; caching; retries (a rate limit is reported, not waited out).

## 4. How tests reach a fake Jira

Through `rt`, which only Go code can pass: no variable, flag or file changes where a request goes. A demo of
the real program uses the standard `HTTPS_PROXY` and a certificate the machine trusts, so the site rule and
TLS are in force there too.
