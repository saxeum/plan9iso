# posixrc -- host build and tests for the POSIX->rc translator.
GO   ?= go
RC   ?= /usr/lib/plan9/bin/rc

.PHONY: build build-guest test test-diff test-guest programs e2e integration runbook test-runbook fmt clean

build:
	$(GO) build -o posixrc ./cmd/posixrc

test:
	$(GO) test ./... -count=1

# fast oracle: differential against host plan9port rc (see #26)
test-diff:
	RC=$(RC) $(GO) test ./internal/oracle/ -run TestDifferential -v -count=1

# fast generated corpus: decidable random sequences, host plan9port rc (no VM)
test-genhost:
	RC=$(RC) $(GO) test ./internal/oracle/ -run TestGeneratedDifferential -v -count=1

# authoritative oracle: bash on the host vs rc on the 9front guest (see #26)
# needs tools9/rev9ctl built and the guest channel up; skips cleanly otherwise.
test-guest:
	$(GO) test ./internal/oracle/ -run TestGuestDifferential -v -count=1

# L7 measured corpus (#26): a seeded, DECIDABLE random corpus of valid POSIX
# sequences, differential-tested bash-vs-rc on the *guest*.  Csmith rule: where
# equivalence is undecidable the case is EXCLUDED, never counted as a bug.
# Widen with GENCORPUS_N / GENCORPUS_SEEDS; skips cleanly if the channel is down.
test-gencorpus:
	$(GO) test ./internal/oracle/ -run TestGeneratedGuestDifferential -v -count=1

# standalone generated-corpus run on the guest, with a coverage table
gediff:
	./tests/gediff.sh -n $${GEDIF_N:-60} -seed $${GEDIF_SEED:-1}

# cross-build the plan9/amd64 artifact (what the guest runs)
build-guest:
	GOOS=plan9 GOARCH=amd64 $(GO) build -o posixrc.plan9 ./cmd/posixrc

# complex programs driven *through* the translator, run on the guest (#28):
# multi-command, stateful plans, not single-command corpora.  See programs/README.
programs:
	./tests/run_programs.sh

# the BASE layer (#30): D0 dispatch + the runbook library's structural check
runbook:
	$(GO) build -o runbook ./cmd/runbook
	./runbook check

# runbook tests: D0 exit-4 distinctness, the runner, the oracle selection
test-runbook:
	$(GO) test ./internal/runbook/ -v -count=1

# end-to-end: build, ship to the guest via :8099, run there, compare
e2e:
	./e2e.sh

# the #28 test: the rctranslate ORCHAT_RC boundary works on the guest
integration:
	./integration.sh

fmt:
	gofmt -w .

clean:
	rm -f posixrc posixrc.plan9 hostposixrc rctranslate.plan9
