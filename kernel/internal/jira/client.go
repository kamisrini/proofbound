// Package jira reads tickets from one Jira Cloud site (SPEC.md; docs/plans/p18-jira-promises-spec.md).
package jira

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	maxBody     = 20 << 20
	pageSize    = 100
	maxComments = 5000
	maxChildren = 2000
	timeout     = 30 * time.Second
)

// What a person can act on. No error holds the credential or Jira's own text (JIRA-INV-2).
var (
	ErrLogin    = errors.New("Jira refused this login") //nolint:staticcheck // Jira is a name
	ErrNotFound = errors.New("not found, or this login cannot see it")
	ErrLimited  = errors.New("Jira is limiting requests; try again later")           //nolint:staticcheck // Jira is a name
	ErrDown     = errors.New("Jira is not answering")                                //nolint:staticcheck // Jira is a name
	errRedirect = errors.New("Jira answered with a redirect, which is not followed") //nolint:staticcheck // Jira is a name
)

var (
	siteRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?\.atlassian\.net$`)
	keyRE  = regexp.MustCompile(`^[A-Z][A-Z0-9_]+-[1-9][0-9]*$`)
)

// ValidSite reports whether s is exactly <name>.atlassian.net, in lower case.
func ValidSite(s string) bool { return siteRE.MatchString(s) }

// ValidKey reports whether s is a ticket key such as SHOP-123.
func ValidKey(s string) bool { return keyRE.MatchString(s) }

// Client reads one site.
type Client struct {
	site, email, token string
	http               *http.Client
}

// New returns a client for site. rt is how tests reach a fake Jira; nil is the default transport.
func New(site, email, token string, rt http.RoundTripper) (*Client, error) {
	switch {
	case !ValidSite(site):
		return nil, errors.New("the Jira site must be <name>.atlassian.net")
	case strings.TrimSpace(email) == "" || strings.TrimSpace(token) == "":
		return nil, errors.New("the Jira e-mail address and token are both needed")
	}
	return &Client{site: site, email: email, token: token, http: &http.Client{
		Transport: rt,
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}, nil
}

func (c *Client) get(ctx context.Context, path string, query url.Values, into any) error {
	u := url.URL{Scheme: "https", Host: c.site, Path: path, RawQuery: query.Encode()}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return ErrDown
	}
	req.SetBasicAuth(c.email, c.token)
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Only the cause: the wrapper names the address asked for, and a proxy's may hold a password.
		var ue *url.Error
		if errors.As(err, &ue) && ue.Timeout() {
			return fmt.Errorf("%w: no answer within %s", ErrDown, timeout)
		}
		return fmt.Errorf("%w: could not connect to %s", ErrDown, c.site)
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusOK:
	case res.StatusCode >= 300 && res.StatusCode < 400:
		return errRedirect
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return ErrLogin
	case res.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case res.StatusCode == http.StatusTooManyRequests:
		if n, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && n > 0 {
			return fmt.Errorf("%w (Jira says in %d seconds)", ErrLimited, n)
		}
		return ErrLimited
	case res.StatusCode >= 500:
		return fmt.Errorf("%w (status %d)", ErrDown, res.StatusCode)
	default:
		return fmt.Errorf("Jira answered with status %d", res.StatusCode) //nolint:staticcheck // Jira is a name
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil {
		return fmt.Errorf("%w: the answer was cut short", ErrDown)
	}
	if len(body) > maxBody {
		return fmt.Errorf("Jira's answer is larger than %d MB", maxBody>>20) //nolint:staticcheck // Jira is a name
	}
	if err := json.Unmarshal(body, into); err != nil {
		return errors.New("Jira's answer is not the JSON expected") //nolint:staticcheck // Jira is a name
	}
	return nil
}

// Issue is what is read of one ticket.
type Issue struct {
	Key, Summary, Type string
	Level              int // 0 a story or task, above 0 a group, below 0 a sub-task
	Parent             string
	Updated            string
	Reporter           string
	Description        Doc
	Fields             map[string]json.RawMessage // the extra fields asked for
}

type rawIssue struct {
	Key    string                     `json:"key"`
	Fields map[string]json.RawMessage `json:"fields"`
}

func (r rawIssue) issue() (Issue, error) {
	is := Issue{Key: r.Key, Fields: r.Fields}
	var kind struct {
		Name  string `json:"name"`
		Level *int   `json:"hierarchyLevel"`
	}
	_ = json.Unmarshal(r.Fields["issuetype"], &kind)
	if !ValidKey(r.Key) || kind.Level == nil {
		return is, errors.New("Jira's answer does not say what kind of ticket this is") //nolint:staticcheck // Jira is a name
	}
	is.Type, is.Level = kind.Name, *kind.Level
	var parent struct {
		Key string `json:"key"`
	}
	_ = json.Unmarshal(r.Fields["parent"], &parent)
	if ValidKey(parent.Key) {
		is.Parent = parent.Key
	}
	var who struct {
		Name string `json:"displayName"`
	}
	_ = json.Unmarshal(r.Fields["reporter"], &who)
	is.Reporter = who.Name
	_ = json.Unmarshal(r.Fields["summary"], &is.Summary)
	_ = json.Unmarshal(r.Fields["updated"], &is.Updated)
	is.Description = Parse(r.Fields["description"])
	return is, nil
}

const baseFields = "summary,issuetype,parent,updated,reporter,description"

// Issue reads one ticket, with the extra fields named by id.
func (c *Client) Issue(ctx context.Context, key string, fields ...string) (Issue, error) {
	if !ValidKey(key) {
		return Issue{}, fmt.Errorf("%q is not a ticket key such as SHOP-123", key)
	}
	var raw rawIssue
	q := url.Values{"fields": {strings.Join(append([]string{baseFields}, fields...), ",")}}
	if err := c.get(ctx, "/rest/api/3/issue/"+key, q, &raw); err != nil {
		return Issue{}, err
	}
	return raw.issue()
}

// Comment is one comment on a ticket.
type Comment struct{ ID, Author, Created, Updated, Text string }

// Comments reads a ticket's comments, oldest first, and returns how many Jira says there are.
func (c *Client) Comments(ctx context.Context, key string) ([]Comment, int, error) {
	if !ValidKey(key) {
		return nil, 0, fmt.Errorf("%q is not a ticket key such as SHOP-123", key)
	}
	var out []Comment
	seen := map[string]bool{}
	total := 0
	for start := 0; start < maxComments; {
		var page struct {
			Total    int `json:"total"`
			Comments []struct {
				ID      string          `json:"id"`
				Body    json.RawMessage `json:"body"`
				Created string          `json:"created"`
				Updated string          `json:"updated"`
				Author  struct {
					Name string `json:"displayName"`
				} `json:"author"`
			} `json:"comments"`
		}
		q := url.Values{"startAt": {strconv.Itoa(start)}, "maxResults": {strconv.Itoa(pageSize)}, "orderBy": {"created"}}
		if err := c.get(ctx, "/rest/api/3/issue/"+key+"/comment", q, &page); err != nil {
			return nil, 0, err
		}
		total = page.Total
		for _, m := range page.Comments {
			if !seen[m.ID] {
				seen[m.ID] = true
				out = append(out, Comment{ID: m.ID, Author: m.Author.Name, Created: m.Created, Updated: m.Updated, Text: Parse(m.Body).Text()})
			}
		}
		start += len(page.Comments)
		if len(page.Comments) == 0 || start >= total {
			break
		}
	}
	if total < len(out) {
		total = len(out)
	}
	return out, total, nil
}

// Children lists the tickets directly under key, in key order.
func (c *Client) Children(ctx context.Context, key string) ([]Issue, error) {
	if !ValidKey(key) {
		return nil, fmt.Errorf("%q is not a ticket key such as SHOP-123", key)
	}
	var out []Issue
	token := ""
	for {
		var page struct {
			Issues []rawIssue `json:"issues"`
			Next   string     `json:"nextPageToken"`
		}
		q := url.Values{"jql": {"parent = " + key + " ORDER BY key ASC"}, "maxResults": {strconv.Itoa(pageSize)}, "fields": {"summary,issuetype,parent"}}
		if token != "" {
			q.Set("nextPageToken", token)
		}
		if err := c.get(ctx, "/rest/api/3/search/jql", q, &page); err != nil {
			return nil, err
		}
		for _, r := range page.Issues {
			is, err := r.issue()
			if err != nil {
				return nil, err
			}
			out = append(out, is)
		}
		if page.Next == "" || page.Next == token {
			return out, nil
		}
		if len(out) >= maxChildren {
			return nil, fmt.Errorf("%s has more than %d tickets under it", key, maxChildren)
		}
		token = page.Next
	}
}

// Field is one of the site's fields.
type Field struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// FieldNames lists the site's fields, so a person can be told which one holds the criteria.
func (c *Client) FieldNames(ctx context.Context) ([]Field, error) {
	var out []Field
	err := c.get(ctx, "/rest/api/3/field", nil, &out)
	return out, err
}
