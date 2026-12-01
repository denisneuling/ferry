# FFmpeg and dav1d, as WebAssembly

ferry makes thumbnails of videos with FFmpeg and dav1d, compiled together
with a small glue of its own (`build/thumb.c`) to one WebAssembly module,
`video.wasm.gz`, which ferry embeds and runs in wazero — without a file
system, with a fixed memory limit, a new instance for every video
(internal/preview). The module never holds the video: it reads the parts
it needs through two functions ferry gives it.

| | |
|---|---|
| FFmpeg | 9.1, <https://ffmpeg.org/releases/ffmpeg-9.1.tar.xz>, sha256 `1a4d394ae63d190a526cd052eb4415c156b5c5e2df37efab41a7de0b8fde2433` — GNU LGPL 2.1 or later (`COPYING.LGPLv2.1`) |
| dav1d | 1.5.5, <https://code.videolan.org/videolan/dav1d/-/archive/1.5.5/dav1d-1.5.5.tar.gz>, sha256 `76ad07ab121d68407b64a6f50f540c90ca0b066d178bdc9adbea14acf4ce25a9` — BSD 2-Clause (`COPYING.dav1d`) |
| WASI SDK | 34, <https://github.com/WebAssembly/wasi-sdk/releases/download/wasi-sdk-34/wasi-sdk-34.0-x86_64-linux.tar.gz>, sha256 `b761e3a0721dbae9c09a0059e5fdb2bf917d1b4a8a7b430fb3b5aafb0984b2c4` — wasi-libc (with musl and cloudlibc) and compiler-rt are linked in: their licences are in [third_party/wasi-sdk](../wasi-sdk/README.md) |
| the glue (`build/thumb.c`) and the recipe (`build/build.sh`, `build/dav1d-config.h`) | ferry's own, Apache License 2.0 |
| `video.wasm` (unpacked) | sha256 `3c62605bf36da6764fb6108c9fb199948551d2574f124cb4b088d8a742e2d9df` |

FFmpeg is built under the LGPL alone: no `--enable-gpl`, `--enable-nonfree`
or `--enable-version3`, no x264, x265 or zlib, and its configure reports

    License: LGPL version 2.1 or later

ferry itself is under the Apache License 2.0; the module is a separate work
it runs, and anyone may replace it with one built from changed sources
(below).

## What it can read

| | |
|---|---|
| containers | MP4, MOV and the ISO family (`mov`), Matroska and WebM (`matroska`) |
| decoders | H.264, HEVC (8 and 10 bit), VP8, VP9, AV1 through dav1d (8 and 10 bit) |
| parsers | h264, hevc, vp8, vp9, av1; the bitstream filter `vp9_superframe_split` |
| scaling | swscale, `SWS_FAST_BILINEAR`, to RGBA |

No protocol, muxer, encoder, filter, device, network or thread is built.
WebAssembly SIMD (`-msimd128`) is on for FFmpeg, dav1d and the glue, and
FFmpeg's own SIMD code for WebAssembly (`simd128`, the HEVC transforms and
SAO) is built: that is why `--disable-asm` is not given — FFmpeg has no
other assembly for wasm32. dav1d is built without meson, from a config.h
written by hand (`build/dav1d-config.h`): no assembly, both bit depths.

FFmpeg's configure line (`build/build.sh` adds the compiler, the archiver,
pkg-config for dav1d and `--extra-cflags="-O3 -msimd128 -DNDEBUG"`):

    --enable-cross-compile --target-os=none --arch=wasm32
    --disable-everything --disable-programs --disable-doc --disable-network
    --disable-autodetect --disable-iconv --disable-inline-asm
    --disable-pthreads --disable-debug --disable-runtime-cpudetect
    --disable-avdevice --disable-avfilter --disable-swresample
    --enable-static --disable-shared
    --enable-libdav1d
    --enable-demuxer=mov,matroska
    --enable-decoder=h264,hevc,vp8,vp9,libdav1d
    --enable-parser=h264,hevc,vp8,vp9,av1
    --enable-bsf=vp9_superframe_split
    --enable-swscale --enable-small

## Building the module

`build/build.sh` is the recipe the module was made with. It downloads the
two source tarballs above, checks their sha256, builds dav1d, FFmpeg and
the glue with the WASI SDK (`WASI_SDK_PATH`, the unpacked release above)
and writes `build/video.wasm`; its work goes to `build/work` (or `WORK`):

    cd third_party/ffmpeg/build
    WASI_SDK_PATH=/opt/wasi-sdk-34.0-x86_64-linux ./build.sh
    gzip -9 -n -c video.wasm > ../video.wasm.gz

It needs `curl`, `sha256sum`, `make`, `pkg-config` and a POSIX shell. The
same inputs give the same `video.wasm`, byte for byte, in any work
directory. GitLab makes dav1d's archive on request; should its sha256 ever
change, the tag's contents have not, and the line in `build.sh` is the one
to look at.

## The interface

The module is a WASI reactor: ferry instantiates it with `_initialize` as
its start function and then calls `thumb` once. WASI is there only for
what the C library needs; the module opens no file (it is given none).

It imports, from the module `ferry`:

| | |
|---|---|
| `size() -> i64` | the file's size in bytes |
| `read(offset i64, ptr i32, len i32) -> i32` | reads up to `len` bytes at `offset` into memory at `ptr`; the bytes read, 0 at the end of the file, -1 on an error |

The module asks for at most 1 MiB at a time (it reads through a 256 KiB
buffer; ferry refuses a read over 4 MiB) and stops after 256 MiB in all.

It exports:

| | |
|---|---|
| `thumb(box i32) -> i32` | makes the thumbnail, an exit code (below) |
| `out_ptr() -> i32`, `out_len() -> i32`, `out_w() -> i32`, `out_h() -> i32` | after exit code 0: the picture, `out_w`×`out_h` RGBA (`out_len` = w·h·4 bytes, rows without padding) at `out_ptr`; nothing valid after any other code |

`thumb` opens the container, picks the video stream (not a cover picture),
seeks to a tenth of its duration — to the keyframe before it — and decodes
one frame; when that fails it decodes from the start. A frame the decoder
marks corrupt is skipped. The frame is turned upright from the display
matrix (or an older `rotate` tag): 90°, 180°, 270° and mirrored, as
FFmpeg's own autorotation does. Its colour matrix (BT.601, BT.709,
BT.2020, …; unspecified is BT.709 from 720 lines up) and range (limited or
full) are applied, its sample aspect ratio too, and it is scaled down —
never up — to fit `box`×`box` (1 ≤ `box` ≤ 1024), keeping the aspect
ratio. Every size is computed in integers: wazero v1.12.0's compiler can
return a stale `f64.select` across a call
(internal/preview/testdata/wazero-select).

| exit code | |
|---|---|
| 0 | the thumbnail is ready |
| 1 | internal: out of memory, or `box` out of range |
| 2 | no video stream (an audio file, say) |
| 3 | undecodable: no decoder for the stream, only corrupt frames, a pixel format swscale does not take |
| 4 | a broken or unknown container |
| 5 | over a bound: the picture is larger than 8192×8192, or more than 256 MiB were read |
| 6 | `read` returned -1 |

A failed read, the read bound and a failed allocation are reported as 6, 5
and 1 whatever FFmpeg made of them (the glue wraps the C library's
allocators to know). Running out of memory under the host's limit is exit
code 1, not a trap; a 2160p H.264 frame scaled to 1024 peaks at about
63 MiB of memory.

## Running ferry with another module

`FERRY_VIDEO_WASM=/path/to/video.wasm` makes ferry load that module
instead of the one it carries — one built from changed sources, for
instance. It must have the interface above. ferry compiles it when it is
first needed, as the compiled code in the image is for the module ferry
carries.

Each release carries the module as `ferry-video.wasm`, with this file and
the licence texts as `ferry-video-LICENSES.md`, both in `SHA256SUMS`.

## Test clips

The module was tried on these; they are not in the repository (ferry's own
tests use small synthetic clips in internal/preview/testdata/video).

| clip | source | licence | sha256 |
|---|---|---|---|
| Big Buck Bunny, 1080p, HEVC 8 bit, 10 s | <https://test-videos.co.uk/vids/bigbuckbunny/mp4/h265/1080/Big_Buck_Bunny_1080_10s_1MB.mp4> | CC BY 3.0, Blender Foundation | `e0b532ae14e76bf0466d29110b5d8852b8c86ee39f66996bb79db43f8ffc687f` |
| Big Buck Bunny, 1080p, AV1 8 bit, 10 s | <https://test-videos.co.uk/vids/bigbuckbunny/mp4/av1/1080/Big_Buck_Bunny_1080_10s_1MB.mp4> | CC BY 3.0, Blender Foundation | `78125e3d97d499bd342b335fadcdfb3ab1726489e5dab2bb5c7ffdc5b1c04b87` |
| AV1 10 bit, 640×360, the AOM test vector `av1-1-b10-00-quantizer-00` (IVF, put in Matroska for the test) | <https://storage.googleapis.com/aom-test-data/av1-1-b10-00-quantizer-00.ivf> | a test vector of the Alliance for Open Media, published with libaom (BSD 2-Clause and the AOM patent licence) | `fe6053ce4ee20a1c0ec6f7fe35db097e92ad25d8a3505598bd89162c74d7944f` |
| HEVC Main 10, 416×240, the conformance bitstream `WPP_A_ericsson_MAIN10_2` (Annex B, put in Matroska for the test) | <https://www.itu.int/wftp3/av-arch/jctvc-site/bitstream_exchange/draft_conformance/HEVC_v1/WPP_A_ericsson_MAIN10_2.zip> | ITU-T H.265.1 conformance bitstream, published by the JCT-VC for conformance testing | zip `1827b7111a9ce76f6c04332b61cd24d9daf818fd203aa1d0b7d1087b9b83a6aa`, `.bit` `3b0d7323bf81d64d3c1443c9cebb8df6a42e0719ed422e64125e03971999b956` |

H.264 (1080p from the HEVC clip, 2160p and a 30-second clip from a test
pattern), VP9, a file with its `moov` at the end, rotated and mirrored
display matrices, an audio-only file and broken files were made locally
with GStreamer (`x264enc`, `vp9enc`, `mp4mux faststart=false`,
`avenc_aac`) and a few lines of Python that set a `tkhd` matrix or cut a
file short.
