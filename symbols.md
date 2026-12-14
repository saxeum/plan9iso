# Symbols in the Plan 9 / 9front source

Plan 9 is UTF-8 throughout: text is a byte stream, but every character is a
32-bit `Rune`, and the runtime, the compiler, `fmt`, the fonts and the
device layer all handle runes above ASCII natively. That property is used in
several deliberate places — not as decoration, but to get a **sentinel** that
cannot collide with ordinary text: a non-ASCII glyph is unlikely to appear in
user input or in a data stream, is easy to spot by eye, and round-trips
through `Rune` code without escaping.

This note catalogues those uses. The 9front tree it was written against lives
under `mnt/` in this repo (extracted from the ISO); all paths below are
relative to `mnt/`, i.e. `/sys/src/...` on a running Plan 9 system.

---

## 1. `⑨` — patch separator in the git tools

U+2468 CIRCLED DIGIT NINE.

The 9front `git` suite exports and imports commit patches as plain text and
needs a separator that a patch can never contain. It chose `⑨`.

| file | use |
|------|-----|
| `sys/src/cmd/git/export` | emits `--` then `⑨` between each exported patch |
| `sys/src/cmd/git/hist`   | same, when replaying history |
| `sys/src/cmd/git/import` | splits its input on a line that is exactly `⑨` |
| `rc/bin/history`         | pipeline wrapper: prints `--`, `⑨`, blank between diffs |
| `sys/man/1/git`          | documents the convention |

`git/export` (around line 76):

```rc
		echo '-- '
		echo '⑨'
	} >$patchfile
```

`git/import` recognises it as a state transition (around line 77):

```rc
	state=="footers" && /^⑨$/{
		state="headers"
		next
	}
```

The man page states it plainly:

> If multiple patches are generated, they are separated with a `⑨` character.
> … each patch must be separated with a `⑨` character.

Why this glyph: it is short, printed the same width as a letter in the
fixed-width fonts, and because it is non-ASCII it cannot be produced by any
ordinary patch line. The parser can therefore match on `^⑨$` and be sure it
is looking at a delimiter and not at source.

> Note: emit it as a *whole line*. `git/import` anchors the match (`^…$`),
> and `vdiff` (below) treats the line as a record on its own.

## 2. `⑨` — end-of-patch record in `vdiff`

`sys/src/cmd/vdiff.c` re-implements diff viewing for `git/export` output. It
classifies each input line and uses `⑨` as the end-of-patch terminator so it
can strip the `--`/blank padding that `git/export` inserts:

```c
int
linetype(char *text)
{
	int type;

	type = Lnone;
	if(utfncmp(text, "⑨", 1) == 0)
		type = Lterm;
	...
```

`Lterm` is a negative sentinel (`Lterm = -1`) distinct from the ordinary
column count, and on seeing it `vdiff` decrements the line count to drop the
`--` and the following blank line before starting the next patch:

```c
		case Lterm:
			gotterm = 1;
			/* remove '--' and extra newline */
			b->nlines--;
```

`utfncmp(text, "⑨", 1)` compares one rune, so it matches the glyph regardless
of what follows it on the line.

---

## 3. Device letters — one rune naming each kernel device

The kernel's `devtab` gives every device a single `Rune` `dc` (device
character), which `devattach` splices into the file name:

```c
	/* sys/src/9/port/dev.c */
	snprint(buf, n, "#%C%s", tc, spec);
```

so `L'¤'` becomes the `#¤` device directory, `L'æ'` becomes `#æ`, and so on.
When the ASCII letters ran out — or just to make the letter memorable —
devices took Greek letters and typographic signs:

| rune | device   | file |
|-----|----------|------|
| `¤` U+00A4 | cap (capability) | `sys/src/9/port/devcap.c` |
| `¶` U+00B6 | swap             | `sys/src/9/port/devswap.c` |
| `æ` U+00E6 | aoe              | `sys/src/9/port/devaoe.c` |
| `Δ` U+0394 | dtracy           | `sys/src/9/port/devdtracy.c` |
| `Φ` U+03A6 | mii (ethernet PHY) | `sys/src/9/port/devmii.c` |
| `σ` U+03C3 | shr (shared memory) | `sys/src/9/port/devshr.c` |
| `λ` U+03BB | loopback         | `sys/src/9/port/devloopback.c` |
| `Λ` U+039B | video (kernel LML) | `sys/src/9/pc/devlml.c` |

`¤` is read as "currency/cap", `¶` as the pilcrow that marks a break (swap
in/out), `Δ` for dtracy's delta, `Φ` for the PHY, `λ` for loopback — the
choice is mnemonic although the device is still just a unique rune.

The same table's `.name` string stays ASCII (`"cap"`, `"swap"`, …), so the
rune is the *identifier* and the name is documentation.

## 4. `π` — a `fmt` verb

`sys/src/cmd/atazz/main.c` installs a non-ASCII `fmt` verb:

```c
#pragma	varargck	type	"π"	char**
fmtinstall(L'π', πfmt);
```

`πfmt` is a custom printer for the ATA/azimuth utility; the author used `π`
as the verb letter because it reads as "print" and is not already taken by a
standard verb. `fmtinstall` accepts any rune, so a verb does not have to be
an ASCII letter.

## 5. Mail flag glyphs — `upas`

`sys/src/cmd/upas/Mail/mbox.c` renders the message list with single-character
flags so each column stays aligned:

```c
	flag = "★";                            /* unread      */
	if(m->flags & Fseen)	flag = " ";
	if(m->flags & Fresp)	flag = "←";    /* replied     */
	if(m->flags & Fdel)	flag = "∉";    /* deleted     */
	if(m->flags & Ftodel)	flag = "∉";    /* marked      */
```

| glyph | U+ | meaning |
|-------|----|---------|
| `★` | U+2605 | unread |
| `←` | U+2190 | replied |
| `∉` | U+2209 | deleted / marked for deletion |

The `∉` ("not an element of") is chosen to read as *removed*. `Mail` also
searches for the glyph with a regular expression when finding the next unread
message:

```c
	fprint(mbox.addr, "/^[0-9]+\\/ *\t★.*");
```

Because the flag is a full rune, it survives `Mail`'s own line-oriented
protocol without escaping.

## 6. Substituting runes in text and font translation tables

Several tools rewrite one rune for another when transliterating text. This is
where most of the symbol inventory in the tree lives.

**`aux/olefs.c`** — an OLE/Word file system sanitises entry names by
replacing characters that are illegal in a file name. A space becomes the
*open box*, U+2423, so that a space in a title is visible in `ls` without
being mistaken for the name separator:

```c
	for(i=0; rbuf[i]; i++)
		if(rbuf[i] == L' ')
			rbuf[i] = L'␣';            /* OPEN BOX U+2423 */
		else if(rbuf[i] <= 0x20 || rbuf[i] == L'/' ...)
			rbuf[i] = ':';
```

**`cmd/ms2html.c`** — renders old `ms` macros/entities to HTML Unicode:

```c
	{ "*",			L'•', },   /* bullet       */
	{ "&#164;",		L'□', },   /* white square */
	{ "&#186;",		L'◊', },   /* diamond      */
	{ "(tm)",		L'™', },
```

**`cmd/dict/*`** — the dictionary readers map legacy 8-bit font positions to
runes. These tables are the richest single source of symbols in the tree,
because the original dictionaries used a symbol font:

- `oed.c` — named-entity → rune (`spade ♠`, `square □`, `btril ◀`,
  `btrir ▶`, `index ☞`, `implies ⇒`, …).
- `robert.c` — a 256-entry `intab` for the French *Robert* dictionary,
  mapping raw bytes to card suits, faces, arrows and music signs:
  `L'☺' L'☻' L'♥' L'♦' L'♣' L'♠' L'⇨' L'⇦' …`.
- `ahd.c` — small table for the *American Heritage* dictionary.

**`cmd/abaco` and `cmd/acme`** — editor text manipulation defines
delimiter pairs for matching braces, and includes the guillemets:

```c
	static Rune left1[]  = { L'{', L'[', L'(', L'<', L'«', 0 };
	static Rune right1[] = { L'}', L']', L')', L'>', L'»', 0 };
```

so double-clicking behaves inside `«…»` as it does inside `{…}`.

**`cmd/abaco/urls.c`** uses a rune purely as an initial value that cannot
be a real trailing character:

```c
	tailr = L'☺';	/* silence compiler */
```

(any non-zero rune would do; a smiley is unmistakable if it ever prints).

**`cmd/vnc/ksym2utf.h`** — a large X11 keysym → UTF-8 table; the geometric
shapes, dingbats and arrows in it are just data (`■ □ ▪ ▫ ▴ ▵ ▶ ▷ ◀ ✓ ★ ☆ …`).

---

## Why it works (and the caveats)

- **UTF-8 everywhere.** A `Rune` literal like `L'⑨'` compiles and prints
  verbatim; `%C` in `fmt` emits the rune; the fixed-width fonts have glyphs
  for these code points, so columns line up.
- **Collision-free sentinels.** A separator that cannot appear in the payload
  lets a parser be simple and exact (`^⑨$`). This is the same trick as using
  a control character, but printable and visible in a listing.
- **Not always portable.** Differences between Plan 9 and 9front, and between
  builds, mean a glyph used as a sentinel is fixed by the *tool that defines
  it*, not by the system. `⑨` is meaningful only to `git/export`↔`git/import`
  and `vdiff`; do not reuse it as a separator elsewhere. Likewise `#¤` is the
  cap device only because `devcap.c` says so.
- **Watch the encoding.** The separator is matched as a *whole line*
  (`^⑨$`). If you pipe patch text through a tool that rewrites line endings or
  quotes non-ASCII, the tool breaks — the whole point is that the glyph
  arrives byte-for-byte.

## Quick reference

| symbol | U+ | name | used by | meaning |
|--------|----|------|---------|---------|
| `⑨` | 2468 | CIRCLED DIGIT NINE | `git/export`, `git/hist`, `git/import`, `vdiff`, `rc/bin/history` | patch separator / end-of-patch |
| `¤` | 00A4 | CURRENCY SIGN | `devcap.c` | `#¤` cap device |
| `¶` | 00B6 | PILCROW SIGN | `devswap.c` | `#¶` swap device |
| `æ` | 00E6 | LATIN SMALL LETTER AE | `devaoe.c` | `#æ` aoe device |
| `Δ` | 0394 | GREEK CAPITAL DELTA | `devdtracy.c` | `#Δ` dtracy device |
| `Φ` | 03A6 | GREEK CAPITAL PHI | `devmii.c` | `#Φ` mii device |
| `σ` | 03C3 | GREEK SMALL SIGMA | `devshr.c` | `#σ` shr device |
| `λ` | 03BB | GREEK SMALL LAMDA | `devloopback.c` | `#λ` loopback device |
| `Λ` | 039B | GREEK CAPITAL LAMDA | `devlml.c` | `#Λ` video device |
| `π` | 03C0 | GREEK SMALL PI | `atazz/main.c` | custom `fmt` verb |
| `★` | 2605 | BLACK STAR | `upas/Mail/mbox.c` | message unread |
| `←` | 2190 | LEFTWARDS ARROW | `upas/Mail/mbox.c` | message replied |
| `∉` | 2209 | NOT AN ELEMENT OF | `upas/Mail/mbox.c` | message deleted |
| `␣` | 2423 | OPEN BOX | `aux/olefs.c` | space in a file name |
| `«` `»` | 00AB / 00BB | GUILLEMETS | `acme/text.c`, `abaco/{text,page}.c` | delimiter pair |
| `☺` | 263A | WHITE SMILING FACE | `abaco/urls.c` | non-zero rune placeholder |
