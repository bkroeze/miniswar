#!/bin/sh
set -eu

mkdir -p /storage
chown -R miniswar:miniswar /storage

exec runuser -u miniswar -- "$@"
