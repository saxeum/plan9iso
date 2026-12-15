# posixrc -- host build and tests for the POSIX->rc translator.
GO   ?= go
RC   ?= /usr/lib/plan9/bin/rc

.PHONY: build test test-diff fmt clean

build:
	$(GO) build -o posixrc ./cmd/posixrc

test:
	$(GO) test ./...

# differential oracle against the host plan9port rc (fast) -- see #26
test-diff:
	RC=$(RC) $(GO) test ./internal/oracle/ -run TestDifferential -v

fmt:
	gofmt -w .

clean:
	rm -f posixrc
