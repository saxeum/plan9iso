# posixrc -- host build and tests for the POSIX->rc translator.
GO   ?= go
RC   ?= /usr/lib/plan9/bin/rc

.PHONY: build test test-diff test-guest fmt clean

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

fmt:
	gofmt -w .

clean:
	rm -f posixrc
