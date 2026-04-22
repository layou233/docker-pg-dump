#!/bin/bash
set -e

/usr/local/bin/pg-dump-server &

exec /usr/local/bin/docker-entrypoint.sh "$@"
