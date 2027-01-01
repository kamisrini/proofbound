package cli

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/kamisrini/proofbound/kernel/internal/connector/intent/sdd"
)

// ticketParts is a spec file's imported part, taken apart: what the import wrote is made again from
// the promises, and everything else in it is a person's own text and is carried over (CLI-INV-233).
type ticketParts struct {
	head  []string         // above the first promise
	under map[int][]string // below a promise, by its number: an OpenSpec scenario, a note
	tail  []string         // from a section of the person's own on, or below "Not promised"
	// dropped are the words of each dropped criterion as the file has them; "" when its line is gone.
	// The ticket's own words may have been reworded to keep them out of git.
	dropped []string
}

var (
	ticketIntroRE   = regexp.MustCompile("^Promises agreed from \\S+ \\(https://\\S+\\)\\. `proofbound ticket confirm` writes this part\\.$")
	ticketFRLineRE  = regexp.MustCompile(`^[-*] \*\*FR-([0-9]{1,9})(?: \([^()*]+\))?:?\*\*:? `)
	ticketReqLineRE = regexp.MustCompile(`(?i)^###[ \t]*requirement:[ \t]*[A-Z][A-Z0-9_]+-[0-9]+ promise ([0-9]{1,9})[ \t]*$`)
	ticketSectionRE = regexp.MustCompile(`^##?[ \t]+\S`)
)

// ticketBounds finds the imported part in spec, whose line ends are "\n".
func ticketBounds(spec string) (begin, end int, ok bool) {
	begin, end = strings.Index(spec, ticketRegionBegin), strings.Index(spec, ticketRegionEnd+"\n")
	ok = begin >= 0 && end > begin && strings.Count(spec, ticketRegionBegin) == 1 && strings.Count(spec, ticketRegionEnd) == 1
	return begin, end, ok
}

// splitTicketRegion takes the imported part of spec apart. drops are the drops of the record that was
// written with it.
func splitTicketRegion(kit, spec string, drops []ticketDropped) ticketParts {
	parts := ticketParts{under: map[int][]string{}, dropped: make([]string, len(drops))}
	spec = strings.ReplaceAll(spec, "\r\n", "\n")
	begin, end, ok := ticketBounds(spec)
	if !ok {
		return parts
	}
	region := strings.TrimSuffix(strings.TrimPrefix(spec[begin+len(ticketRegionBegin):end], "\n"), "\n")
	statements := map[int]string{}
	got, _ := sdd.ReadPromises(kit, region)
	for _, p := range got {
		if n, ok := ticketNumber(p); ok {
			statements[n] = p.Statement
		}
	}
	const head, tail = 0, -1
	at := head
	heading := 0     // an OpenSpec promise whose statement line has not come yet
	wrapped := false // in the indented lines a Spec Kit promise goes on with: they are in its words
	keep := func(l string) {
		switch at {
		case head:
			parts.head = append(parts.head, l)
		case tail:
			parts.tail = append(parts.tail, l)
		default:
			parts.under[at] = append(parts.under[at], l)
		}
	}
	lines := strings.Split(region, "\n")
	fenced := sdd.Fenced(lines)
	for i, l := range lines {
		if fenced[i] {
			wrapped = false
			keep(l)
			continue
		}
		if wrapped && strings.TrimSpace(l) != "" && (l[0] == ' ' || l[0] == '\t') {
			continue
		}
		wrapped = false
		if m := ticketFRLineRE.FindStringSubmatch(l); m != nil && kit == sdd.KitSpecKit {
			at, _ = strconv.Atoi(m[1])
			wrapped = true
			continue
		}
		if m := ticketReqLineRE.FindStringSubmatch(l); m != nil && kit == sdd.Kit {
			at, _ = strconv.Atoi(m[1])
			heading = at
			continue
		}
		if heading != 0 && strings.TrimSpace(l) != "" && strings.TrimSpace(l) == strings.TrimSpace(statements[heading]) {
			heading = 0
			continue
		}
		switch {
		case ticketIntroRE.MatchString(l):
			continue
		case l == "## ADDED Requirements" && kit == sdd.Kit, l == "## Requirements" && kit == sdd.KitSpecKit:
			continue
		case l == "## Not promised":
			at = tail
			continue
		case ticketSectionRE.MatchString(l):
			at = tail
		case takeDropped(parts.dropped, drops, l):
			continue
		}
		keep(l)
	}
	parts.head, parts.tail = trimBlank(parts.head), trimBlank(parts.tail)
	for n, ls := range parts.under {
		if ls = trimBlankEnd(ls); len(ls) == 0 {
			delete(parts.under, n)
		} else {
			parts.under[n] = ls
		}
	}
	return parts
}

func droppedLine(text, reason string) string { return "- Left out: " + text + " (why: " + reason + ")" }

// takeDropped gives a "Left out" line to the first drop with its reason that has no words yet.
func takeDropped(words []string, drops []ticketDropped, line string) bool {
	rest, ok := strings.CutPrefix(line, "- Left out: ")
	if !ok {
		return false
	}
	for i, d := range drops {
		if text, ok := strings.CutSuffix(rest, " (why: "+d.Reason+")"); ok && words[i] == "" && text != "" {
			words[i] = text
			return true
		}
	}
	return false
}

func trimBlankEnd(ls []string) []string {
	for len(ls) > 0 && strings.TrimSpace(ls[len(ls)-1]) == "" {
		ls = ls[:len(ls)-1]
	}
	return ls
}

func trimBlank(ls []string) []string {
	ls = trimBlankEnd(ls)
	for len(ls) > 0 && strings.TrimSpace(ls[0]) == "" {
		ls = ls[1:]
	}
	return ls
}
