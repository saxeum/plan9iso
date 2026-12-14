# Nerd Fonts for 9front (truetypefs)

9front's `truetypefs` serves TrueType fonts as native Plan 9 subfonts on
`/n/ttf`, so `sam`, `acme` and `rio` can use them via `$font`:

    font=/n/ttf/MonofurNerdFontMono-Regular-fixed.ttf.16/font sam hello.c

## The off-curve-contour bug

Stock Nerd Font releases (Monofur, Iosevka, FiraCode, CaskaydiaCove) start
some glyph contours on an *off-curve* point.  9front's `libttf` asserts that
every contour starts on-curve:

    sys/src/libttf/scan.c:371   assert((p.flags & 1) != 0);   /* also :441 */

When `truetypefs` rasterizes a subfont range containing such a glyph it
suicides with `assert failed: (p.flags & 1) =0`, taking `/n/ttf` down; the
client then sees `openfont: i/o on hungup channel`.

`fix-oncurve-font.py` rotates each simple contour so it begins on-curve
(shape-preserving for a closed contour) and drops that glyph's own hint
bytecode (point indices move).  `fpgm`/`prep`/`cvt ` and composite glyphs
are untouched.  Output: `<name>-fixed.ttf`, verified to have zero
off-curve-start contours.

    python3 fix-oncurve-font.py MonofurNerdFontMono-Regular.ttf \
                               MonofurNerdFontMono-Regular-fixed.ttf

Verify with `fontTools` (off-curve-start count must be 0), or on the host
by rendering.

## Antialiasing

`truetypefs` rasterizes 1-bit with no antialiasing (a deliberate design
choice), so fonts look chunky.  `ttfs/` + `build-ttffs.rc` build `ttffs`,
a drop-in replacement that uses `stb_truetype` to serve `k8` grayscale
subfonts at `/n/ttf` with the same `<file>.<size>/font` naming.  It does no
hinting, so use >=16pt.  The fix-oncurve patch is irrelevant to ttfs (stb
tolerates the stock fonts), but the patched fonts work fine with it too.

## Making it the default (all rc sessions)

Windows get an `RFNAMEG` *copy of rio's* name space (`rio(1)`, `fork(2)`),
and rio runs windows with `rc -i`, which does **not** re-read
`$home/lib/profile`.  So `/n/ttf` shows up in a new window only if it is
already mounted in **rio's** name space before rio forks the window.  Hence
the server must start (and the mount happen) ahead of `rio` in the login
profile.

`profile-font-setup.rc` (run once in the guest) does this: it ensures `ttfs`
is installed on `$path` (`$home/bin/$cputype`, which the profile binds onto
`/bin`), then idempotently splices a block before `rio -i riostart` that
starts `ttfs`, mounts `/n/ttf`, and sets `$font`.  New logins -- and every
window -- then come up with the antialiased font, no per-window commands.

    hget http://10.0.2.2:8099/profile-font-setup.rc | rc

As an alternative, `rio` itself accepts `-f font` (see `rio(1)`), but the
profile block is what makes plain `sam`/`acme`/`rc` sessions inherit it.

## Files

- `*-fixed.ttf`  — patched fonts, served to the guest
- `fix-oncurve-font.py` — the rotation patch (needs `fonttools`)
- `profile-font-setup.rc` — run in the guest: install ttfs on $path and make
  the antialiased font the default for all rc sessions (splices the profile)
- `setup-fonts.rc` — run in the guest: fetch the fixed fonts and start `truetypefs`
- `build-ttffs.rc`, `ttfs/` — alternative antialiased fs using `stb_truetype`
  (stb is robust against this class of font, but plain `truetypefs` is fine
  once the font is patched)
