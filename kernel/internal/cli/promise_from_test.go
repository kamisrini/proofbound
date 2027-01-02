package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kamisrini/proofbound/kernel/internal/connector/intent/sdd"
)

// Promises from a ticket the agent read (docs/plans/p21-promises-through-the-agent-spec.md §6).

func (f *promiseFix) draft(ticket, text string) {
	uiWrite(f.t, f.root, agentDraftPath(ticket), text)
}

func (f *promiseFix) hasDraft(ticket string) bool {
	_, err := os.Lstat(filepath.Join(f.root, agentDraftPath(ticket)))
	return err == nil
}

// Tests 1, 3, 5: the words, the notice before the first question, what was left out, the record.
func TestPromiseFromDraft(t *testing.T) {
	bothKits(t, func(t *testing.T, kit string) {
		f := newPromiseFix(t, kit)
		lines := []string{"The cart shows the total with tax", "#1 in the list is the newest order", "- a \"quoted\" $(rm x) `y` line", "It is **bold**"}
		if kit == sdd.Kit {
			// OpenSpec reads such a line as a heading: it is refused where a person sees it, never skipped.
			f.draft("SHOP-123", lines[1]+"\n")
			f.refused([]string{"--from", "SHOP-123"}, []string{"none", "y"}, "would not be read back as you wrote it")
			lines[1] = "No. 1 in the list is the newest order"
		}
		f.draft("SHOP-123", "\ufeff"+lines[0]+"\r\n\r\n"+lines[1]+"\nLEFT OUT: It feels fast (no number)\n"+lines[2]+"\n\t"+lines[3])
		out := f.good([]string{"--from", "SHOP-123", "--not", "app.conf"}, "y", "y")
		wants(t, out, "from a draft, .proofbound/drafts/SHOP-123.promises. An agent may have written it.", "Proofbound has not read SHOP-123", "Left out, the draft says:\n  It feels fast (no number)", "Said to come from SHOP-123, which Proofbound has not read.")
		if n, q := strings.Index(out, "has not read"), strings.Index(out, "What must the agent not touch"); n < 0 || n > q {
			t.Errorf("the notice comes after the question:\n%s", out)
		}
		ps, cause := sdd.ReadPromises(kit, f.read(ticketSpecPath(kit, "shop-123")))
		if cause != "" || len(ps) != len(lines) {
			t.Fatalf("read %v %s", ps, cause)
		}
		for i, p := range ps {
			if p.Statement != lines[i] {
				t.Errorf("promise %d = %q, want %q", i+1, p.Statement, lines[i])
			}
		}
		if got := uiGit(t, f.root, "show", "--format=%B", "HEAD"); strings.Contains(got, "feels fast") || !strings.HasPrefix(got, "Promise: shop-123 (SHOP-123)\n") {
			t.Errorf("commit:\n%s", got)
		}
		if got := f.read(changeFolder(kit, "shop-123") + promisedFromFile); got != promisedFromHead+"SHOP-123 1\nSHOP-123 2\nSHOP-123 3\nSHOP-123 4\n" {
			t.Errorf("record = %q", got)
		}
		if f.hasDraft("SHOP-123") {
			t.Error("the draft is still there")
		}
		if claim, err := currentTask(f.root); err != nil || claim != "sdd:shop-123" {
			t.Errorf("task = %q %v", claim, err)
		}
		lacks(t, f.good([]string{"--add", "shop-123", "Typed"}, "none", "y"), "has not read")
	})
}

// Test 2: an agent, with no terminal, gets a check of its draft and a command that works as pasted.
func TestPromiseFromNeedsATerminal(t *testing.T) {
	f := newPromiseFix(t, sdd.KitSpecKit)
	f.tty = false
	f.draft("#42", "It works\nleft out: x\n")
	out := f.refused([]string{"--from", "#42", "--name", "x1"}, nil, "can be read: 1 promise(s), 1 left out", "no flag does")
	_, line, _ := strings.Cut(out, "terminal:\n  proofbound promise ")
	got, err := exec.Command("sh", "-c", "printf '%s|' "+line).Output()
	f.must(err)
	if string(got) != "--from|#42|--name|x1|" {
		t.Errorf("pasted = %q", got)
	}
	if !f.hasDraft("#42") {
		t.Error("the draft is gone")
	}
	// What would fail for the person is said to the agent, and no command is handed over.
	uiWrite(t, f.root, "specs/pay/spec.md", "x\n")
	f.commit("dana", "pay")
	f.draft("PAY", "It works\n")
	for says, args := range map[string][]string{
		"add --name": {"--from", "#42"}, "exists already": {"--from", "PAY"}, "was not made by this command": {"--from", "PAY", "--add", "pay"}, "no change": {"--from", "PAY", "--add", "nobody"},
	} {
		lacks(t, f.refused(args, nil, says), "run it in their own terminal", "can be read")
	}
}

// Test 3: with sentences no draft is read, named as the source or removed.
func TestPromiseFromSentences(t *testing.T) {
	f := newPromiseFix(t, sdd.KitSpecKit)
	f.draft("SHOP-1", "Other words\n")
	out := f.good([]string{"It works", "--from", "SHOP-1"}, "none", "y")
	wants(t, out, "These words are said to come from SHOP-1.", "It was not read, and stays")
	lacks(t, out, "are from a draft", "Other words")
	if !f.hasDraft("SHOP-1") {
		t.Error("a draft nobody was shown is gone")
	}
}

// Test 4: what was shown is what is written; a newer draft stays, and so does one after a no.
func TestPromiseFromReadOnce(t *testing.T) {
	bothKits(t, func(t *testing.T, kit string) {
		f := newPromiseFix(t, kit)
		f.draft("SHOP-1", "It works\n")
		f.good([]string{"--from", "SHOP-1"}, "none", "n")
		if !f.hasDraft("SHOP-1") {
			t.Fatal("a no removed the draft")
		}
		f.before = func(next string) {
			if next == "y" {
				f.draft("SHOP-1", "It is free\n")
			}
		}
		wants(t, f.good([]string{"--from", "SHOP-1"}, "none", "y"), "changed while you were answering, so it stays")
		if got := f.promises("shop-1"); !strings.HasSuffix(got, " It works") {
			t.Errorf("promises = %s", got)
		}
		if f.read(agentDraftPath("SHOP-1")) != "It is free\n" {
			t.Error("the newer draft is gone")
		}
	})
}

// Test 6: what is refused, with nothing written.
func TestPromiseFromRefusals(t *testing.T) {
	f := newPromiseFix(t, sdd.KitSpecKit)
	for _, n := range []string{"https://acme.atlassian.net/browse/SHOP-1", "acme.atlassian.net", "a/b", "../x", "SHOP 1", "-x", strings.Repeat("a", 101)} {
		f.refused([]string{"--from", n}, nil, "not its address")
	}
	f.refused([]string{"--from", "SHOP-1"}, nil, "there is no draft")
	for text, says := range map[string]string{
		"": "holds no promise", "left out: a\n\n": "holds no promise", "a\xff\n": "not UTF-8",
		strings.Repeat("a\n", 51): "51 promises", strings.Repeat("a", agentDraftBytes+1): "larger than",
		"ok\na\u202eb\n": "line 2 of", "a\U000e0141b\n": "hidden or control", "a\u3164\n": "hidden or control", "a\u200db\n": "hidden or control",
		"<!-- proofbound:promise -->\n": "mark a spec",
	} {
		f.draft("SHOP-1", text)
		f.refused([]string{"--from", "SHOP-1"}, nil, says)
	}
	f.draft("PROJ_A-1", "It works\n")
	f.refused([]string{"--from", "PROJ_A-1"}, nil, "add --name")
	f.must(os.Remove(filepath.Join(f.root, agentDraftPath("SHOP-1"))))
	f.must(os.Symlink(filepath.Join(f.root, "price.sh"), filepath.Join(f.root, agentDraftPath("SHOP-1"))))
	f.refused([]string{"--from", "SHOP-1"}, nil, "symbolic link")
	f.must(os.Remove(filepath.Join(f.root, agentDraftPath("SHOP-1"))))
	f.draft("SHOP-1", "It works\n")
	uiGit(t, f.root, "add", "-f", agentDraftPath("SHOP-1"))
	f.refused([]string{"--from", "SHOP-1"}, nil, "git does not ignore")
	uiGit(t, f.root, "rm", "-q", "--cached", agentDraftPath("SHOP-1"))
	// The control: the same draft, ignored, with an emoji and its selector.
	f.draft("SHOP-1", "It shows ☀\ufe0f\n")
	f.good([]string{"--from", "SHOP-1"}, "none", "y")
}

// A file git ignores is named before anything is asked, in a new change and with --add.
func TestPromiseFromIgnoredRecord(t *testing.T) {
	bothKits(t, func(t *testing.T, kit string) {
		f := newPromiseFix(t, kit)
		f.good([]string{"It works", "--name", "x1"}, "none", "y")
		f.must(os.Remove(filepath.Join(f.root, taskFile)))
		f.must(os.WriteFile(filepath.Join(f.root, ".git/info/exclude"), []byte("*.txt\n"), 0o644))
		f.draft("SHOP-1", "It is free\n")
		for _, args := range [][]string{{"--from", "SHOP-1"}, {"--from", "SHOP-1", "--add", "x1"}} {
			lacks(t, f.refused(args, nil, "git ignores", promisedFromFile), "What must the agent")
		}
		f.good([]string{"It is fast", "--name", "x2"}, "none", "y")
	})
}

// Test 7: [a] and [d], only with --from.
func TestPromiseFromChangesTheList(t *testing.T) {
	bothKits(t, func(t *testing.T, kit string) {
		f := newPromiseFix(t, kit)
		f.draft("SHOP-1", "One\nTwo\nThree\n")
		out := f.good([]string{"--from", "SHOP-1"}, "none", "d", "9", "2", "a", "Four", "e", "1", "First", "y")
		wants(t, out, "Please give its number")
		ps, _ := sdd.ReadPromises(kit, f.read(ticketSpecPath(kit, "shop-1")))
		var got []string
		for _, p := range ps {
			got = append(got, p.Statement)
		}
		if strings.Join(got, "|") != "First|Three|Four" {
			t.Errorf("promises = %q", got)
		}
		if !strings.HasSuffix(f.read(changeFolder(kit, "shop-1")+promisedFromFile), "SHOP-1 2\nSHOP-1 3\n") {
			t.Error("the record is not the list's")
		}
		f.must(os.Remove(filepath.Join(f.root, taskFile)))
		f.draft("SHOP-2", "One\n")
		wants(t, f.good([]string{"--from", "SHOP-2"}, "none", "d", "y"), "It is the only one")
		f.must(os.Remove(filepath.Join(f.root, taskFile)))
		wants(t, f.good([]string{"It works"}, "none", "a", "n"), "Please answer y, n, e, r, o")
	})
}

// Test 11: each promise is said to come from its own ticket, a typed one from none; --add keeps the spec
// byte for byte and adds no promise twice.
func TestPromiseFromPerPromise(t *testing.T) {
	bothKits(t, func(t *testing.T, kit string) {
		ctx := context.Background()
		f := newPromiseFix(t, kit)
		f.draft("SHOP-123", "One\nTwo\n")
		f.good([]string{"--from", "SHOP-123"}, "none", "y")
		f.good([]string{"--add", "shop-123", "Typed"}, "none", "y")
		old := f.read(ticketSpecPath(kit, "shop-123"))
		f.draft("SHOP-9", "Two\nFour\n")
		out := f.good([]string{"--from", "SHOP-9", "--add", "shop-123"}, "none", "y")
		wants(t, out, "Already promised, and not added again: ", "Said to come from SHOP-9")
		if !strings.HasPrefix(f.read(ticketSpecPath(kit, "shop-123")), old) {
			t.Error("the spec's text changed")
		}
		if got := uiGit(t, f.root, "log", "-1", "--format=%s"); got != "Promise added: shop-123 (SHOP-9)" {
			t.Errorf("subject = %q", got)
		}
		label := func(n int) string { return newPromises(kit, "shop-123", n, []string{""})[0].name }
		want := []string{label(1) + ", " + label(2) + " are said to come from SHOP-123; Proofbound has not read it", label(4) + " is said to come from SHOP-9; Proofbound has not read it"}
		if got := fromSaid(ctx, f.root, "HEAD", []string{"shop-123"}); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("said = %q", got)
		}
		var started strings.Builder
		f.must(runTask(f.root, "start", "shop-123", &started))
		wants(t, started.String(), want...)
		f.draft("SHOP-9", "Two\nFour\n")
		before := f.head()
		wants(t, f.good([]string{"--from", "SHOP-9", "--add", "shop-123"}), "Nothing new to add")
		if f.head() != before {
			t.Error("a commit was made")
		}
		// Lines that are no ticket and promise of the spec say nothing.
		appendFile(t, f.root, changeFolder(kit, "shop-123")+promisedFromFile, "SHOP-7 99\nsee https://x.test 1\nSHOP-8 1 approved by all\n")
		f.commit("Claude", "forged")
		if got := fromSaid(ctx, f.root, "HEAD", []string{"shop-123"}); len(got) != 2 {
			t.Errorf("said = %q", got)
		}
	})
}

// Test 9: an imported ticket and one agreed here refuse each other's change.
func TestPromiseFromAndImport(t *testing.T) {
	bothKits(t, func(t *testing.T, kit string) {
		tf := newTicketFix(t, kit)
		tf.jira.tickets["SHOP-1"], tf.jira.tickets["SHOP-2"] = story("A"), story("B")
		tf.ok("import SHOP-1")
		tf.ok("confirm SHOP-1", "y")
		tf.commit("dana", "promises")
		f := &promiseFix{ticketFix: tf}
		f.draft("SHOP-1", "A\n")
		f.refused([]string{"--from", "SHOP-1"}, nil, "exists already")
		f.refused([]string{"--from", "SHOP-1", "--add", "shop-1"}, nil, "imported from Jira")
		f.draft("SHOP-2", "B\n")
		f.good([]string{"--from", "SHOP-2"}, "none", "y")
		if out, err := tf.do("import SHOP-2"); err == nil || !strings.Contains(err.Error(), "no ticket record explains it") {
			t.Errorf("%v\n%s", err, out)
		}
	})
}

// Test 10: the one file under .proofbound/ an agent may write while a task is active.
func TestPromiseDraftAtTheHook(t *testing.T) {
	f := newPromiseFix(t, sdd.KitSpecKit)
	f.good([]string{"It works", "--name", "x1"}, "none", "y")
	f.must(os.MkdirAll(filepath.Join(f.root, ".proofbound/drafts"), 0o755))
	f.must(os.Symlink("../sdd-profile.json", filepath.Join(f.root, ".proofbound/drafts/LINK-1.promises")))
	// Links to what does not exist yet: a write would create it.
	for name, to := range map[string]string{"NEW-1": "../off-limits.paths", "NEW-2": "../keys/mallory.pub", "NEW-3": filepath.Join(f.root, ".proofbound/tests.json"), "NEW-4": "NEW-1.promises"} {
		f.must(os.Symlink(to, filepath.Join(f.root, agentDraftPath(name))))
	}
	for path, allowed := range map[string]bool{
		".proofbound/drafts/SHOP-123.promises": true, ".proofbound/drafts/#42.promises": true,
		".proofbound/off-limits.paths": false, ".proofbound/drafts/x/y.promises": false, ".proofbound/drafts/x.json": false,
		".proofbound/drafts/../tests.json": false, ".proofbound/drafts/LINK-1.promises": false,
		".proofbound/drafts/NEW-1.promises": false, ".proofbound/drafts/NEW-2.promises": false, ".proofbound/drafts/NEW-3.promises": false, ".proofbound/drafts/NEW-4.promises": false, ".proofbound/keys/SHOP-1.promises": false,
	} {
		for name, file := range map[string]string{"given": path, "absolute": filepath.Join(f.root, path)} {
			ok, why := perimeterDecision(context.Background(), call(f.root, "Write", file))
			if ok != allowed {
				t.Errorf("%s (%s): allowed = %v %s", path, name, ok, why)
			}
		}
	}
}
