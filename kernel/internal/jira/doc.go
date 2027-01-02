package jira

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Doc is a ticket's text as blocks, from Atlassian's structured document format or plain text.
type Doc struct{ blocks []block }

type blockKind int

const (
	kindText blockKind = iota
	kindHeading
	kindList
	kindOther // a table or something unknown: shown, never read as a criterion
)

type block struct {
	kind  blockKind
	level int
	text  string // may hold line breaks
	items []item
	// bold is a paragraph of one bold line: used as a title.
	bold bool
	// unread names node types this reader does not know that were inside the block.
	unread []string
}

// item is a list item: its own blocks, nested lists among them.
type item struct{ blocks []block }

type node struct {
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Attrs   json.RawMessage `json:"attrs"`
	Content []node          `json:"content"`
	Marks   []struct {
		Type  string          `json:"type"`
		Attrs json.RawMessage `json:"attrs"`
	} `json:"marks"`
}

// mark reports whether the node has this mark, and its "type" attribute (sub or sup).
func (n node) mark(name string) (kind string, ok bool) {
	for _, m := range n.Marks {
		if m.Type == name {
			return node{Attrs: m.Attrs}.attr("type"), true
		}
	}
	return "", false
}

// Parse reads a field's value: a structured document, a string, an option, or a list of these.
func Parse(raw json.RawMessage) Doc {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return Doc{}
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return parsePlain(s)
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) == nil {
		// Several options or strings: one item each.
		b := block{kind: kindList}
		for _, r := range list {
			if d := Parse(r); len(d.blocks) > 0 {
				b.items = append(b.items, item(d))
			}
		}
		if len(b.items) == 0 {
			return Doc{}
		}
		return Doc{blocks: []block{b}}
	}
	var n node
	if json.Unmarshal(raw, &n) == nil && n.Type == "doc" {
		return Doc{blocks: blocksOf(n.Content)}
	}
	var opt struct {
		Value string `json:"value"`
		Name  string `json:"name"`
	}
	if json.Unmarshal(raw, &opt) == nil && opt.Value+opt.Name != "" {
		return parsePlain(opt.Value + map[bool]string{true: opt.Name}[opt.Value == ""])
	}
	return Doc{blocks: []block{{kind: kindOther, unread: []string{"a value of an unknown kind"}}}}
}

// attr is a node attribute as text, or "".
func (n node) attr(name string) string {
	var m map[string]any
	if json.Unmarshal(n.Attrs, &m) != nil {
		return ""
	}
	switch v := m[name].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

// blocksOf reads block nodes. Wrappers (a panel, a column) are read as what they hold.
func blocksOf(nodes []node) []block {
	var out []block
	var inline []node // inline nodes directly among blocks: read as one paragraph
	flush := func() {
		if len(inline) > 0 {
			out = append(out, textBlock(kindText, inline))
			inline = nil
		}
	}
	for _, n := range nodes {
		if isInline(n.Type) {
			inline = append(inline, n)
			continue
		}
		flush()
		switch n.Type {
		case "paragraph", "codeBlock":
			if b := textBlock(kindText, n.Content); strings.TrimSpace(b.text) != "" || len(b.unread) > 0 {
				out = append(out, b)
			}
		case "heading":
			b := textBlock(kindHeading, n.Content)
			b.level, _ = strconv.Atoi(n.attr("level"))
			out = append(out, b)
		case "bulletList", "orderedList", "taskList", "decisionList":
			b := block{kind: kindList}
			for _, c := range n.Content {
				switch c.Type {
				case "taskList", "decisionList", "bulletList", "orderedList":
					// A task list nests its sub-list beside the item it belongs to.
					nested := blocksOf([]node{c})
					if k := len(b.items); k > 0 {
						b.items[k-1].blocks = append(b.items[k-1].blocks, nested...)
					} else {
						b.items = append(b.items, item{blocks: nested})
					}
				default:
					b.items = append(b.items, item{blocks: blocksOf(c.Content)})
				}
			}
			out = append(out, b)
		case "panel", "blockquote", "expand", "nestedExpand", "layoutSection", "layoutColumn", "bodiedExtension":
			if t := n.attr("title"); t != "" {
				out = append(out, block{kind: kindText, text: t})
			}
			out = append(out, blocksOf(n.Content)...)
		case "rule":
			// A divider holds no words.
		case "table":
			b := block{kind: kindOther}
			var rows []string
			for _, r := range n.Content {
				var cells []string
				for _, c := range r.Content {
					d := Doc{blocks: blocksOf(c.Content)}
					cells = append(cells, oneLine(d.Text()))
					b.unread = append(b.unread, d.unread()...)
				}
				rows = append(rows, strings.Join(cells, " | "))
			}
			b.text = strings.Join(rows, "\n")
			out = append(out, b)
		default:
			d := Doc{blocks: blocksOf(n.Content)}
			name := n.Type
			if name == "" {
				name = "a part with no type"
			}
			out = append(out, block{kind: kindOther, text: strings.TrimSpace(n.Text + d.Text()), unread: append([]string{name}, d.unread()...)})
		}
	}
	flush()
	return out
}

func isInline(t string) bool {
	switch t {
	case "text", "hardBreak", "mention", "emoji", "inlineCard", "status", "date", "placeholder", "mediaInline", "inlineExtension":
		return true
	}
	return false
}

func textBlock(kind blockKind, nodes []node) block {
	b := block{kind: kind}
	var s strings.Builder
	struck := ""
	words, allBold := false, true
	endStruck := func() {
		if t := oneLine(struck); t != "" {
			b.unread = append(b.unread, `crossed-out text "`+t+`"`)
		}
		struck = ""
	}
	for _, n := range nodes {
		// Crossed-out words were withdrawn: they are named, never read as part of the text.
		if _, ok := n.mark("strike"); ok && n.Type == "text" {
			struck += n.Text
			continue
		}
		endStruck()
		if n.Type != "text" || strings.TrimSpace(n.Text) != "" {
			_, strong := n.mark("strong")
			words, allBold = true, allBold && strong && n.Type == "text"
		}
		switch n.Type {
		case "text":
			t := n.Text
			if kind, ok := n.mark("subsup"); ok {
				raised, known := raise(t, kind)
				if t = raised; !known {
					b.unread = append(b.unread, map[bool]string{true: "subscript", false: "superscript"}[kind == "sub"]+` "`+oneLine(t)+`"`)
				}
			}
			s.WriteString(t)
		case "hardBreak":
			s.WriteByte('\n')
		case "mention", "status", "placeholder":
			s.WriteString(n.attr("text"))
		case "emoji":
			if t := n.attr("text"); t != "" {
				s.WriteString(t)
			} else {
				s.WriteString(n.attr("shortName"))
			}
		case "inlineCard":
			if u := n.attr("url"); u != "" {
				s.WriteString(u)
			} else {
				b.unread = append(b.unread, n.Type)
			}
		case "date":
			if ms, err := strconv.ParseInt(n.attr("timestamp"), 10, 64); err == nil {
				s.WriteString(time.UnixMilli(ms).UTC().Format("2006-01-02"))
			} else {
				b.unread = append(b.unread, n.Type)
			}
		default:
			inner := textBlock(kindText, n.Content)
			s.WriteString(n.Text + inner.text)
			b.unread = append(append(b.unread, n.Type), inner.unread...)
		}
	}
	endStruck()
	b.text = s.String()
	b.bold = words && allBold && !strings.Contains(strings.TrimSpace(b.text), "\n")
	return b
}

const plainDigits = "0123456789+-=()"

var (
	superDigits = []rune("⁰¹²³⁴⁵⁶⁷⁸⁹⁺⁻⁼⁽⁾")
	subDigits   = []rune("₀₁₂₃₄₅₆₇₈₉₊₋₌₍₎")
)

// raise writes a superscript or subscript number with the characters that mean it, so that ten to the
// sixth does not become 106; known is false, and s unchanged, when s holds anything else.
func raise(s, kind string) (out string, known bool) {
	to := superDigits
	if kind == "sub" {
		to = subDigits
	}
	var b strings.Builder
	for _, r := range s {
		i := strings.IndexRune(plainDigits, r)
		if i < 0 {
			return s, false
		}
		b.WriteRune(to[i])
	}
	return b.String(), true
}

// plainBoldRE is a line that is one bold run in Jira's old markup or Markdown.
var plainBoldRE = regexp.MustCompile(`^\s*(?:\*[^*\s][^*]*\*|\*\*[^*\s][^*]*\*\*):?\s*$`)

var plainItemRE = regexp.MustCompile(`^([ \t]*)(?:[-*+•]+|[0-9]+[.)]|#+)[ \t]+(.*)$`)

// parsePlain reads plain text: lines that start with a list marker are items, an indented marker (or a
// doubled one, as in Jira's old markup) nests, and an indented line continues its item.
func parsePlain(s string) Doc {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
	var out []block
	var para []string
	flush := func() {
		if t := strings.Join(para, "\n"); strings.TrimSpace(t) != "" {
			out = append(out, block{kind: kindText, text: t, bold: plainBoldRE.MatchString(t)})
		}
		para = nil
	}
	inList := false
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		m := plainItemRE.FindStringSubmatch(line)
		indented := line[0] == ' ' || line[0] == '\t'
		marker := strings.TrimLeft(line, " \t")
		deep := m != nil && (strings.HasPrefix(marker, "**") || strings.HasPrefix(marker, "--") || strings.HasPrefix(marker, "##"))
		switch {
		case m != nil && (!indented && !deep || !inList):
			flush()
			if !inList {
				out = append(out, block{kind: kindList})
				inList = true
			}
			l := &out[len(out)-1]
			l.items = append(l.items, item{blocks: []block{{kind: kindText, text: m[2]}}})
		case m != nil:
			flush()
			l := &out[len(out)-1]
			it := &l.items[len(l.items)-1]
			if k := len(it.blocks); k == 0 || it.blocks[k-1].kind != kindList {
				it.blocks = append(it.blocks, block{kind: kindList})
			}
			sub := &it.blocks[len(it.blocks)-1]
			sub.items = append(sub.items, item{blocks: []block{{kind: kindText, text: m[2]}}})
		case inList && indented:
			l := &out[len(out)-1]
			it := &l.items[len(l.items)-1]
			it.blocks = append(it.blocks, block{kind: kindText, text: strings.TrimSpace(line)})
		default:
			inList = false
			para = append(para, line)
		}
	}
	flush()
	return Doc{blocks: out}
}

// Section returns what stands under the first heading with this text (letter case, surrounding space
// and a closing colon ignored), up to the next heading of its level or above. A short bold line is
// often used as a heading; a paragraph that is only these words counts as one.
func (d Doc) Section(heading string) (Doc, bool) {
	want := headingKey(heading)
	for i, b := range d.blocks {
		if (b.kind != kindHeading && b.kind != kindText) || headingKey(b.text) != want {
			continue
		}
		end := len(d.blocks)
		for j := i + 1; j < len(d.blocks); j++ {
			if n := d.blocks[j]; n.kind == kindHeading && (b.kind == kindText || n.level <= b.level) {
				end = j
				break
			}
		}
		return Doc{blocks: d.blocks[i+1 : end]}, true
	}
	return Doc{}, false
}

func headingKey(s string) string {
	s = strings.ToLower(oneLine(s))
	return strings.TrimSpace(strings.TrimSuffix(strings.Trim(s, "* "), ":"))
}

// Text is the whole document as lines.
func (d Doc) Text() string {
	var lines []string
	for _, b := range d.blocks {
		if b.kind == kindList {
			for _, it := range b.items {
				lines = append(lines, "- "+strings.ReplaceAll(Doc(it).Text(), "\n", "\n  "))
			}
		} else if b.text != "" {
			lines = append(lines, b.text)
		}
		for _, u := range b.unread {
			lines = append(lines, "[not read: "+u+"]")
		}
	}
	return strings.Join(lines, "\n")
}

// Empty reports whether the document holds nothing to read.
func (d Doc) Empty() bool { return strings.TrimSpace(d.Text()) == "" }

func (d Doc) unread() []string {
	var out []string
	for _, b := range d.blocks {
		out = append(out, b.unread...)
		for _, it := range b.items {
			out = append(out, Doc(it).unread()...)
		}
	}
	return out
}

// Criterion is one item on one line. Unread names parts of it this reader does not know.
type Criterion struct {
	Text   string
	Unread []string
}

// Criteria is a criteria value split into items, and the text that is not one.
type Criteria struct {
	Items   []Criterion
	NotRead []string
}

var (
	gherkinStartRE = regexp.MustCompile(`(?i)^(scenario( outline)?\s*:|given\b)`)
	gherkinGivenRE = regexp.MustCompile(`(?i)^(\*\*)?given\b`)
	gherkinStepRE  = regexp.MustCompile(`(?i)^(given|when|then|and|but|examples?\s*:|\|)`)
	// An item that is one step of several, and no more: see stepRun.
	stepItemRE = regexp.MustCompile(`(?i)^(scenario|given|when|then|and|but)(?: outline)?(?:\s*:|\s|$)`)
	whenRE     = regexp.MustCompile(`(?i)\bwhen\b`)

	gherkinThenRE = regexp.MustCompile(`(?i)(^|[\n;,.]\s*|\s)then\b`)
)

// stepRun is the end of the run of items from i that together are one Given/When/Then, or i when there
// is none. Only items that are each one step count, and only with a Then of its own: "Given names are
// shown" and "When it fails, then the cart is kept" are criteria by themselves. started says the
// paragraphs above left a Given or a Scenario open.
func stepRun(items []item, i int, started bool) int {
	end, sawWhen := i, false
	for j := i; j < len(items); j++ {
		text := itemLine(items[j])
		m := stepItemRE.FindStringSubmatch(text)
		if m == nil {
			break
		}
		word, whole := strings.ToLower(m[1]), gherkinThenRE.MatchString(text[len(m[1]):])
		switch word {
		case "scenario":
			if j > i {
				return end
			}
			started = true
			continue
		case "given":
			if whole || end > i || j > i && !started {
				return end
			}
			started, sawWhen = true, whenRE.MatchString(text)
			continue
		}
		if !started {
			return end
		}
		switch word {
		case "when":
			if whole || sawWhen && end == i {
				return end
			}
			sawWhen = true
		case "then":
			end = j + 1
		default: // and, but: part of what came before
			if end == j {
				end = j + 1
			}
		}
	}
	return end
}

// Criteria splits the document (SPEC JIRA-INV-6, JIRA-INV-7).
func (d Doc) Criteria() Criteria {
	var out Criteria
	// A value that is one line is clauses.
	if len(d.blocks) == 1 && d.blocks[0].kind == kindText {
		b := d.blocks[0]
		if t := strings.TrimSpace(b.text); t != "" && !strings.ContainsAny(t, "\n\r\u2028\u2029") {
			if gherkinGivenRE.MatchString(t) && gherkinThenRE.MatchString(t) {
				out.Items = append(out.Items, Criterion{Text: t, Unread: b.unread})
				return out
			}
			for _, c := range strings.Split(t, ";") {
				if c = strings.TrimSpace(c); c != "" {
					out.Items = append(out.Items, Criterion{Text: c})
				}
			}
			if k := len(out.Items); k > 0 {
				out.Items[k-1].Unread = b.unread
			}
			return out
		}
	}
	// aside says a bold title was passed: what is under it may be "Out of scope" as well as more
	// criteria, and only a person can tell, so its lines are shown and can be picked.
	aside := false
	addItem := func(c Criterion) {
		if aside {
			out.NotRead = append(append(out.NotRead, c.Text), unreadNotes(c.Unread)...)
			return
		}
		out.Items = append(out.Items, c)
	}
	var open []string // the lines of the Given/When/Then block being read
	var openUnread []string
	hasStep := false // it is past its first Given or Scenario
	closeBlock := func() {
		if len(open) == 0 {
			return
		}
		text := oneLine(strings.Join(open, "\n"))
		if gherkinThenRE.MatchString(text) {
			addItem(Criterion{Text: text, Unread: openUnread})
		} else {
			out.NotRead = append(out.NotRead, text)
			out.NotRead = append(out.NotRead, unreadNotes(openUnread)...)
		}
		open, openUnread, hasStep = nil, nil, false
	}
	// lines feeds text lines; glued says they belong together (one paragraph), so a line that starts
	// with no step word continues the step above it.
	lines := func(text string, unread []string) {
		glued := false
		for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
			l = strings.TrimSpace(l)
			if l == "" {
				continue
			}
			switch {
			case gherkinStartRE.MatchString(l) && (len(open) == 0 || hasStep):
				closeBlock()
				open, glued = append(open, l), true
			case len(open) > 0 && (glued || gherkinStepRE.MatchString(l)):
				open, glued = append(open, l), true
			default:
				closeBlock()
				out.NotRead = append(out.NotRead, l)
			}
			if len(open) > 0 && gherkinThenRE.MatchString(open[len(open)-1]) {
				hasStep = true
			}
		}
		if len(unread) > 0 {
			if len(open) > 0 {
				openUnread = append(openUnread, unread...)
			} else {
				out.NotRead = append(out.NotRead, unreadNotes(unread)...)
			}
		}
	}
	for _, b := range d.blocks {
		switch b.kind {
		case kindList:
			for i := 0; i < len(b.items); {
				if end := stepRun(b.items, i, len(open) > 0 && !hasStep); end > i {
					for ; i < end; i++ {
						lines(itemLine(b.items[i]), Doc(b.items[i]).unread())
					}
					closeBlock()
					continue
				}
				closeBlock()
				text, unread := itemLine(b.items[i]), Doc(b.items[i]).unread()
				i++
				if text == "" {
					out.NotRead = append(out.NotRead, unreadNotes(unread)...)
					continue
				}
				addItem(Criterion{Text: text, Unread: unread})
			}
			closeBlock()
		case kindText:
			if t := strings.TrimSpace(strings.Trim(b.text, "* ")); b.bold && !gherkinStepRE.MatchString(t) && !gherkinStartRE.MatchString(t) {
				closeBlock()
				aside = !strings.Contains(strings.ToLower(t), "criteria")
			}
			lines(b.text, b.unread)
		default:
			closeBlock()
			if b.kind == kindHeading {
				aside = false
			}
			for _, l := range strings.Split(b.text, "\n") {
				if l = strings.TrimSpace(l); l != "" {
					out.NotRead = append(out.NotRead, l)
				}
			}
			out.NotRead = append(out.NotRead, unreadNotes(b.unread)...)
		}
	}
	closeBlock()
	return out
}

func unreadNotes(types []string) []string {
	var out []string
	for _, t := range types {
		out = append(out, "[not read: "+t+"]")
	}
	return out
}

// itemLine is a list item on one line: its own lines joined with spaces, its nested items with "; "
// (after a colon, a space).
func itemLine(it item) string {
	s := ""
	nested := false // what came last was a nested item
	add := func(t string, isNested bool) {
		t = oneLine(t)
		switch {
		case t == "":
			return
		case s == "":
			s = t
		case (isNested || nested) && !strings.HasSuffix(s, ":"):
			s += "; " + t
		default:
			s += " " + t
		}
		nested = isNested
	}
	for _, b := range it.blocks {
		if b.kind == kindList {
			for _, sub := range b.items {
				add(itemLine(sub), true)
			}
		} else {
			add(b.text, false)
		}
	}
	return s
}

// oneLine turns every run of line breaks, and the space around it, into one space.
func oneLine(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '\n' || r == '\r' || r == '\v' || r == '\f' || r == 0x85 || r == 0x2028 || r == 0x2029
	})
	out := parts[:0]
	for _, p := range parts {
		if p = strings.TrimSpace(strings.ReplaceAll(p, "\t", " ")); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}

// OneLine is oneLine for text that comes from elsewhere (a model, a keyboard).
func OneLine(s string) string { return oneLine(s) }

// hiddenRune reports whether r, between prev and next (0 at an end), shows as nothing. Text nobody sees
// can still instruct a model, so a character that is only sometimes visible counts where it is not.
func hiddenRune(prev, r, next rune) bool {
	switch {
	case r == 0x200C || r == 0x200D: // joiners: part of words in some scripts, after a Latin word too, and of emoji
		return prev == 0 || unicode.IsSpace(prev) || prev != 0xFE0F && invisible(prev) || prev <= unicode.MaxASCII && next <= unicode.MaxASCII
	case (r == 0xFE0E || r == 0xFE0F) && !unicode.Is(unicode.Han, prev): // they choose how a symbol, or a digit of a keycap, is drawn
		return !unicode.IsSymbol(prev) && !unicode.IsDigit(prev) && prev != '*' && prev != '#' && prev != 0x2139 && (prev <= unicode.MaxASCII || !unicode.IsPunct(prev))
	case r >= 0x180B && r <= 0x180D || r == 0x180F: // the form of a Mongolian letter
		return !unicode.Is(unicode.Mongolian, prev) || invisible(prev)
	case r >= 0xFE00 && r <= 0xFE0F || r >= 0xE0100 && r <= 0xE011F: // the form of an ideograph, as in names
		return !unicode.Is(unicode.Han, prev)
	case r == unicode.ReplacementChar || r == 0x2028 || r == 0x2029:
		return true
	}
	return unicode.IsControl(r) || invisible(r)
}

// invisible are the characters that draw nothing wherever they stand: format characters, variation
// selectors, and letters and marks that are blank.
func invisible(r rune) bool {
	switch {
	case unicode.Is(unicode.Cf, r), unicode.Is(unicode.Variation_Selector, r):
		return true
	case r == 0x034F, r == 0x115F, r == 0x1160, r == 0x3164, r == 0xFFA0, r == 0x2800, r == 0x17B4, r == 0x17B5:
		return true
	}
	return unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)
}

// Hidden reports whether s holds a character a screen does not show as itself.
func Hidden(s string) bool {
	rs := []rune(s)
	for i := range rs {
		if hiddenAt(rs, i) {
			return true
		}
	}
	return false
}

func hiddenAt(rs []rune, i int) bool {
	var prev, next rune
	if i > 0 {
		prev = rs[i-1]
	}
	if i+1 < len(rs) {
		next = rs[i+1]
	}
	return hiddenRune(prev, rs[i], next)
}

// Visible shows such characters as escapes. Line breaks are escaped too: split lines first.
func Visible(s string) string {
	if !Hidden(s) {
		return s
	}
	var b strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		if hiddenAt(rs, i) {
			fmt.Fprintf(&b, "\\u{%04x}", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
