package jira

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// The branches the mutation sweep of 2027-01-01 found untested.

func TestValuesOfEveryShape(t *testing.T) {
	inline := func(nodes string) json.RawMessage {
		return adf(`{"type":"paragraph","content":[` + nodes + `]}`)
	}
	for _, c := range []struct{ name, raw, text string }{
		{"no value at all", ``, ""},
		{"null", `null`, ""},
		{"an option by value", `{"value":"V","name":"N"}`, "V"},
		{"an option by name", `{"name":"N"}`, "N"},
		{"a date", string(inline(`{"type":"date","attrs":{"timestamp":"1767312000000"}}`)), "2026-01-02"},
		{"an emoji", string(inline(`{"type":"emoji","attrs":{"text":"😀","shortName":":grin:"}}`)), "😀"},
		{"an emoji with no text", string(inline(`{"type":"emoji","attrs":{"shortName":":grin:"}}`)), ":grin:"},
	} {
		d := Parse(json.RawMessage(c.raw))
		if got := strings.TrimSpace(d.Text()); got != c.text || d.Empty() != (c.text == "") || len(d.unread()) != 0 {
			t.Errorf("%s: %q, empty %v, unread %q", c.name, got, d.Empty(), d.unread())
		}
	}
	for name, raw := range map[string]json.RawMessage{
		"[not read: a value of an unknown kind]": json.RawMessage(`{"x":1}`),
		"[not read: date]":                       adf(ul(li(p("A"))), `{"type":"paragraph","content":[{"type":"date","attrs":{"timestamp":"soon"}}]}`),
	} {
		if got := Parse(raw).Criteria().NotRead; !reflect.DeepEqual(got, []string{name}) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestStepsAndTitlesAtTheEdges(t *testing.T) {
	str := func(s string) json.RawMessage { b, _ := json.Marshal(s); return b }
	items := func(ls ...string) json.RawMessage {
		var out []string
		for _, l := range ls {
			out = append(out, li(p(l)))
		}
		return adf(ul(out...))
	}
	for _, c := range []struct {
		name    string
		raw     json.RawMessage
		items   []string
		notRead []string
	}{
		{"two Whens before a Then", items("Given a", "When b", "When c", "Then d"), []string{"Given a", "When b", "When c", "Then d"}, nil},
		{"a second When after a Then", items("Given a", "When b", "Then c", "When d", "Then e"), []string{"Given a When b Then c When d Then e"}, nil},
		{"a When that is whole", items("Given a", "When b, then c", "Then d"), []string{"Given a", "When b, then c", "Then d"}, nil},
		{"a Given that is whole", items("Given a, then b", "Then c"), []string{"Given a, then b", "Then c"}, nil},
		{"steps with no Given", items("When a", "Then b"), []string{"When a", "Then b"}, nil},
		{"clauses that start with Given", str("Given names are shown; totals show tax"), []string{"Given names are shown", "totals show tax"}, nil},
		{"every doubled marker nests", str("- A\n-- a1\n# B\n## b1"), []string{"A; a1", "B; b1"}, nil},
		{"a heading ends what a bold title began", adf(strong("Out of scope"), ul(li(p("B"))), h("3", "More"), ul(li(p("A")))), []string{"A"}, []string{"Out of scope", "B", "More"}},
		{"a line only partly bold is no title", adf(marked("Pay ", "now", `{"type":"strong"}`), ul(li(p("A")))), []string{"A"}, []string{"Pay now"}},
		{"bold words and a name are no title", adf(`{"type":"paragraph","content":[{"type":"text","text":"Ask ","marks":[{"type":"strong"}]},{"type":"mention","attrs":{"text":"@Bo"}}]}`, ul(li(p("A")))), []string{"A"}, []string{"Ask @Bo"}},
	} {
		got := Parse(c.raw).Criteria()
		if !reflect.DeepEqual(texts(got), c.items) || !reflect.DeepEqual(got.NotRead, c.notRead) {
			t.Errorf("%s:\n got %q\n     not read %q\nwant %q\n     not read %q", c.name, texts(got), got.NotRead, c.items, c.notRead)
		}
	}
}

func TestLoginNeedsBoth(t *testing.T) {
	for _, l := range [][2]string{{"", "t"}, {" ", "t"}, {"e", ""}, {"e", " "}} {
		if _, err := New("shop.atlassian.net", l[0], l[1], nil); err == nil {
			t.Errorf("a client was made with the login %q", l)
		}
	}
}

type failing struct{ err error }

func (f failing) RoundTrip(*http.Request) (*http.Response, error) { return nil, f.err }

type slow struct{ error }

func (slow) Timeout() bool { return true }

func TestWhyThereIsNoAnswer(t *testing.T) {
	for want, cause := range map[string]error{"no answer within": slow{io.ErrUnexpectedEOF}, "could not connect to shop.atlassian.net": errors.New("refused")} {
		c, err := New("shop.atlassian.net", "e", "t", failing{cause})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Issue(context.Background(), "SHOP-1"); !errors.Is(err, ErrDown) || !strings.Contains(err.Error(), want) {
			t.Errorf("%v, want %q", err, want)
		}
	}
	for after, says := range map[string]bool{"7": true, "": false, "-5": false, "soon": false} {
		c := client(t, func(*http.Request) (int, string, http.Header) { return 429, "", http.Header{"Retry-After": {after}} })
		if _, err := c.Issue(context.Background(), "SHOP-1"); !errors.Is(err, ErrLimited) || strings.Contains(err.Error(), "seconds") != says || says && !strings.Contains(err.Error(), "7 seconds") {
			t.Errorf("Retry-After %q: %v", after, err)
		}
	}
}
