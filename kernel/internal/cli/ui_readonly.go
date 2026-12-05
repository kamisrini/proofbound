package cli

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// The read-only box (docs/plans/ui-functional-spec.md 1g, CLI-INV-92): one box at the top of each
// page says who is viewing, what a read-only person can do, and the remedy for localActor's problem.

type readOnlyStep struct {
	Words   string `json:"words"`
	Command string `json:"command,omitempty"`
}

type readOnlyBox struct {
	User    string         `json:"user"`
	Kind    string         `json:"kind"`
	Problem string         `json:"problem"`
	Steps   []readOnlyStep `json:"steps"`
}

// readOnlyFor is the box for a read-only actor, nil when the local key may act.
func readOnlyFor(ctx context.Context, root string, a actor) *readOnlyBox {
	if a.Problem == "" && a.Name != "" {
		return nil
	}
	user := printableUnit(strings.TrimSpace(gitOutput(ctx, root, "config", "user.name")))
	if user == "" {
		user = "this machine's user"
	}
	box := &readOnlyBox{User: user, Kind: a.kind, Problem: printableUnit(a.Problem)}
	you := pbwarranty.KeyName(user)
	if you == "" {
		you = "<you>"
	}
	initStep := readOnlyStep{Words: "Declare this machine's key under your name:", Command: "proofbound keys init --name " + you}
	commitStep := readOnlyStep{Words: "Then commit the .pub file it writes:", Command: "git add .proofbound/keys/" + you + ".pub && git commit -m \"declare " + you + "'s key\""}
	switch a.kind {
	case actorNoLocation:
		box.Steps = []readOnlyStep{{Words: "Proofbound cannot find where this machine's signing key lives (" + strings.TrimPrefix(box.Problem, "no signing key location: ") + "): set PROOFBOUND_KEY to a key file outside any repository:", Command: "export PROOFBOUND_KEY=/path/outside/any/repository/signing-key"}}
	case actorNoKey:
		initStep.Words = "This machine has no signing key. Make one:"
		box.Steps = []readOnlyStep{initStep, commitStep}
	case actorNotDeclared:
		if file := uncommittedPub(ctx, root, a.pub); file != "" {
			box.Steps = []readOnlyStep{{Words: "Your key's .pub file is in the worktree but not committed. Commit it:", Command: "git add " + file + " && git commit -m \"declare a reviewer key\""}}
		} else {
			initStep.Words = "This repository does not declare your key. Declare this machine's existing key:"
			box.Steps = []readOnlyStep{initStep, commitStep}
		}
	case actorStale:
		box.Steps = []readOnlyStep{{Words: "Choose again in the Acting as list at the top of the page."}}
	case actorManyNames:
		var files []string
		for _, n := range a.names {
			files = append(files, pbwarranty.KeysDir+"/"+n+".pub")
		}
		box.Steps = []readOnlyStep{{Words: "Your key " + a.Fingerprint + " is declared under more than one name. Keep one: remove the other .pub files that hold it (" + strings.Join(files, ", ") + "):", Command: "git rm " + strings.Join(files[1:], " ")}}
	default:
		box.Steps = []readOnlyStep{{Words: printableUnit(a.Problem)}}
	}
	return box
}

// uncommittedPub is the worktree .pub file under .proofbound/keys/ that holds pub but HEAD does not
// have, or "".
func uncommittedPub(ctx context.Context, root string, pub []byte) string {
	if len(pub) == 0 {
		return ""
	}
	want := pbwarranty.PubLine(pub)
	matches, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(pbwarranty.KeysDir), "*.pub"))
	sort.Strings(matches)
	for _, m := range matches {
		raw, err := os.ReadFile(m)
		if err != nil || string(raw) != want {
			continue
		}
		rel := pbwarranty.KeysDir + "/" + filepath.Base(m)
		if strings.TrimSpace(gitOutput(ctx, root, "ls-tree", "--name-only", "HEAD", "--", rel)) == "" {
			return rel
		}
	}
	return ""
}
