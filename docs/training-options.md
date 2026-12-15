# Training options for a Plan 9-fluent orchat

Research notes, December 2026.  Written after the regression harness showed that
**prompting does not reliably move the model off its Linux/bash prior** (see
"Evidence" below).  This surveys what it would take to change the *operator*
rather than the context.

## Evidence this starts from

The regression (`tools9/regress/`) scores a short bounded orchat turn per case.
On the current default model (DeepSeek-v4.1-flash, via OpenRouter) the model:

* wrote `2>&1` **in the answer** while explaining rc redirection;
* reached for `head`, `curl`, `sed -i` and other bashisms in commands;
* answered `>[2=1]` correctly *some* of the time and not others.

The man page is in the loop (`man 1 rc | sed -n ...`) and the model often quotes
it correctly, then still answers with the prior for the parts it did not quote.
That is the documented failure mode, not an attention bug:

> **The Override Gap** (arXiv 2604.23750) names it: when a document *contradicts*
> pretraining knowledge, in-context internalisation "collapses" — accuracy falls
> to ~46% on the deepest conflicts.  The prior and the context are combined
> (a magnitude contest), and the prior wins.  Context is *evidence*, not
> *instruction*.

A 2026 survey of adaptation methods converges on the same line: "fine-tuning
does not reliably add factual knowledge" (RAG-vs-fine-tune decision guides), and
on knowledge *updates* where a conflicting prior exists, success is ~19% — worse
than for genuinely new facts (~37%).  That is exactly our case: every rc idiom we
want (`>[2=1]`, `/env`, no `head`) is a *conflict*, not new knowledge.

So the ranking of fixes by how they touch the operator:

| Approach | What it changes | Beats a conflicting prior? |
|---|---|---|
| Few-shot examples in the prompt | effective evidence weight | partially |
| Explicit prior negation ("unlike Unix, ...") | effective evidence weight | partially |
| Forced quote-then-answer | attention/grounding | catches some |
| **Verifier in the loop** (run it, read it back) | the operator's competence | yes, per turn |
| **Continued pretraining** on the corpus | the prior itself | yes |
| **Supervised fine-tune / DPO** on curated pairs | the prior / behaviour | yes, if enough |
| Bigger context / more temperature | nothing useful | no |

The prompt can be improved (see issue #5/#6) but the *reliable* fixes are the
operator ones.  This doc is about those.

## The corpus we already have

`mnt/sys` — the full 9front source tree, already extracted locally:

    667   man pages (all sections)
    67    rc scripts
    5056  C source files
    ~57 MB of text  (~14M tokens)  across .c .h .rc .go .man .ms .b

Plus we can generate data from:
* the live guest: real command → real output pairs from `man`, `whatis`, `ps`,
  `sed`, `hget`, etc. (the same channel the regression uses);
* the regression cases themselves (instruction → gold answer), once curated.

14M tokens is small for continued pretraining (the sources talk about 1–200B),
but it is *plenty* for SFT-on-curated-pairs, which is the method that trades
least compute for the most behaviour change on a narrow domain.

## Option A — Supervised fine-tune (SFT) on curated instruction pairs

**What:** 500–2000 (`instruction` → correct Plan 9 answer) pairs, format-matched
to orchat's prompt, train LoRA on a small open base.

**Why first:** cheapest, fastest to iterate, and it is the *behaviour* knob —
"answer in Plan 9, never emit bashisms" is behaviour, not facts.  ~1k curated
pairs is repeatedly cited as beating 100k scraped ones.

**Data:** generate candidates with a strong teacher (Claude/GPT-class) *with the
man page in context*, then **filter every pair through the regression scorer** —
a pair only ships if it scores clean (no red flags, all must_use present).  This
is the key trick: the harness we just built is the data filter *and* the eval.

**Recipe:** Qwen3 7–14B (the de-facto fine-tune base), LoRA rank 16–32, 1–3
epochs (beyond 3 you memorise), lr ~1–2e-4, pack to ~4k ctx.

**Cost:** LoRA on a 7–14B base is *tens of dollars* on a rented H100 for a few
hours; Unsloth fits it on a single consumer GPU (we have none locally, so rent).

**Ceiling:** SFT changes style/behaviour strongly; it adds *specific facts*
weakly.  Expect a big drop in red flags and a smaller lift in `must_use`.

## Option B — Continued pretraining (CPT) on the corpus, then SFT

**What:** next-token prediction on the ~14M-token 9front tree (man pages +
`sys/src` + rc), then the Option A SFT on top.

**Why:** this is the only method that shifts the *prior* itself.  Man pages are
literally the text that encodes "`kill` prints commands".  Teaching the base
model to predict 9front text raises the prior weight of the correct answer so
that a little in-context evidence is enough.

**Cost/scale:** 14M tokens is small; repeat with epochs (watch val loss) or
augment.  Multi-day on an 8×H100 node, or ~a day on rented 1–2 GPUs for a
7–14B QLoRA CPT run.  Hundreds of dollars, not tens of thousands.

**Ceiling:** highest of the training options — it is the "durable fix".  Risk is
catastrophic forgetting of general instruction-following, mitigated by mixing in
a slice of general instruct data (~5–10%).

## Option C — Preference tuning (DPO) after SFT

**What:** (prompt, chosen, rejected) triples where *rejected* is the
prior-consistent bashy answer and *chosen* is the correct Plan 9 answer.

**Why:** directly targets the failure.  DPO is the loss that says "prefer the
rc idiom over the bashism", which is a preference, not a fact — the right tool.

**Data:** trivially generated — for each pair, the rejected side is the model's
current (wrong) output on the same prompt.  We already capture those every
regression run.  ~2–5k pairs; measure by win-rate on a held-out set.

**Recipe:** beta ~0.1 (raise to 0.2–0.3 if it over-refuses or drifts), after
SFT, 1 epoch.

## Option D — Stay with prompting + a verifier in the loop

**What:** no training.  Make orchat, for every runtime claim, quote the man page
line *and* run the command and show the output before answering; add a second
pass that re-checks the answer against the quoted text.

**Why:** it is the only fix available *today*, needs no GPU, and the
"quote-then-run" loop is the verifier that owns the operator — the model
proposes, the guest disposes.  This is also the honest fallback: it fixes each
turn rather than the weights.

**Ceiling:** per-turn cost and latency; it papers over the prior rather than
removing it.  But it is measurable with the same harness, and it can be the
*data generator* for Options A–C (the verified answers become training pairs).

## Platform / plumbing

* **Training host:** we have no local GPU (Intel Arc iGPU, 30 GB RAM).  Rent —
  Together/Fireworks/Predibase hosted LoRA is ~$0.48/M tokens trained (Qwen3.5
  9B ≈ $6 a run); or rent a single H100 (~$2–4/hr) and run Unsloth.
* **Serving the result:** OpenRouter **Private Endpoints** route a fine-tuned /
  dedicated deployment through the same API, so orchat needs *zero* changes —
  just `OPENROUTER_MODEL=<our-endpoint>`, and the regression scores it the same
  way.
* **Eval:** the harness is already there.  Every option above is judged by the
  same `make regress` aggregate (red flags and missed idioms), so we can compare
  prompt-fix vs SFT vs CPT vs DPO on one scale.

## Recommendation

1. **Now:** Option D (verifier loop) + the prompt work (#5/#6).  No GPU, ships
   immediately, and it doubles as the data generator.
2. **Next:** Option A (SFT on ~1k scorer-filtered pairs).  Days and tens of
   dollars; the single best behaviour-per-dollar step, and it slots behind
   OpenRouter Private Endpoints with no orchat change.
3. **If A plateaus on the conflict cases:** Option B (CPT on the 9front tree)
   then re-run A.  This is the durable fix — it moves the prior.
4. **Option C** as a cheap finisher if SFT leaves a bashy residue.

The point of the doc: if we want the model to *know* Plan 9 rather than be
lectured about it each turn, we have to move the weights.  We can afford to.
