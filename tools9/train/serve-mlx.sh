#!/bin/sh
# serve-mlx.sh -- serve an MLX model on the Mac and expose it to the guest.
#
# Topology:
#
#   guest (9front, in QEMU on the Linux box)  --"10.0.2.2:PORT"-->  Linux box
#      |  ssh -L PORT:127.0.0.1:MPORT mac  (a tunnel opened here)
#      v
#   Mac: mlx_lm.server --model <base> [--adapter-path <ft>]  on MPORT
#
# Run this ON THE LINUX BOX.  It starts the server on the Mac over ssh, opens
# the tunnel, and prints the ORCHAT_API_BASE the guest should use.
#
#   ./serve-mlx.sh                       # base model
#   ./serve-mlx.sh --adapter ~/plan9-train/runs/sft   # a fine-tuned adapter
#
# Env: MAC (ssh host, default "mac"), MODEL, MPORT (Mac-side, 8080),
#      LPORT (Linux-side, 8080).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
mac=${MAC:-mac}
model=${MODEL:-mlx-community/Qwen2.5-Coder-7B-Instruct-4bit}
mport=${MPORT:-8081}
lport=${LPORT:-8081}
adapter=""
venv=${VENV:-'$HOME/plan9-train/.venv'}

while [ $# -gt 0 ]; do
	case $1 in
	--adapter) adapter=$2; shift 2 ;;
	--model) model=$2; shift 2 ;;
	*) echo "usage: $0 [--model M] [--adapter DIR]" >&2; exit 2 ;;
	esac
done

echo "== starting mlx_lm.server on $mac (model=$model, port=$mport) =="
# Kill any previous server on the Mac, then start detached; log on the Mac.
ssh "$mac" "pkill -f 'mlx_lm.server' 2>/dev/null; sleep 1; \
	. $venv/bin/activate; \
	nohup mlx_lm.server --model '$model' --port $mport ${adapter:+--adapter-path '$adapter'} \
	> ~/plan9-train/server.log 2>&1 & echo started pid \$!"

echo "== waiting for the server to become healthy =="
i=0
until ssh "$mac" "curl -s -o /dev/null http://127.0.0.1:$mport/v1/models"; do
	i=$((i+1))
	[ "$i" -gt 60 ] && { echo "server did not come up; see ~/plan9-train/server.log on $mac" >&2; ssh "$mac" 'tail -20 ~/plan9-train/server.log' >&2; exit 1; }
	sleep 2
done
echo "   up."

echo "== opening ssh tunnel 127.0.0.1:$lport -> $mac:$mport =="
pkill -f "ssh -N -L $lport:127.0.0.1:$mport $mac" 2>/dev/null || true
ssh -N -f -L "$lport:127.0.0.1:$mport" "$mac"

echo "== ready =="
echo "   from the guest:  export ORCHAT_API_BASE=http://10.0.2.2:$lport/v1/chat/completions"
echo "   from this host:  export ORCHAT_API_BASE=http://127.0.0.1:$lport/v1/chat/completions"
echo "   model id to pass: $model"
