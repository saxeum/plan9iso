# plan9iso — 9front (Plan 9) in a QEMU VM, driven from Linux

Build, boot and *use* a [9front](https://9front.org/) virtual machine from an
Arch/Linux host, then drive it from the host: run `rc` commands, browse its
filesystem over 9P, and serve windows fonts — without fighting the serial
console for the console device.

This repo is three loosely-coupled pieces, each with its own README:

| directory | what it is |
|---|---|
| **(root)** | `Makefile` — download the 9front ISO, build a serial installer, create the disk, install, run |
| **`tools9/`** | the host⇄guest development channel: `rev9` command channel, 9P file mount, serial bridge, A/B harness → [`tools9/README.md`](tools9/README.md) |
| **`fonts/`** | Nerd Fonts served to 9front's `truetypefs`/`ttffs` → [`fonts/README.md`](fonts/README.md) |

## Quick start

    # 1. fetch media, make the disk
    make download decompress disk        # ISO -> iso/, qcow2 -> vm/
    make serial-iso                      # add console=0 so the installer is text

    # 2. install (boots ISO + disk, graphical)
    make install

    # 3. run the installed system
    make run                             # GTK display
    make run-serial                      # console on stdio

Everything lives under this directory; nothing outside is touched.  The QEMU
disk and ISO are large and regenerable, so they are **not** committed (see
`.gitignore`).

## Getting work *into* the guest

QEMU's user-mode (slirp) networking lets the guest reach the host at
`10.0.2.2` but not the reverse.  `tools9/` exploits that in both directions:

- **`rev9`** — a small server that runs *in the guest*, dials out to the host
  and executes `rc` commands for it.  Fast, binary-safe, never touches
  `/dev/cons`.  Drive it with `make sh C='ls /'`.
- **9P mount** — add a QEMU `hostfwd`, run `exportfs` in the guest, and mount
  its namespace on the host with plan9port (`make 9p-up`).  Browse and edit
  guest files with ordinary Linux tools; `n9p` is a dependency-free 9P client
  for scripts.
- **serial console** — kept for the initial bootstrap only.  Once `rio` starts
  it owns `/dev/cons` and rebinds it to the focused window, so serial output
  and input land in whatever window is on top.  Not a stable channel.

See [`tools9/README.md`](tools9/README.md) for the full picture, the
`Makefile` targets, and the inherited-pipe gotcha that bit us twice.

## Fonts

Stock Nerd Font releases start some glyph contours on an *off-curve* point,
which trips an `assert` in 9front's `libttf` and takes `truetypefs` down.
`fonts/fix-oncurve-font.py` repairs the fonts; `fonts/ttfs/` is an alternative
antialiased server built on `stb_truetype`.  See
[`fonts/README.md`](fonts/README.md).

## orchat (the coding agent)

`orchat` — the Plan 9/9front coding agent, with its `run_rc` and `edit` tools —
lives in its own repo, [`saxeum/gofun`](https://github.com/saxeum/gofun)
(`orchat.go`).  plan9iso does **not** vendor it.  `GOFUN_REV` pins the exact
revision this repo builds and tests against, and `make gofun` (in `tools9/`,
also run by `bootstrap`) fetches that revision's `orchat.go` into `fonts/` so
`:8099` can serve it to the guest.  Bump `GOFUN_REV` to move to a new verified
revision, and record the same sha as `gofun: saxeum/gofun@<sha>` in the PR body
(see issue #4).

## Requirements

- `qemu-system-x86_64`, `qemu-img`, `xorriso`, `curl`
- `go` (to build `tools9/`'s host and guest binaries)
- `plan9port` (`9pfuse`) for the host-side 9P mount — optional
- `fonttools` (Python) to regenerate the patched fonts — optional

## License

MIT — see [`LICENSE`](LICENSE).  `fonts/ttfs/` vendors `stb_truetype.h` and its
own license.
