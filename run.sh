#!/usr/bin/env bash
set -euo pipefail

export PATH="/home/ninofelino12/go/go/bin:$PATH"

if [ ! -x "./db-gateway" ]; then
  ./build.sh
fi

exec ./db-gateway & sleep 4&& xdg-open http://localhost:8080
