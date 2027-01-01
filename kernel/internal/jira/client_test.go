package jira

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fake func(*http.Request) (int, string, http.Header)

func (f fake) RoundTrip(r *http.Request) (*http.Response, error) {
	code, body, h := f(r)
	if code == 0 {
		return nil, errors.New("dial tcp: secret-proxy-password refused")
	}
	if h == nil {
		h = http.Header{}
	}
	return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func client(t *testing.T, f fake) *Client {
	t.Helper()
	c, err := New("shop.atlassian.net", "ana@example.invalid", "s3cret-token", f)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

const story = `{"key":"SHOP-1","fields":{"summary":"S","issuetype":{"name":"Epic","hierarchyLevel":0},"parent":{"key":"SHOP-9"},"reporter":{"displayName":"Ana"}}}`

func TestOnlyTheSite(t *testing.T) {
	for _, s := range []string{"", "atlassian.net", ".atlassian.net", "shop.atlassian.net.evil.example", "shop.atlassian.net/x", "shop.atlassian.net:8443", "a.b.atlassian.net", "user@shop.atlassian.net", "https://shop.atlassian.net", "Shop.atlassian.net", "shop.atlassian.net\n", "-.atlassian.net"} {
		if _, err := New(s, "e", "t", nil); err == nil {
			t.Errorf("a client was made for %q", s)
		}
	}
	var asked []string
	c := client(t, func(r *http.Request) (int, string, http.Header) {
		asked = append(asked, r.Method+" "+r.URL.Scheme+"://"+r.URL.Host)
		return 302, "", http.Header{"Location": {"https://evil.example/x"}}
	})
	if _, err := c.Issue(context.Background(), "SHOP-1"); err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("redirect: %v", err)
	}
	if len(asked) != 1 || asked[0] != "GET https://shop.atlassian.net" {
		t.Fatalf("requests = %q", asked)
	}
	for _, k := range []string{"shop-1", "SHOP", "SHOP-1/../x", "SHOP-1 OR 1=1", "SHOP-0", ""} {
		if _, err := c.Issue(context.Background(), k); err == nil {
			t.Errorf("key %q was accepted", k)
		}
		if _, err := c.Children(context.Background(), k); err == nil {
			t.Errorf("key %q was accepted", k)
		}
		if _, _, err := c.Comments(context.Background(), k); err == nil {
			t.Errorf("key %q was accepted", k)
		}
	}
	if len(asked) != 1 {
		t.Fatalf("a bad key was sent: %q", asked)
	}
}

func TestErrorsSayLittle(t *testing.T) {
	for code, want := range map[int]error{401: ErrLogin, 403: ErrLogin, 404: ErrNotFound, 429: ErrLimited, 500: ErrDown, 503: ErrDown, 0: ErrDown, 400: nil} {
		sent := false
		c := client(t, func(r *http.Request) (int, string, http.Header) {
			u, pw, ok := r.BasicAuth()
			sent = ok && u == "ana@example.invalid" && pw == "s3cret-token"
			if strings.Contains(r.URL.String(), "s3cret") || strings.Contains(r.URL.String(), "ana@") {
				t.Error("the credential is in the address")
			}
			return code, "private ticket words s3cret-token", nil
		})
		_, err := c.Issue(context.Background(), "SHOP-1")
		if err == nil || want != nil && !errors.Is(err, want) {
			t.Errorf("status %d: %v", code, err)
			continue
		}
		if !sent {
			t.Error("the login was not sent")
		}
		for _, bad := range []string{"s3cret", "ana@", "private", "password"} {
			if strings.Contains(err.Error(), bad) {
				t.Errorf("status %d: the error holds %q: %v", code, bad, err)
			}
		}
	}
	c := client(t, func(*http.Request) (int, string, http.Header) { return 200, "private words", nil })
	if _, err := c.Issue(context.Background(), "SHOP-1"); err == nil || strings.Contains(err.Error(), "private") {
		t.Errorf("a bad body: %v", err)
	}
}

func TestPages(t *testing.T) {
	const n = 230
	c := client(t, func(r *http.Request) (int, string, http.Header) {
		if r.URL.Path == "/rest/api/3/search/jql" {
			if r.URL.Query().Get("jql") != "parent = SHOP-9 ORDER BY key ASC" {
				t.Errorf("jql = %q", r.URL.Query().Get("jql"))
			}
			if r.URL.Query().Get("nextPageToken") == "" {
				return 200, `{"issues":[` + story + `],"nextPageToken":"two"}`, nil
			}
			return 200, `{"issues":[` + strings.Replace(story, "SHOP-1", "SHOP-2", 1) + `]}`, nil
		}
		var start int
		_, _ = fmt.Sscan(r.URL.Query().Get("startAt"), &start)
		var cs []string
		for i := start; i < n && i < start+100; i++ {
			cs = append(cs, fmt.Sprintf(`{"id":"%d","author":{"displayName":"Bo"},"body":{"type":"doc","content":[%s]}}`, i, p(fmt.Sprint("c", i))))
		}
		return 200, fmt.Sprintf(`{"total":%d,"comments":[%s]}`, n, strings.Join(cs, ",")), nil
	})
	got, total, err := c.Comments(context.Background(), "SHOP-1")
	if err != nil || len(got) != n || total != n || got[229].Text != "c229" || got[0].Author != "Bo" {
		t.Fatalf("comments = %d of %d, %v", len(got), total, err)
	}
	kids, err := c.Children(context.Background(), "SHOP-9")
	if err != nil || len(kids) != 2 || kids[1].Key != "SHOP-2" {
		t.Fatalf("children = %+v, %v", kids, err)
	}
	short := client(t, func(r *http.Request) (int, string, http.Header) {
		if r.URL.Query().Get("startAt") == "0" {
			return 200, `{"total":5,"comments":[{"id":"1","body":"a"}]}`, nil
		}
		return 200, `{"total":5,"comments":[]}`, nil
	})
	if got, total, err := short.Comments(context.Background(), "SHOP-1"); err != nil || len(got) != 1 || total != 5 {
		t.Fatalf("a short answer hides what was not read: %d of %d, %v", len(got), total, err)
	}
}

func TestLevel(t *testing.T) {
	body := story
	c := client(t, func(*http.Request) (int, string, http.Header) { return 200, body, nil })
	is, err := c.Issue(context.Background(), "SHOP-1")
	if err != nil || is.Level != 0 || is.Type != "Epic" || is.Parent != "SHOP-9" || is.Reporter != "Ana" {
		t.Fatalf("issue = %+v, %v", is, err)
	}
	body = strings.Replace(story, `,"hierarchyLevel":0`, "", 1)
	if _, err := c.Issue(context.Background(), "SHOP-1"); err == nil {
		t.Fatal("a ticket with no level was read as a story")
	}
}
