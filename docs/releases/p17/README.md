# The regulatory dossier (P17)

[Docs home](../../README.md) · [All features](../r3/README.md#3-what-you-can-do)

Two EU laws will ask makers of software for technical documentation, kept for about ten years. Part of
it is about how the software was developed and checked. When agents write the code, that part is hard to
reconstruct later. Proofbound already records it, change by change. The dossier arranges that record
under the laws' own lists, signs it, and names every point you must write yourself.

| Law | Whom it concerns | Applies from |
|---|---|---|
| Cyber Resilience Act, Regulation (EU) 2024/2847 | makers of products with digital elements sold in the EU | 11 December 2027 |
| AI Act, Regulation (EU) 2024/1689, as amended | providers of a **high-risk AI system** only | 2 December 2027 (Annex III), 2 August 2028 (Annex I, Section A) |

Using a coding agent does not make your software a high-risk AI system.

**It does not say that any legal requirement is met.** It is not legal advice and not the technical
documentation itself. It is input to it. Which check belongs to which point is the maintainer's reading
of the laws on 2026-12-15; have your own adviser check it.

## Try it

If `proofbound dossier` is an unknown command, your Proofbound is older than this feature. The demo below
builds its own copy from this repository, so it needs Go and not a release.

```bash
bash docs/releases/p17/demo-dossier.sh
```

The demo works in `$HOME/projects/p17-dossier-demo` and ends with `DEMO PASSED`. For an OpenSpec
repository, put `PROOFBOUND_DEMO_KIT=openspec` in front.

## Build one

You need a repository set up with `proofbound init`, and a base commit that already holds your key
(`proofbound keys init`, then commit the `.pub` file). A release tag is a natural base.

```bash
proofbound dossier build v1.4.0
```

```text
dossier /home/you/shop/dossier (da785fad2236..73b246f021f3), signed by shop-owner key=36c4e5376f5a46a7
  9 of 49 points of the law have evidence from Proofbound in this range; the rest are listed for the maker to supply
  1 of 1 claims verified, 1 exception(s) open
  read /home/you/shop/dossier/DOSSIER.md; check it with `proofbound dossier verify /home/you/shop/dossier --repo <clone>`
  It does not say that any legal requirement is met.
proofbound: dossier: written, but 0 claim(s) are not verified and 1 exception(s) are open
```

- `--for cra` or `--for ai-act` keeps one law. `-o <dir>` names another folder.
- Exit **0**: everything verified and no open exception. **3**: written, with something open. **1**:
  nothing written, and the message says why.
- **Who signs:** a person whose key was declared before the range began, and who reviewed none of its
  changes. If two of you review each other's work, declare one more key that is used only for issuing.

Read `DOSSIER.md` first. It lists the points Proofbound has evidence toward, then every point it has
nothing for, then every check with its answer, then the open exceptions. A code change that nobody
specified is in there as an exception. Its commit cannot be left out, because `verify` compares the list
with git; calling it an exception is the signer's statement.

## Check one

Anyone with a clone of the repository can check a dossier, with no account and no database:

```bash
proofbound dossier verify ./dossier --repo ./clone --trust-key <the signer's key fingerprint>
```

```text
INTACT: signed by shop-owner key=36c4e5376f5a46a7 at 2026-12-15T13:19:38Z
  range da785fad2236..73b246f021f3, 4 commit(s), 1 of 1 claims verified
  Checked: the signature, the files, the list of commits, every warranty, and for each verified claim who reviewed it, that no review rejects it, and its spec owner's acceptance where the repository requires one.
  Not checked: everything else in the folder, above all the answers to the checks, the exceptions and the points' states, which are shop-owner's signed statement.
  It does not say that any legal requirement is met.
```

`INVALID: <what>` means it was changed, or says something the repository does not bear out. Use a full
clone of the branch you trust; a shallow one answers `NOT CHECKED`. Another version of Proofbound than the
one that built the dossier also says that it did not check the page and the list of points. The dossier's head must be in that
branch's history, so build it on your main branch: a squash or rebase leaves the dossier of a feature
branch behind.

## What it cannot tell you

- Whether your product is in scope of either law, or whether its documentation is enough.
- Anything about the points it lists as yours: the risk assessment, the software bill of materials, the
  vulnerability process, the declaration of conformity and the rest.
- That the signer told the truth in the parts listed as not checked.

## Reference

The contract is [p17-regulatory-dossier-spec.md](../../plans/p17-regulatory-dossier-spec.md)
(CLI-INV-204..209 in [the CLI spec](../../../kernel/internal/cli/SPEC.md)). The decision is
`VD-p17-regulatory-dossier-2026-12-15`.
