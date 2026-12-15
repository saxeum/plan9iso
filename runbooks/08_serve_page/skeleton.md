task: serve_page
summary: publish a file over the network and fetch it back
oracle: goal
predicate: a fetch of the served path returns the file's bytes
tier: 3
params: port, path

Publish a file over the network and fetch it back.  Linux: a one-liner HTTP
server.  Plan 9: an `rc` listener over `/net/tcp`, or a fileserver.  Minimally
meta-similar: GOAL oracle (a fetch returns the file's bytes).
