#!/bin/bash
# 08_serve_page -- native Linux binding.
# params: $1=port $2=path $3=file  ; serve $file at /$2, fetch it back
set -eu
port=${1:?port}; path=${2:?path}; file=${3:?file}
d=$(mktemp -d); cp "$file" "$d/$path"
( cd "$d" && python3 -m http.server "$port" >/dev/null 2>&1 ) &
srv=$!; trap 'kill $srv 2>/dev/null' EXIT
sleep 1
curl -fsS "http://127.0.0.1:$port/$path"
