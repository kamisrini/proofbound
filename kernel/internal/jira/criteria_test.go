package jira

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func adf(blocks ...string) json.RawMessage {
	return json.RawMessage(`{"type":"doc","version":1,"content":[` + strings.Join(blocks, ",") + `]}`)
}

func p(lines ...string) string {
	var parts []string
	for _, l := range lines {
		q, _ := json.Marshal(l)
		parts = append(parts, `{"type":"text","text":`+string(q)+`}`)
	}
	return `{"type":"paragraph","content":[` + strings.Join(parts, `,{"type":"hardBreak"},`) + `]}`
}

func li(blocks ...string) string {
	return `{"type":"listItem","content":[` + strings.Join(blocks, ",") + `]}`
}

func ul(items ...string) string {
	return `{"type":"bulletList","content":[` + strings.Join(items, ",") + `]}`
}

func h(level, text string) string {
	return `{"type":"heading","attrs":{"level":` + level + `},"content":[{"type":"text","text":"` + text + `"}]}`
}

func texts(c Criteria) []string {
	var out []string
	for _, i := range c.Items {
		out = append(out, i.Text)
	}
	return out
}

func TestItems(t *testing.T) {
	str := func(s string) json.RawMessage { b, _ := json.Marshal(s); return b }
	for _, c := range []struct {
		name    string
		raw     json.RawMessage
		items   []string
		notRead []string
	}{
		{"one line of clauses", str("Totals show tax; an order of zero is refused ;"), []string{"Totals show tax", "an order of zero is refused"}, nil},
		{"one line, structured", adf(p("Totals show tax; no zero orders")), []string{"Totals show tax", "no zero orders"}, nil},
		{"one line, a single clause", str("Totals show tax"), []string{"Totals show tax"}, nil},
		{"one line Given/When/Then is not clauses", str("Given a cart; when it is paid; then a receipt is sent"), []string{"Given a cart; when it is paid; then a receipt is sent"}, nil},
		{"list", adf(ul(li(p("A")), li(p("B")))), []string{"A", "B"}, nil},
		{"semicolons inside a list item stay", adf(ul(li(p("A; B")))), []string{"A; B"}, nil},
		{"nested stays with its parent", adf(ul(li(p("Exports as:"), ul(li(p("CSV")), li(p("PDF")))), li(p("Shows a total"), ul(li(p("with tax")))))), []string{"Exports as: CSV; PDF", "Shows a total; with tax"}, nil},
		{"line break in an item", adf(ul(li(p("Exports", "every order")))), []string{"Exports every order"}, nil},
		{"three lines of one paragraph", adf(p("Given a cart", "When it is paid", "Then a receipt is sent")), []string{"Given a cart When it is paid Then a receipt is sent"}, nil},
		{"three paragraphs", adf(p("Given a cart"), p("When it is paid"), p("Then a receipt is sent"), p("Note this")), []string{"Given a cart When it is paid Then a receipt is sent"}, []string{"Note this"}},
		{"two scenarios", adf(p("Scenario: one", "Given a", "When b", "Then c", "Given d", "When e", "Then f", "And g")), []string{"Scenario: one Given a When b Then c", "Given d When e Then f And g"}, nil},
		{"a wrapped step", adf(p("Given a cart", "When it is paid", "Then a receipt", "is sent")), []string{"Given a cart When it is paid Then a receipt is sent"}, nil},
		{"steps as items", adf(ul(li(p("Given a")), li(p("When b")), li(p("Then c")), li(p("Given d")), li(p("When e")), li(p("Then f")))), []string{"Given a When b Then c", "Given d When e Then f"}, nil},
		{"an item that only starts with Given", adf(ul(li(p("Given names are shown")), li(p("Totals show tax")))), []string{"Given names are shown", "Totals show tax"}, nil},
		{"Given with no Then is not a criterion", adf(p("Given a", "When b"), p("x")), nil, []string{"Given a When b", "x"}},
		{"prose is not read", adf(p("It should be fast."), p("And nice.")), nil, []string{"It should be fast.", "And nice."}},
		{"a panel is what it holds", adf(`{"type":"panel","content":[` + ul(li(p("A"))) + `]}`), []string{"A"}, nil},
		{"a table is shown", adf(`{"type":"table","content":[{"type":"tableRow","content":[{"type":"tableCell","content":[` + p("x") + `]},{"type":"tableCell","content":[` + p("y") + `]}]}]}`), nil, []string{"x | y"}},
		{"task list", adf(`{"type":"taskList","content":[{"type":"taskItem","content":[{"type":"text","text":"A"}]},{"type":"taskList","content":[{"type":"taskItem","content":[{"type":"text","text":"a1"}]}]}]}`), []string{"A; a1"}, nil},
		{"plain list", str("Intro\n- A\n  more\n  - a1\n\n* B\n# C"), []string{"A more; a1", "B", "C"}, []string{"Intro"}},
		{"old markup nesting", str("* A\n** a1\n* B"), []string{"A; a1", "B"}, nil},
		{"options", json.RawMessage(`[{"value":"A"},{"value":"B; C"}]`), []string{"A", "B; C"}, nil},
		{"nothing", json.RawMessage(`null`), nil, nil},
	} {
		got := Parse(c.raw).Criteria()
		if !reflect.DeepEqual(texts(got), c.items) || !reflect.DeepEqual(got.NotRead, c.notRead) {
			t.Errorf("%s:\n got %q\n     not read %q\nwant %q\n     not read %q", c.name, texts(got), got.NotRead, c.items, c.notRead)
		}
		for _, i := range got.Items {
			if strings.ContainsAny(i.Text, "\n\r") {
				t.Errorf("%s: %q is more than one line", c.name, i.Text)
			}
		}
	}
}

// Every word put in comes out, in an item or as not read, whatever holds it.
func TestNothingIsLost(t *testing.T) {
	unknown := `{"type":"hologram","content":[` + p("w9") + `]}`
	raw := adf(h("3", "w1"), p("w2", "w3"), ul(li(p("w4"), ul(li(p("w5"), `{"type":"codeBlock","content":[{"type":"text","text":"w6\nw7"}]}`)), p("w8"), unknown)),
		unknown, p("Given w10"), p("When w11"), `{"type":"blockquote","content":[`+p("w12")+`]}`,
		`{"type":"table","content":[{"type":"tableRow","content":[{"type":"tableCell","content":[`+p("w13")+`]}]}]}`,
		`{"type":"expand","attrs":{"title":"w14"},"content":[`+p("w15")+`]}`,
		`{"type":"paragraph","content":[{"type":"wormhole","text":"w16"},{"type":"mention","attrs":{"text":"w17"}},{"type":"status","attrs":{"text":"w18"}},{"type":"inlineCard","attrs":{"url":"https://w19"}},{"type":"inlineCard","attrs":{}}]}`)
	got := Parse(raw).Criteria()
	all := strings.Join(got.NotRead, "\n")
	for _, i := range got.Items {
		all += "\n" + i.Text + "\n" + strings.Join(i.Unread, "\n")
	}
	for i := 1; i <= 19; i++ {
		w := "w" + string(rune('0'+i))
		if i > 9 {
			w = "w1" + string(rune('0'+i-10))
		}
		if !strings.Contains(all, w) {
			t.Errorf("%s is lost:\n%s", w, all)
		}
	}
	for _, name := range []string{"hologram", "wormhole", "inlineCard"} {
		if !strings.Contains(all, name) {
			t.Errorf("the unknown part %s is not named", name)
		}
	}
	if len(got.Items) != 1 || !reflect.DeepEqual(got.Items[0].Unread, []string{"hologram"}) {
		t.Errorf("an unknown part inside an item is not on that item: %+v", got.Items)
	}
}

func TestSection(t *testing.T) {
	d := Parse(adf(p("Intro"), h("2", "Acceptance Criteria:"), h("3", "Web"), ul(li(p("A"))), h("2", "Notes"), ul(li(p("B")))))
	s, ok := d.Section("acceptance criteria")
	if c := s.Criteria(); !ok || !reflect.DeepEqual(texts(c), []string{"A"}) || !reflect.DeepEqual(c.NotRead, []string{"Web"}) {
		t.Fatalf("section = %v %+v", ok, c)
	}
	if _, ok := d.Section("criteria"); ok {
		t.Fatal("part of a heading matched")
	}
	bold := Parse(adf(p("Acceptance criteria"), ul(li(p("A")))))
	if s, ok := bold.Section("Acceptance criteria"); !ok || len(s.Criteria().Items) != 1 {
		t.Fatal("a bold line used as a heading is not read")
	}
}

func TestVisible(t *testing.T) {
	for in, want := range map[string]string{
		"plain, é and 👩‍💻": "plain, é and 👩‍💻",
		"a\x1b[2Kb":        `a\u{001b}[2Kb`,
		"a\u202eb":         `a\u{202e}b`,
		"a\u2066b":         `a\u{2066}b`,
		"a\u200bb":         `a\u{200b}b`,
		"a\u009bb":         `a\u{009b}b`,
		"a\nb":             `a\u{000a}b`,
	} {
		if got := Visible(in); got != want {
			t.Errorf("Visible(%q) = %q, want %q", in, got, want)
		}
		if Hidden(in) != (in != want) {
			t.Errorf("Hidden(%q) = %v", in, Hidden(in))
		}
	}
}
