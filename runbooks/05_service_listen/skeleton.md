task: service_listen
summary: start a background service and confirm it is listening
oracle: goal
predicate: a listener is present on the requested port
tier: 2
params: port

Start a background service and confirm it listens.  Linux: `ss -ltn`.  Plan 9:
read `/net/tcp/N/status` (`N` discovered by scanning `/net/tcp`).  The *service*
is the same; the way you OBSERVE a socket is not -- base divergence, GOAL
oracle (a listener on the port).
