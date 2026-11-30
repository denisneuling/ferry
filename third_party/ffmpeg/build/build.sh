#!/bin/sh
# Builds video.wasm, ferry's video-thumbnail module (../README.md): dav1d
# without meson, FFmpeg with a configure line that keeps it under the LGPL,
# and thumb.c, the glue, all with the WASI SDK and WebAssembly SIMD.
#
#   WASI_SDK_PATH=/path/to/wasi-sdk-34.0-x86_64-linux ./build.sh
#
# The work (downloads, sources, objects) goes to $WORK, ./work by default;
# video.wasm is written next to this script. Every download is checked
# against its sha256 before it is unpacked.
set -eu

FFMPEG_VERSION=9.1
FFMPEG_URL=https://ffmpeg.org/releases/ffmpeg-$FFMPEG_VERSION.tar.xz
FFMPEG_SHA256=1a4d394ae63d190a526cd052eb4415c156b5c5e2df37efab41a7de0b8fde2433

DAV1D_VERSION=1.5.5
DAV1D_URL=https://code.videolan.org/videolan/dav1d/-/archive/$DAV1D_VERSION/dav1d-$DAV1D_VERSION.tar.gz
DAV1D_SHA256=76ad07ab121d68407b64a6f50f540c90ca0b066d178bdc9adbea14acf4ce25a9

here=$(cd "$(dirname "$0")" && pwd)
: "${WASI_SDK_PATH:?set WASI_SDK_PATH to the WASI SDK 34}"
WORK=${WORK:-$here/work}
JOBS=${JOBS:-$(nproc 2>/dev/null || echo 4)}

SYSROOT=$WASI_SDK_PATH/share/wasi-sysroot
CC="$WASI_SDK_PATH/bin/clang --target=wasm32-wasip1 --sysroot=$SYSROOT"
AR=$WASI_SDK_PATH/bin/llvm-ar
RANLIB=$WASI_SDK_PATH/bin/llvm-ranlib
NM=$WASI_SDK_PATH/bin/llvm-nm
# SIMD for all three parts; the rest of the feature set is the compiler's
# default for wasm32, which wazero supports (WebAssembly 2.0).
CFLAGS="-O3 -msimd128 -DNDEBUG"

mkdir -p "$WORK/dl" "$WORK/prefix/lib/pkgconfig" "$WORK/prefix/include/dav1d"
PREFIX=$WORK/prefix

fetch() { # url sha256 file
	if [ ! -f "$WORK/dl/$3" ]; then
		curl -fsSL -o "$WORK/dl/$3.part" "$1"
		mv "$WORK/dl/$3.part" "$WORK/dl/$3"
	fi
	echo "$2  $WORK/dl/$3" | sha256sum -c -
}

fetch "$FFMPEG_URL" "$FFMPEG_SHA256" "ffmpeg-$FFMPEG_VERSION.tar.xz"
fetch "$DAV1D_URL" "$DAV1D_SHA256" "dav1d-$DAV1D_VERSION.tar.gz"

FFSRC=$WORK/ffmpeg-$FFMPEG_VERSION
D=$WORK/dav1d-$DAV1D_VERSION
rm -rf "$FFSRC" "$D" "$WORK/dav1d-obj" "$WORK/ffmpeg-obj"
tar -xJf "$WORK/dl/ffmpeg-$FFMPEG_VERSION.tar.xz" -C "$WORK"
tar -xzf "$WORK/dl/dav1d-$DAV1D_VERSION.tar.gz" -C "$WORK"

# dav1d: the sources meson would compile for a target without assembly,
# the bit-depth templates once for 8 and once for 16 bits.
O=$WORK/dav1d-obj
mkdir -p "$O"
cp "$here/dav1d-config.h" "$O/config.h"
printf '#define DAV1D_VERSION "%s"\n' "$DAV1D_VERSION" > "$O/vcs_version.h"
DINC="-I$O -I$D -I$D/include/dav1d -I$D/include"
for f in cdf cpu ctx data decode dequant_tables getbits intra_edge itx_1d \
	lf_mask lib log mem msac obu pal picture qm ref refmvs scan tables \
	thread_task warpmv wedge; do
	echo "$CC $CFLAGS -std=c99 -D_GNU_SOURCE $DINC -c $D/src/$f.c -o $O/$f.o"
done > "$O/jobs"
for bd in 8 16; do
	for f in cdef_apply cdef fg_apply filmgrain ipred_prepare ipred itx \
		lf_apply loopfilter looprestoration lr_apply mc recon; do
		echo "$CC $CFLAGS -std=c99 -D_GNU_SOURCE -DBITDEPTH=$bd $DINC -c $D/src/${f}_tmpl.c -o $O/${f}_$bd.o"
	done
done >> "$O/jobs"
xargs -P "$JOBS" -I{} sh -c '{}' < "$O/jobs"
rm -f "$PREFIX/lib/libdav1d.a"
$AR rcs "$PREFIX/lib/libdav1d.a" "$O"/*.o
cp "$D"/include/dav1d/*.h "$PREFIX/include/dav1d/"
cat > "$PREFIX/lib/pkgconfig/dav1d.pc" <<EOF
prefix=$PREFIX
libdir=\${prefix}/lib
includedir=\${prefix}/include
Name: dav1d
Description: AV1 decoder
Version: $DAV1D_VERSION
Libs: -L\${libdir} -ldav1d
Cflags: -I\${includedir}
EOF

# FFmpeg: demuxers, decoders and parsers for the formats a thumbnail is
# made of, and nothing that would make it GPL or nonfree. --disable-asm is
# not given, so that FFmpeg's own WebAssembly SIMD code (simd128) is built;
# there is no assembly for wasm besides it.
FO=$WORK/ffmpeg-obj
mkdir -p "$FO"
cd "$FO"
PKG_CONFIG_LIBDIR=$PREFIX/lib/pkgconfig PKG_CONFIG_PATH= \
"$FFSRC/configure" \
	--cc="$CC" --ar="$AR" --ranlib="$RANLIB" --nm="$NM" \
	--pkg-config=pkg-config --pkg-config-flags=--static \
	--extra-cflags="$CFLAGS" \
	--enable-cross-compile --target-os=none --arch=wasm32 \
	--disable-everything --disable-programs --disable-doc --disable-network \
	--disable-autodetect --disable-iconv --disable-inline-asm \
	--disable-pthreads --disable-debug --disable-runtime-cpudetect \
	--disable-avdevice --disable-avfilter --disable-swresample \
	--enable-static --disable-shared \
	--enable-libdav1d \
	--enable-demuxer=mov,matroska \
	--enable-decoder=h264,hevc,vp8,vp9,libdav1d \
	--enable-parser=h264,hevc,vp8,vp9,av1 \
	--enable-bsf=vp9_superframe_split \
	--enable-swscale --enable-small \
	| tee "$WORK/configure.log"
grep -q '^License: LGPL version 2.1 or later$' "$WORK/configure.log"
grep -q '^#define HAVE_SIMD128 1' config.h
make -j"$JOBS"

# The glue, linked as a WASI reactor: ferry calls _initialize, then thumb.
cd "$here"
$CC $CFLAGS -Wall -Wextra -Werror -mexec-model=reactor \
	-I"$FO" -I"$FFSRC" \
	-Wl,--export=thumb -Wl,--export=out_ptr -Wl,--export=out_len \
	-Wl,--export=out_w -Wl,--export=out_h \
	-Wl,--wrap=malloc -Wl,--wrap=calloc -Wl,--wrap=realloc \
	-Wl,--wrap=posix_memalign \
	-Wl,--strip-all \
	-o video.wasm thumb.c \
	"$FO/libavformat/libavformat.a" "$FO/libavcodec/libavcodec.a" \
	"$FO/libswscale/libswscale.a" "$FO/libavutil/libavutil.a" \
	"$PREFIX/lib/libdav1d.a" -lm -lwasi-emulated-process-clocks
sha256sum video.wasm
