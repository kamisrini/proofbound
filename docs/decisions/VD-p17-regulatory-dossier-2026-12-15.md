# VD-p17-regulatory-dossier-2026-12-15: P17 is the regulatory dossier (one signed folder per range that lists every CRA and AI Act documentation point, with the evidence Proofbound has and what the team must supply itself; never a statement that a requirement is met)

**Status:** Accepted
**Date:** 2026-12-15

**Context:** The "regulatory evidence pack" is next in the 2028–2030 queue
(`VD-p10-precedent-ledger-2026-12-08`). Vision-2028 names a regulatory-economic pincer: machine-verifiable
delivery provenance becomes mandatory in 2027–2028. The dates, read from the Official Journal texts on
2026-12-15:

| Law | Applies from | Asks for |
|---|---|---|
| Cyber Resilience Act, Regulation (EU) 2024/2847 | 11 December 2027 (Art. 71(2)); reporting under Art. 14 since 11 September 2026 | technical documentation with the points of Annex VII (Art. 31), kept at least 10 years or the support period, whichever is longer (Art. 13(13)) |
| AI Act, Regulation (EU) 2024/1689 as amended by Regulation (EU) 2026/1744 | high-risk systems: 2 December 2027 (Annex III), 2 August 2028 (Annex I) (Art. 113) | technical documentation with the points of Annex IV (Art. 11), a quality management system (Art. 17), kept 10 years (Art. 18) |

What exists:
- the framework map (CLI-INV-65) names criteria per control, and covers the AI Act but not the CRA;
- the Audit room exports an **evidence pack** (CLI-INV-90): a zip of raw records for an auditor;
- `warranty bundle` writes signed warranties for a buyer.

None of them starts from the question a manufacturer has to answer: "here is the list the law gives me;
which points do I have evidence for, and which are still mine to write?"

**Decision:** The owner said "go with all 4 above one after other" (2026-12-15), the fourth being this
item. Its shape is the agent's recommendation, recorded here for the owner to amend:

1. **Start from the law's list, not from Proofbound's.** Every point of CRA Annex VII and of AI Act
   Annex IV and Art. 17(1) appears exactly once. Beside it: the controls that give evidence toward it,
   with their state in this range, or a plain "Proofbound has no evidence for this". Every point also
   says what the team must supply. Most points are the team's, and the dossier says so.
2. **Evidence toward, never met.** No output says complies, compliant, satisfied or met. The dossier is
   input to the manufacturer's technical documentation, not that documentation.
3. **One signed folder that outlives the tool's opinion.** It holds the audit transcript, the range's
   warranties and a signed manifest. `dossier verify` needs only the folder and a clone, because the
   documentation has to be kept for ten years.
4. **The name is "dossier".** "Evidence pack" is taken by the Audit room's zip.
5. **The map keeps its one home.** The CRA joins `frameworkMap` as a fifth framework, and the
   dossier reads the table rather than keeping a second mapping (Law 2).

Rejected:
- **A readiness score or percentage.** It reads as compliance, and most points are not Proofbound's.
- **Templates for the missing points** (risk assessment, declaration of conformity, SBOM). Other tools
  make these, and a generated risk assessment is worse than none.
- **Art. 14 incident notifications.** Production truth (P11) records outcomes. Deciding that one is a
  reportable incident and telling an authority is a person's legal act.
- **Extending the Audit room's zip.** It is unsigned working material for one audit; this is a signed
  artifact to be kept.

**Consequences:** A team that already uses Proofbound gets the development-process part of its technical
documentation as a by-product. The accepted costs:
- **The texts change.** Each law's name and dates carry an as-of date, and a person must re-read the
  law when it is amended; nothing checks this automatically.
- **The mapping is the maintainer's reading**, not legal advice, and every dossier says so.

**Revisit when:** either law is amended, the Commission publishes the AI Act's simplified
documentation form (Art. 11(1)), CRA harmonised standards name evidence formats, or a lawyer or
auditor rejects a mapping.
