# Promises: what a change claims

[Docs home](README.md) · [FAQ](faq.md)

A **promise** is one thing a spec says the software must do: an id and one statement, such as
`FR-001: The system MUST export reports as CSV.` Proofbound warrants promises. Your spec tool is
where they come from; it does not decide what a piece of work claims.

The decision behind this page:
[VD-promise-unit-of-claim-68jqbw](decisions/VD-promise-unit-of-claim-68jqbw.md).

## Where promises come from

| Spec tool | A promise is | Its id |
|---|---|---|
| [Spec Kit](https://github.com/github/spec-kit) | each `FR-`, `SC-` or `NFR-` line in `specs/<feature>/spec.md` | `FR-001` (Proofbound writes it `O-FR-001`) |
| [OpenSpec](https://github.com/Fission-AI/OpenSpec) | each requirement in a change's delta specs | from the section and name, for example `O-ADD-CSV-EXPORT` (shown by `proofbound report intent sdd:<change>`) |

Requirements in Jira or another tracker? Your agent reads the ticket and drafts them, and you agree with
`proofbound promise --from <ticket>`: [Promises from a ticket your agent reads](releases/p21/README.md). Newer than v0.3.2.

For the ticket's exact words, `proofbound ticket import` and `ticket confirm` write either of these from a Jira Cloud
story, one promise for each acceptance criterion: `FR-001`, `FR-002` for Spec Kit, and requirements named
`SHOP-123 promise 1`, `SHOP-123 promise 2` for OpenSpec. A promise keeps its number when the ticket is imported
again. Newer than v0.3.2: [Promises from Jira](releases/p18/README.md).

No spec tool? `proofbound promise "<sentence>"` writes either format from a sentence, and asks what the agent must
not touch. Newer than v0.3.2: [A promise in plain words](releases/p20/README.md).

### How Proofbound reads a Spec Kit promise

A promise line is a top-level bullet whose bold part is the id:

```markdown
- **FR-001**: The system MUST export reports as CSV.
- **FR-020 (R1)**: Perfume, size and concentration MUST match exactly.
- **SC-001:** An export of 10k rows completes in under 2 seconds.
- **FR-002**: A buyer MUST be able to create a bid with a max price
  in integer minor units.
```

- A label goes inside the bold, in brackets (`**FR-020 (R1)**`); it is kept in the statement as `(R1) …`.
- A promise can wrap: every following indented line belongs to it.
- A line that looks like a promise but isn't one of these shapes (`**FR-1a**`, a lower-case `fr-001`,
  an indented bullet) is never skipped silently: `proofbound task start` refuses and names its line
  number, and the spec counts as unreadable until it is fixed.

## Claim the promises a piece of work delivers

A change normally claims its whole spec: `proofbound task start <change>`, and its review judges every
promise. When the work delivers only some of them, for example one user story of a larger spec, claim
just those:

```bash
proofbound task start 001-shop --promises FR-001,FR-002 --as us1
```

```text
wrote specs/001-shop/promises/us1.txt (2 promises): commit it before the code, for example `git add specs/001-shop/promises/us1.txt && git commit -m "promises: us1"`
task sdd:001-shop--us1: commits that change code now end with `Intent: sdd:001-shop--us1`; `proofbound task stop` when done
```

- The list is a file in the spec's folder, `promises/<slice>.txt`, one id per line. Commit it before
  the code, as you commit the spec: it is what the work promises, on record first. (The Audit room's
  control C7 flags a slice whose list arrived in the same commit as its code.)
- `--` is reserved for slices: a spec folder or change named with `--` is refused.
- The claim is `sdd:<change>--<slice>`. Its review decides whether the code keeps the listed promises
  only, and the check says "2 of 2 obligations verified SATISFIED" when they are kept. The review
  still asks, for every promise in the spec, whether it is clear enough to check (`VERIFIABLE`): that
  is about the spec, not this work.
- The slice uses the spec's `scope.paths` area, if it has one.
- Start an existing slice again with `proofbound task start 001-shop--us1`.
- This works the same for OpenSpec: the file goes in `openspec/changes/<change>/promises/`.

## See what's open

`proofbound ui` → **Promises** shows each spec's promises. On the spec's own row, a promise a slice's
review decided shows that state, with "(slice us1)" next to the reviewer; a promise no review has
decided yet shows **NOT CLAIMED**. That row is the spec's coverage: what is proven, by which piece of
work, and what is still open.

Related: [Your first warranty](releases/mvp/QUICKSTART.md#claim-part-of-a-spec-promise-slices),
[FAQ](faq.md#can-a-pull-request-deliver-only-part-of-a-spec).
