# tools9 -- drive a 9front guest from the host.
#
#   make help          list targets
#   make tools         build the host-side binaries (rev9host, rev9ctl, send9, ...)
#   make rev9          cross-build the guest-side rev9 for 9front/amd64
#   make gofun         fetch the pinned orchat source from saxeum/gofun
#   make sync-gofun    pull guest changes into saxeum/gofun, bump GOFUN_REV
#   make bootstrap     start host servers + fetch/run rev9 in the guest
#   make sh C='ls /'   run a command in the guest via the rev9 channel
#   make 9p-up         export the guest's namespace and mount it (plan9port)
#   make 9p-down       unmount it
#   make ab            run the A/B harness (tools vs no-tools)
#   make regress       score Plan 9 correctness vs the committed baseline
#   make clean         remove host binaries
#
# Host binaries are built for the local GOOS/GOARCH; guest binaries for
# plan9/amd64.  The HTTP server on :8099 serves SRVROOT (default ../fonts),
# which is how the guest fetches rev9 over QEMU slirp's 10.0.2.2.

GO        ?= go
SRVROOT   ?= $(abspath $(CURDIR)/../fonts)
SRVPORT   ?= 8099
BIN       := rev9host rev9ctl send9 serial9d serial9 n9p
GUESTBIN  := rev9

.PHONY: help tools guest gofun sync-gofun check-gofun-sync clean bootstrap sh 9p-up 9p-down mount umount ab regress regress-case regress-update-baseline regress-selftest qemu

help:
	@echo 'tools9 -- drive a 9front guest from the host.'
	@echo '  make tools            build host binaries (rev9host rev9ctl send9 serial9d serial9 n9p)'
	@echo '  make rev9             cross-build guest rev9 for 9front/amd64 into SRVROOT'
	@echo '  make gofun            fetch pinned orchat source (GOFUN_REV) into SRVROOT'
	@echo '  make sync-gofun       pull guest orchat changes into saxeum/gofun, bump GOFUN_REV'
	@echo '  make check-gofun-sync fail if the served copy / guest / pin disagree'
	@echo '  make bootstrap        start host servers + fetch/run rev9 in the guest'
	@echo '  make sh C="ls /"      run one command in the guest via the rev9 channel'
	@echo '  make 9p-up [D=/] [M=] [P=] [U=]   export+mount the guest namespace (plan9port)'
	@echo '  make 9p-down [M=]     unmount it'
	@echo '  make ab               run the A/B harness (tools vs -noexec, see ab.sh)'
	@echo '  make regress          score Plan 9 correctness vs regress/baseline.json'
	@echo '  make regress-case C=x run one case, verbose'
	@echo '  make regress-update-baseline   rewrite the baseline (reviewed)'
	@echo '  make regress-selftest    fixture-test the scorer (no guest)'
	@echo '  make qemu             launch the VM (run-9front.sh)'
	@echo '  make clean            remove host binaries'

# --- build ---

tools: $(BIN)

rev9host: rev9host.go ; $(GO) build -o $@ $<
rev9ctl:  rev9ctl.go  ; $(GO) build -o $@ $<
send9:    send9.go    ; $(GO) build -o $@ $<
serial9d: serial9d.go ; $(GO) build -o $@ $<
serial9:  serial9.go  ; $(GO) build -o $@ $<
n9p:      n9p.go      ; $(GO) build -o $@ $<

# The guest-side server, cross-compiled for 9front/amd64.  Built into
# SRVROOT so the guest can `hget` it from 10.0.2.2:$(SRVPORT).
rev9: rev9.go
	GOOS=plan9 GOARCH=amd64 $(GO) build -o $@ $<
	cp $@ $(SRVROOT)/$@

# Fetch the pinned orchat source from saxeum/gofun (no vendoring).  See GOFUN_REV.
gofun:
	SRVROOT=$(SRVROOT) GOFUN_REV_FILE=$(abspath $(CURDIR)/../GOFUN_REV) ./fetch-gofun.sh

# Pull orchat changes made in the guest into saxeum/gofun, push them, bump
# GOFUN_REV and refresh the served copy.  See tools9/sync-gofun.sh.
sync-gofun:
	SRVROOT=$(SRVROOT) GOFUN_REV_FILE=$(abspath $(CURDIR)/../GOFUN_REV) ./sync-gofun.sh

# Guard: the pinned revision, the served copy and the guest build must agree.
check-gofun-sync:
	SRVROOT=$(SRVROOT) GOFUN_REV_FILE=$(abspath $(CURDIR)/../GOFUN_REV) ./check-gofun-sync.sh

guest: rev9

clean:
	rm -f $(BIN)
	@echo "(guest binaries ($(GUESTBIN)) left in place)"

# --- run ---

# Bring the whole channel up from a booted guest.  See bootstrap.sh.
bootstrap: $(BIN) rev9 gofun
	SRVROOT=$(SRVROOT) SRVPORT=$(SRVPORT) ./bootstrap.sh

# `make sh C='ls /'` -- one command in the guest.
sh: rev9ctl
	@test -n "$(C)" || { echo "usage: make sh C='rc command'"; exit 2; }
	./rev9ctl '$(C)'

# --- 9P filesystem mount (plan9port) ---
# `make 9p-up D=/` mounts the guest's / from $HOME/9front-mnt.
# Writes need a writable export dir and the exportfs user; see README.
D ?=
9p-up mount: 9mount.sh 9umount.sh
	DIR='$(D)' ./9mount.sh $(if $(P),-p $(P)) $(if $(M),-m $(M)) $(if $(U),-u $(U))

9p-down umount:
	./9umount.sh $(if $(M),-m $(M))

# --- A/B evaluation harness (tools vs -noexec) ---
ab: rev9ctl
	./ab.sh

# --- VM ---
# --- regress ---
# Score orchat's Plan 9 correctness against the committed baseline.  Needs a
# booted guest with the rev9 channel up; see the README regression section.
regress: rev9ctl
	./regress.sh

regress-case: rev9ctl
	@test -n "$(C)" || { echo "usage: make regress-case C='case-name'"; exit 2; }
	./regress.sh -c '$(C)'

# Rewrite the committed baseline.  Explicit and reviewed: only run this when
# you have looked at the scoreboard and agree it is the new truth.
regress-update-baseline: rev9ctl
	./regress.sh -u

# Fixture test for the scorer; needs no guest.
regress-selftest:
	./regress/selftest.sh

qemu:
	./run-9front.sh
