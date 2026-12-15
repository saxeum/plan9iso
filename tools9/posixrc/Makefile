# posixrc -- host build and tests for the POSIX->rc translator.
GO   ?= go
RC   ?= /usr/lib/plan9/bin/rc

.PHONY: build build-guest test test-diff test-guest programs e2e integration fmt clean

build:
	$(GO) build -o posixrc ./cmd/posixrc

test:
	$(GO) test ./... -count=1

# fast oracle: differential against host plan9port rc (see #26)
test-diff:
	RC=$(RC) $(GO) test ./internal/oracle/ -run TestDifferential -v -count=1

# authoritative oracle: bash on the host vs rc on the 9front guest (see #26)
# needs tools9/rev9ctl built and the guest channel up; skips cleanly otherwise.
test-guest:
	$(GO) test ./internal/oracle/ -run TestGuestDifferential -v -count=1

# cross-build the plan9/amd64 artifact (what the guest runs)
build-guest:
	GOOS=plan9 GOARCH=amd64 $(GO) build -o posixrc.plan9 ./cmd/posixrc

# complex programs driven *through* the translator, run on the guest (#28):
# multi-command, stateful plans, not single-command corpora.  See programs/README.
programs:
	./tests/run_programs.sh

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
