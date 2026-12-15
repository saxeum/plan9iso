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

**Cost:** free on the M4 / 24 GB (see the local section below): MLX LoRA on a
7–8B base, hours per pass.  Rented H100 / hosted LoRA is the fallback if we
outgrow the laptop.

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
augment.  On the M4 / 24 GB a 7–8B QLoRA CPT pass over 14M tokens is
overnight-ish -- free, not the multi-day 8×H100 job the literature assumes.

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

**Why:** it is the only fix available *today*, needs no training, and the
"quote-then-run" loop is the verifier that owns the operator — the model
proposes, the guest disposes.  This is also the honest fallback: it fixes each
turn rather than the weights.

**Ceiling:** per-turn cost and latency; it papers over the prior rather than
removing it.  But it is measurable with the same harness, and it can be the
*data generator* for Options A–C (the verified answers become training pairs).

## With a MacBook Pro M4 / 24 GB (local, free)

Having an Apple-silicon machine to hand changes the calculus: **training and
serving both become local, private and free**, no rented GPUs and no hosted
fine-tune API.  What it does *not* change is the method ranking -- the fixes are
still "behaviour" (SFT) and "prior" (CPT); only the venue moved.

### What fits in 24 GB unified memory

MLX (`mlx-lm`) is the tool: LoRA/QLoRA training and an OpenAI-compatible server,
first-party on Apple silicon and the only serious local *training* path (llama.cpp
is inference-only).  There is no separate VRAM wall -- the whole 24 GB is usable,
and a 4-bit base model is ~3.5x smaller than bf16.

| base (4-bit) | training (LoRA) | inference | verdict on 24 GB |
|---|---|---|---|
| 1.5-3B (Qwen2.5-3B, Llama-3.2-3B) | ~6 GB | ~2-3 GB | comfortable |
| **7-8B (Qwen2.5-Coder-7B, Llama-3.1-8B)** | **~12-14 GB** | ~5 GB | **the sweet spot** |
| 14B (Qwen2.5-Coder-14B) | ~18-20 GB | ~9 GB | fits, but tight -- few % headroom |
| 32B+ | > 24 GB | ~18 GB (infer only) | train: no; infer: maybe, slow |

So: **train a 7-8B base; optionally serve a 14B for comparison.**  Reported:
a 8B 4-bit LoRA job is ~20 min per pass on a 24 GB M4-class machine; a 1.7B job
was ~4 min.

### What this enables

* **Option A (SFT) -- now the obvious first move.**  MLX LoRA on a 7-8B coder
  base, ~1k scorer-filtered pairs, hours not days, $0.  Iterate: change the
  data, retrain, re-run `make regress`, all on the laptop.
* **Option B (CPT) -- now genuinely on the table, and it is the one that moves
  the prior.**  Raw-text LoRA continued-pretraining on the 9front tree is
  supported on MLX (the "pretrain" task; a native MLX path recently landed in the
  Soup trainer).  On 14M tokens a 7-8B QLoRA CPT pass is overnight-ish on 24 GB,
  not multi-day.  This is the durable fix, and it is no longer gated on renting
  an 8xH100 node for a few hundred dollars.
* **Option D (verifier loop) + a local model** -- no API bill for the
  quote/run/check passes; the extra latency is on-device.

### Serving it to orchat

`mlx_lm.server` (or `mlx-openai-server`) exposes an OpenAI-compatible endpoint at
`http://127.0.0.1:8080/v1`, and the fine-tuned adapter can be fused in at serve
time.  orchat currently hardcodes OpenRouter's URL (`endpoint`, orchat.go:53),
so pointing it at a local server is a **one-line change** -- make the base URL an
env override (`ORCHAT_API_BASE`, defaulting to OpenRouter).  That is also
generally useful (any OpenAI-compatible host, incl. OpenRouter Private Endpoints
for options A-C trained elsewhere).  Bundle it with the gofun#3 flags.

### Honest limits

* 24 GB caps you at ~7-8B for training; a 7B model has a *smaller* prior to
  override and *less* general competence than the 400B-class DeepSeek we currently
  call.  The win is domain specialisation; the risk is losing general ability.
  Measure both -- `make regress` for Plan 9, plus a couple of general coding
  prompts to catch regression.
* LoRA capacity to *inject facts* is limited; CPT-then-SFT is the order that
  works.  Pure SFT on the conflict cases may plateau (see the `Override Gap`).
* The M4 is one machine: a full CPT pass ties it up overnight.  Fine for a solo
  project, worth knowing before you start.

### Revised recommendation

1. **Fix orchat's endpoint override + local serving** (small; unblocks everything).
2. **Option D** verifier loop now (ships immediately, generates data).
3. **Option A** -- MLX LoRA SFT on a 7-8B coder base, locally, iterating against
   the regression.  This is now the cheapest experiment we can run, full stop.
4. **Option B** -- MLX continued-pretraining on `mnt/sys`, then re-run A.  The
   durable fix, now affordable on the laptop.
5. Keep the DeepSeek-v4.1-flash path as the quality baseline in the regression,
   so "local 8B + CPT + SFT" is judged against the big model on the same scale.

## Platform / plumbing

* **Training + serving host:** the **MacBook Pro M4 / 24 GB** does both, locally
  and free (see the section above).  The Linux box that runs the guest has no
  GPU (Intel Arc iGPU), so it remains the *guest* and the *eval* side only.
* **orchat -> local model:** needs a one-line endpoint override
  (`ORCHAT_API_BASE`, defaulting to OpenRouter) so it can talk to
  `mlx_lm.server` at `http://127.0.0.1:8080/v1`.  Bundle with gofun#3.
* **If we ever outgrow 24 GB:** hosted LoRA (~$0.48/M tokens trained) or a
  rented H100 + Unsloth; serve via OpenRouter Private Endpoints.  Not needed yet.
* **Eval:** the harness is already there.  Every option is judged by the same
  `make regress` aggregate (red flags and missed idioms), so prompt-fix vs SFT
  vs CPT vs DPO -- and local 8B vs DeepSeek-flash -- are compared on one scale.

## Recommendation

1. **orchat endpoint override** (small; unblocks local models and Private
   Endpoints).  Bundle with gofun#3.
2. **Option D** verifier loop now -- ships immediately, no training, and it is
   the data generator for A-C.
3. **Option A** -- MLX LoRA SFT on a 7-8B base, **locally on the M4**.  Cheapest
   experiment available; retrain + rescore in an afternoon.
4. **Option B** -- MLX continued-pretraining on `mnt/sys`, then re-run A.  The
   durable fix; overnight on the laptop, not a rented cluster.
5. **Option C** as a finisher if SFT leaves a bashy residue.
6. Keep DeepSeek-v4.1-flash as the quality baseline in the regression.

The point of the doc: if we want the model to *know* Plan 9 rather than be
lectured about it each turn, we have to move the weights -- and with a 24 GB
Mac we can now do that on the machine on the desk, for nothing.
