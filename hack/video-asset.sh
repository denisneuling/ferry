#!/bin/sh
# The video module ferry embeds, as release assets (third_party/ffmpeg/README.md):
#
#   hack/video-asset.sh DIR     writes DIR/ferry-video.wasm and DIR/ferry-video-LICENSES.md
#   hack/video-asset.sh notes   prints the release notes' section about it
set -eu
# DIR is resolved before the cd below: it is relative to where this was run.
case "$1" in
notes) ;;
*) out=$(cd "$1" && pwd) ;;
esac
cd "$(dirname "$0")/../third_party/ffmpeg"
sha=$(gunzip -c video.wasm.gz | sha256sum | cut -c1-64)
if [ "$1" = notes ]; then
	cat <<NOTES

### The video module

\`ferry-video.wasm\` (sha256 \`$sha\`) is FFmpeg and dav1d, under the GNU LGPL 2.1 or later and the BSD 2-Clause licence, with ferry's glue, compiled to WebAssembly; ferry embeds it for thumbnails of films. \`ferry-video-LICENSES.md\` has the licence texts, the sources and the recipe, and how to run ferry with a module of your own (\`FERRY_VIDEO_WASM\`).
NOTES
	exit 0
fi
gunzip -c video.wasm.gz > "$out/ferry-video.wasm"
{
	cat README.md
	for f in COPYING* LICENSE*; do
		[ -f "$f" ] || continue
		printf '\n---\n\n## %s\n\n```\n' "$f"
		cat "$f"
		printf '```\n'
	done
	# The C library and compiler runtime the WASI SDK linked in:
	# third_party/wasi-sdk/README.md.
	printf '\n---\n\n'
	cat ../wasi-sdk/README.md
	for f in ../wasi-sdk/LICENSE* ../wasi-sdk/COPYRIGHT*; do
		printf '\n---\n\n## %s\n\n```\n' "$(basename "$f")"
		cat "$f"
		printf '```\n'
	done
} > "$out/ferry-video-LICENSES.md"
