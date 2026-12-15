#!/bin/bash
# 05_service_listen -- native Linux binding.
# params: $1=port   exit 0 iff a listener is present on the port
set -eu
port=${1:?port}
ss -ltn | awk -v p=":$port" 'NR>1 && $4 ~ p"$" {found=1} END{exit !found}'
