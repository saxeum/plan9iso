# Related work — the IR/offload architecture, and what is (and is not) new

Research notes for epic **#23**.  Written because the pipeline we build is not,
on inspection, unique to POSIX→rc; it is an *instance* of a pattern that is
being rediscovered independently across several fields in 2024–2026.  This
records the prior art, so we can claim the *characterization* and not the
*technique* — and so we know which parts of our framing are already old news.

## The pattern we are an instance of

    L  --(model)-->  IR  --(deterministic back-end)-->  T
                       ^                                |
                       +---------(oracle)---------------+

- the **model is a compiler front-end** for an arbitrary source language `L`;
- the **IR is a dense, executable language** the model is fluent in;
- a **deterministic back-end** maps the IR to the target `T` (or refuses);
- an **oracle** decides correctness, and is the only adjudicator.

Our instance: `L = POSIX/bash thinking`, `IR = bash`, `T = rc`, back-end = `D`
(`posixrc`), oracle = the goal/differential check on the guest.

## Prior art, by facet

### The pivot / high-resource intermediate — established (in MT)

- **PLUG: Leveraging Pivot Language in Cross-Lingual Instruction Tuning**
  (ACL 2024) — route a low-resource language through a **high-resource pivot**
  (English).  Same mechanism, natural-language domain.
- **Can Linguistically Related Languages Guide LLM Translation in
  Low-Resource Settings?** (arXiv 2603.16660) — pivot-language inference.

**Conclusion:** "dense language as the intermediate" is a *known* pattern; we
re-derived it for code.

### "Compilation paradigm" for LLM agents — named, in production

- **Compiled AI: Deterministic Code Generation for LLM-Based Workflow
  Automation** (arXiv 2604.05150, Apr 2026) — has Related Work sections titled
  **"2.1 The Compilation Paradigm"** and **"2.2 The Reliability Crisis in LLM
  Agents"**; constrains generation to narrow functions in validated templates,
  trading "runtime flexibility for predictability, auditability."

### Human-auditable deterministic intermediary — a cottage industry

- **Determinant — a human-auditable deterministic layer between LLMs and code**
  (HF Forums, 2026) — "contain the uncertainty inside a smaller, more
  human-auditable boundary."
- **A minimalist DSL to enforce deterministic code generation (IPL)**
  (HF Forums, Aug 2026) — a reduced grammar as "a deterministic bridge between
  human intent and executable code"; the LLM "acts purely as a reliable
  transpilation engine."
- **Safe(r) Deterministic AI Code Generation Through DSL Partitioning** —
  design a minimal DSL (3–5 ops covering 80%) and have the AI generate it.

**Conclusion:** the front-end/IR split is being reinvented repeatedly, in
informal and commercial settings, under different names.

### Offload-don't-compute, and verifier-separates-search — established

- **Learning to Coordinate Symbolic Tools: LLM Agents for Verified Sum-of-Squares
  Certificates** (arXiv 2608.00326) — two findings that are our **base/fiber**
  split, stated almost verbatim:
  - section **"Verification separates search from proof"**;
  - section **"Exact execution does not remove coordination errors"** — *"A
    backend can execute a requested operation perfectly while the agent chooses
    an unhelpful operation, argument, grouping, or stopping point."*  Measured:
    **44.73%** failure *with* exact tools.
- **ProofSketch** (arXiv 2510.24811), **VerMCTS**, **HybridProver** (EMNLP 2026)
  — model proposes, an exact symbolic verifier (SMT/Coq/sympy) decides; the
  point is *exactness*, not fluency.

**Conclusion:** "the model must never compute; route to an exact engine" is
established.  The SOS paper independently found our fiber/base distinction — the
strongest prior art for the *base* half of our story.

### LLM *competence* in compiler IRs — a different question

- **Can Large Language Models Understand Intermediate Representations in
  Compilers?** (arXiv 2502.06854) — about whether LLMs *parse* IR; not about
  using IR as a target carrier.
- **LLM Translation of Compiler Intermediate Representation** (arXiv 2605.08247)
  — the translation sub-case.

## What is *not* found (candidate contributions)

The mechanism is everywhere; the following framing appears **absent**:

1. **The IR *catalogue* as the unit of design.**  Not "use a DSL" / "use one
   verifier," but: *which dense, executable IR does this problem embed into?* —
   bash, SQL, Python, LLVM, a CAS, DAG-IRs — as interchangeable carriers chosen
   per problem.  Existing work is single-target (one DSL, one pivot, one
   verifier).
2. **Effect-space overlap as the selection criterion, with universality as the
   hazard.**  An IR's reach = its **effect overlap** with the target.  Because
   both systems are universal, the model can *approximate* effects the IR cannot
   express — producing **silent corruption** that looks like success.  Recall
   the concrete case: `bind -a /usr/glenda /usr` → `mount --bind …` (valid rc,
   wrong on 9front).  The SOS paper gets the *base* half; nobody seems to get
   the *overlap/trap* framing.
3. **"Model as front-end for arbitrary `L`."**  Design the *source language*, not
   the model, so `L`'s density stops mattering.  Density is one way to get the
   front-end leg; **structural simplicity** (the trivial "calculator" `L`) is
   the other.
4. **The return channel as perception, not translation.**  `translator out`
   (bash→rc, verified), `oracle back` reported in **goal coordinates** — not a
   symmetric reverse translator.  See #31.

## Honest verdict

- **The architecture is not novel.**  "Constrain generation to a deterministic
  IR, verify, offload exactness" is being independently reinvented across MT,
  code-gen, DSLs, and math agents, repeatedly.  **Cite it; do not claim it.**
- **The framing is the contribution.**  Not "use a DSL," but "**the LLM is a
  front-end to a catalogue of dense IRs, selected by effect-space overlap, with
  universality as the silent-corruption hazard**."  A *characterization*, not a
  technique — same shape as the CEGIS note (`deterministic-boundary-class*`).
- **The strongest prior art agrees with our hardest distinction.**  The SOS
  paper's *"exact execution does not remove coordination errors"* is our
  base/fiber split, independently found, with a number.  That should make us
  trust the frame and phrase the contribution as *characterization*.

## Aside: rc is a DSL, which is the point

It is tempting — and correct — to read `rc`/Plan 9 as a **DSL** rather than a
peer OS.  `rc` has a ~90-line yacc grammar (`syn.y`); Plan 9's service
interfaces are file-shaped APIs; and by every measure (GitHub presence, codebase
size, token frequency) it is a **low-resource language**.  Linux/Plan 9 read as
"two OSes" (a peer relation); under this architecture they read as **IR → DSL**
(an asymmetric one).  That swap — `OS↔OS` to `IR→DSL` — is the whole reframe, and
it is why the pipeline generalizes: `T` is *any* low-resource DSL with an oracle.
