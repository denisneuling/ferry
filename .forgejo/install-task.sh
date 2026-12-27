#!/bin/sh
# Installs go-task at the version Taskfile.yml pins, for the jobs that run
# tasks. A release binary rather than go install: a job without Go needs it
# too, and the download is seconds.
set -eu
version=$(sed -n 's/^  TASK_VERSION: //p' Taskfile.yml)
[ -n "$version" ] || { echo "TASK_VERSION not found in Taskfile.yml" >&2; exit 1; }
case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) echo "no task release for $(uname -m)" >&2; exit 1 ;;
esac
dir="$HOME/.local/bin"
mkdir -p "$dir"
curl -sSfL "https://github.com/go-task/task/releases/download/$version/task_linux_$arch.tar.gz" | tar xz -C "$dir" task
echo "$dir" >> "$GITHUB_PATH"
"$dir/task" --version
