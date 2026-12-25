#!/bin/sh
set -eu
BASE=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)
GAME="$BASE/../Linux/saltwars-linux-amd64"
if [ ! -f "$GAME" ]; then
  printf '%s\n' 'Не найден Linux/saltwars-linux-amd64. Распакуйте весь архив игры.' >&2
  exit 1
fi
if [ ! -x "$GAME" ]; then
  chmod u+x -- "$GAME" || {
    printf '%s\n' 'Нет права запуска. Распакуйте архив в свою папку с правом записи и запуска.' >&2
    exit 1
  }
fi
cd -- "$BASE"
exec "$GAME" --hardware-report
