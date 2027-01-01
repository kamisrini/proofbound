# Proofbound — Demo Hub (Release 1)

[Docs home](../../README.md) · [Earlier releases](../r3/README.md#history-earlier-releases) · This page describes Release 1, not the current release.

<details>
<summary>On this page</summary>

- [0. One-time setup](#0-one-time-setup)
- [1. Build the Proofbound binary](#1-build-the-proofbound-binary)
- [2. Create a sample app with some history](#2-create-a-sample-app-with-some-history)
- [3. Record a decision and the commit that implements it](#3-record-a-decision-and-the-commit-that-implements-it)
- [4. Record the history into Proofbound](#4-record-the-history-into-proofbound)
- [5. Read the trust record](#5-read-the-trust-record)
- [6. See that the record is deterministic (this is the point)](#6-see-that-the-record-is-deterministic-this-is-the-point)
- [A note on the PostgreSQL log noise](#a-note-on-the-postgresql-log-noise)
- [Cleaning up](#cleaning-up)

</details>

**The single starting point for trying Proofbound.** Everyone does the one-time setup below
(sections 0–1), then picks a path:

| I want to… | Do this | Time |
|---|---|---|
| **See everything Release 1 does** on a ready-made sample app *(recommended first look)* | Setup §0–1, then `bash <repo>/docs/releases/r1/seed-demo-app.sh` — seeds a demo app showing the full trust surface, and leaves it there to explore. Add `--tour` for a narrated [walkthrough](FULL-TOUR.md). | ~1 min |
| **Get the fast taste**, typing a few commands myself | Setup §0–1, then continue *this page* (§2–6) | ~5 min |
| **Learn the concepts** step by step | Setup §0–1, then the [User Guide](USER-GUIDE.md) | ~20 min |
| Know the scope & caveats of the release | [Release Notes](RELEASE-NOTES.md) | — |

This page (§2–6) is the 5-minute taste: it builds a tiny sample app, records its history, and reads
back a durable **trust record** — proof IDs bound to exact commits, and a decision bound to the
commit that implements it. No prior Proofbound knowledge required.

---

## 0. One-time setup

### 0a. Use a WSL (Linux) terminal — not Windows cmd/PowerShell
Proofbound's commands are Linux/bash, and its embedded database needs a real Linux filesystem.

- Open **Ubuntu** / **WSL** from the Start menu (or type `wsl` in a cmd window). Your prompt should
  end in `$` and show a Linux path — **not** `C:\…>` or `D:\…>` (that's Windows cmd, where these
  commands fail with *"'export' is not recognized"*).
- Work from your **Linux home**, not a Windows drive: run `cd ~` first. Do **not** run from
  `/mnt/c/…` or `/mnt/d/…` — the embedded database often fails on Windows-mounted drives. (A `D:\`
  folder is fine for *keeping* a copy; just don't *run* from it.)

### 0b. Put `~/bin` on your PATH (so the built binary is found)
Run once in WSL (from anywhere):

```bash
export PATH="$HOME/bin:$PATH"                         # this session
echo 'export PATH="$HOME/bin:$PATH"' >> ~/.bashrc     # make it permanent for new terminals
```

### 0c. Prerequisites
- Git and Go 1.26+ installed in WSL (`go version` should print 1.26 or newer).
- Outbound internet on first run (downloads the embedded PostgreSQL once) **or** your own
  PostgreSQL (see the note at the end).

## 1. Build the Proofbound binary

You build **once** from the Proofbound source. If you already have the repo, build from wherever it
is — you do **not** need to re-clone. Once built, the binary lives on your PATH and **runs from any
directory**; nothing below cares about your current folder.

```bash
# If you don't have the source yet:
cd ~ && git clone <this-repo-url> proofbound     # or copy your repo to a Linux path (not /mnt/d)

# Build (adjust the path to wherever your proofbound repo is):
cd ~/proofbound/kernel                            # e.g. ~/projects/proofbound/kernel
CGO_ENABLED=0 go build -o "$HOME/bin/proofbound" ./cmd/proofbound
which proofbound                                  # should print /home/<you>/bin/proofbound
```

**After sections 0–1 you're set up, and `proofbound` works from any directory.** To see *everything*
now — on a ready-made sample app — run the seeder (point the path at your repo):

```bash
bash ~/projects/proofbound/docs/releases/r1/seed-demo-app.sh            # concise; leaves an app to explore
bash ~/projects/proofbound/docs/releases/r1/seed-demo-app.sh --tour     # narrated walkthrough
```

It builds its **own** throwaway sample app (default `~/proofbound-demo-app`) and records the full
trust surface into it — so it works on any computer and doesn't touch your other projects. Pass a
directory to choose where: `seed-demo-app.sh ~/my-demo`.

Or continue below for the hands-on 5-minute taste on an app you build yourself.

## 2. Create a sample app with some history

```bash
mkdir /tmp/greeter && cd /tmp/greeter
git init -q
git config user.email "dev@example.com" && git config user.name "Sample Dev"

# IMPORTANT: keep Proofbound's local database out of your repo
printf '.proofbound/\n' > .gitignore

cat > go.mod <<'EOF'
module example.com/greeter

go 1.21
EOF

cat > main.go <<'EOF'
package main

import "fmt"

// Greet returns a greeting for name.
func Greet(name string) string { return "Hello, " + name + "!" }

func main() { fmt.Println(Greet("world")) }
EOF
git add -A && git commit -q -m "feat: greeter prints a greeting"

cat > main_test.go <<'EOF'
package main

import "testing"

func TestGreet(t *testing.T) {
	if got := Greet("Ada"); got != "Hello, Ada!" {
		t.Fatalf("got %q", got)
	}
}
EOF
git add -A && git commit -q -m "test: cover Greet"
```

## 3. Record a decision and the commit that implements it

```bash
mkdir -p docs/decisions
cat > docs/decisions/VD-greeting-style-7a1b2c.md <<'EOF'
# VD-greeting-style-7a1b2c — Greeting uses "Hi" not "Hello"

Status: accepted
Date: 2026-11-12

We shorten the greeting from "Hello, X!" to "Hi, X!" for a friendlier tone.
EOF

sed -i 's/"Hello, "/"Hi, "/'   main.go
sed -i 's/Hello, Ada/Hi, Ada/' main_test.go

git add -A && git commit -q -m "feat: adopt friendly greeting

Implements the decision recorded in VD-greeting-style-7a1b2c."
```

A commit "cites a decision" when its message mentions a `VD-*.md` file that exists under
`docs/decisions/` at that commit. Proofbound picks that up automatically.

## 4. Record the history into Proofbound

Run this **from inside the sample repo**. `DATABASE_URL` is unset, so Proofbound uses its
embedded dev database (first run downloads PostgreSQL into `./.proofbound`).

```bash
proofbound sync git
```

Expected (last line; PostgreSQL log lines above it are normal in dev-mode):

```
listed=3 appended=3 existing=3   # appended=3 on first run; existing=3 if you re-run it
```

## 5. Read the trust record

```bash
proofbound report week
```

Expected (the meaningful block):

```
week 2026-11-05 to 2026-11-12
commits count=3
- 5c8aba35…  feat: greeter prints a greeting   files=3 decisions=                       proof=01M78X6Y1F1V4R59AKN5XQDAGM
- 818744e3…  test: cover Greet                 files=1 decisions=                       proof=01M78X6Y278HFEXFMY21Z4V4A7
- ec34d1cd…  feat: adopt friendly greeting     files=3 decisions=VD-greeting-style-7a1b2c proof=01M78X6Y2SM5F9P5GMDKK5JDFK
checks count=0
sessions count=0
reviews count=0
red_verdict_chains count=0
```

**What you just proved:**

- Each commit now has a permanent **proof ID** (`proof=01M78…`) bound to its exact SHA.
- The third commit shows `decisions=VD-greeting-style-7a1b2c` — the *why* (the decision) is
  bound to the exact commit that implements it. That link survives in the ledger forever, even
  if the commit message is later rewritten or the file moves.

## 6. See that the record is deterministic (this is the point)

```bash
proofbound sync git     # re-run: listed=3 appended=0 existing=3  (idempotent)
proofbound rebuild      # rebuild all projections from the raw ledger
proofbound report week  # identical proof IDs — the record is reproducible, not a snapshot
```

---

## A note on the PostgreSQL log noise

**Fixed after Release 1:** current builds send the embedded server's output to `.proofbound/db.log`, so
Proofbound's output is clean. What follows applies to Release 1 binaries.

In embedded dev-mode, PostgreSQL prints startup/shutdown lines to stdout around Proofbound's
output. To see only Proofbound's lines:

```bash
proofbound report week | grep -E '^(week|commits|- |checks|sessions|reviews|red_)'
```

Or point Proofbound at your own database, which removes the noise entirely:

```bash
export DATABASE_URL='postgres://user:pass@host:5432/dbname?sslmode=disable'
```

## Cleaning up

```bash
rm -rf /tmp/greeter
```

---

*Next: the [User Guide](USER-GUIDE.md) explains every concept and shows how to run Proofbound on
your real project in a corporate setting. To see **everything Release 1 does** on a sample project —
the intent chain, review verdicts, red-verdict chains, and deterministic rebuild — run the
[Full Value Tour](FULL-TOUR.md) (`bash docs/releases/r1/full-tour.sh`).*
