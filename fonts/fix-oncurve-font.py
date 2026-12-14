#!/usr/bin/env python3
# Fix TrueType fonts whose contours start on an off-curve point.
#
# 9front's libttf (sys/src/libttf/scan.c:371 and :441) asserts the first
# point of every contour is on-curve:
#       assert((p.flags & 1) != 0);
# TrueType only *requires* a start-on-curve point in practice, and several
# Nerd Font builds (e.g. Monofur Nerd Font) violate it.  truetypefs then
# suicides with "assert failed: (p.flags & 1) =0" while rasterizing, which
# takes /n/ttf down and makes openfont() fail with a hungup channel.
#
# This rotates each simple contour so it begins on-curve (shape-preserving
# for a closed contour), and synthesizes the implied wrap midpoint for the
# rare all-off-curve contour.  Point indices move, so the glyph's own hint
# bytecode is dropped; fpgm/prep/cvt and composite glyphs are untouched.
#
# usage: fix-oncurve-font.py in.ttf out.ttf
import sys
from fontTools.ttLib import TTFont
from fontTools.ttLib.tables._g_l_y_f import GlyphCoordinates
from fontTools.ttLib.tables import ttProgram


def emptycode(g):
    p = ttProgram.Program()
    p.fromBytecode(b"")
    g.program = p
    try:
        g.instructions = b""
    except Exception:
        pass


def fix_glyph(g):
    if getattr(g, "isComposite", lambda: False)():
        return 0
    if not hasattr(g, "coordinates"):
        return 0
    coords = list(g.coordinates)
    flags = list(g.flags)
    ends = list(g.endPtsOfContours)
    nch = 0
    start = 0
    for ci in range(len(ends)):
        e = ends[ci]
        on = [i for i in range(start, e + 1) if flags[i] & 1]
        if not on:
            a, b = coords[e], coords[start]
            coords.insert(start, ((a[0] + b[0]) // 2, (a[1] + b[1]) // 2))
            flags.insert(start, 1)
            for k in range(ci, len(ends)):
                ends[k] += 1
            nch += 1
        elif on[0] != start:
            k = on[0] - start
            coords[start:e + 1] = coords[start + k:e + 1] + coords[start:start + k]
            flags[start:e + 1] = flags[start + k:e + 1] + flags[start:start + k]
            nch += 1
        start = ends[ci] + 1
    if nch:
        g.coordinates = GlyphCoordinates(coords)
        g.flags = flags
        g.endPtsOfContours = ends
        emptycode(g)
    return nch


def main():
    src, dst = sys.argv[1], sys.argv[2]
    f = TTFont(src)
    glyf = f["glyf"]
    touched = total = 0
    for name in f.getGlyphOrder():
        n = fix_glyph(glyf[name])
        if n:
            touched += 1
            total += n
    f.save(dst)
    print(f"{dst}: patched {touched} glyphs, rotated {total} contours")


if __name__ == "__main__":
    main()
