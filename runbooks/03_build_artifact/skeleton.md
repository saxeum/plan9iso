task: build_artifact
summary: build a Go program and run it
oracle: goal
predicate: the built program runs on the target and prints the expected string
tier: 1
params: srcdir, out

Build a Go program and run it.  `go build` exists on both -- but the
orchestration (mkdir, redirects, running the result) is OS-shaped.  The GOAL
oracle: the binary runs and prints the expected string (rule 3).
