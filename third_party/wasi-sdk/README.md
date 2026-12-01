# The WASI SDK's C library and compiler runtime

ferry's WebAssembly modules — the HEIF module (third_party/heif) and the
video module (third_party/ffmpeg) — are built with the WASI SDK, which
links its C library, wasi-libc, and LLVM's compiler runtime, compiler-rt,
into each of them. Their licence texts are here, and each module's
release asset carries them (`hack/heif-asset.sh`, `hack/video-asset.sh`).

| | |
|---|---|
| wasi-libc | the WASI SDK 34's, commit `2e6fb9d8ee0c` of <https://github.com/WebAssembly/wasi-libc> — Apache License 2.0 with LLVM Exceptions, Apache License 2.0 or MIT (`LICENSE.wasi-libc`, `LICENSE-APACHE-LLVM`, `LICENSE-APACHE`, `LICENSE-MIT`) |
| musl, in wasi-libc | MIT (`COPYRIGHT.musl`) |
| cloudlibc, in wasi-libc | BSD 2-Clause (`LICENSE.cloudlibc`) |
| compiler-rt | LLVM 23.1.0, commit `895aa2c896ad` of <https://github.com/llvm/llvm-project> — Apache License 2.0 with LLVM Exceptions (`LICENSE.compiler-rt`) |

wasi-libc's malloc is dlmalloc, in the public domain (CC0); its other
third-party parts (emmalloc, musl-fts) are not linked into the modules.
The HEIF module was built by gen2brain/heic v0.4.9 with an earlier WASI
SDK, whose C library and runtime come under the same licences.

Each file as fetched, by sha256:

| file | from | sha256 |
|---|---|---|
| `LICENSE.wasi-libc` | wasi-libc `LICENSE` | `2711a8b5a5cdfef0e639f96c1aca12ae23d7d64a02d0507f1bdf14d2b27bbc3a` |
| `LICENSE-APACHE` | wasi-libc `LICENSE-APACHE` | `a60eea817514531668d7e00765731449fe14d059d3249e0bc93b36de45f759f2` |
| `LICENSE-APACHE-LLVM` | wasi-libc `LICENSE-APACHE-LLVM` | `268872b9816f90fd8e85db5a28d33f8150ebb8dd016653fb39ef1f94f2686bc5` |
| `LICENSE-MIT` | wasi-libc `LICENSE-MIT` | `23f18e03dc49df91622fe2a76176497404e46ced8a715d9d2b67a7446571cca3` |
| `COPYRIGHT.musl` | wasi-libc `libc-top-half/musl/COPYRIGHT` | `b870108ec5e7790e9f9919064f1b9421d62d5f9b0e6c230c6adf7ea2da62e97b` |
| `LICENSE.cloudlibc` | wasi-libc `libc-bottom-half/cloudlibc/LICENSE` | `c8b789cf5a746611e6300a0cc7750dbf92b61912a709d04e639245f7290656d0` |
| `LICENSE.compiler-rt` | llvm-project `compiler-rt/LICENSE.TXT` | `1a8f1058753f1ba890de984e48f0242a3a5c29a6a8f2ed9fd813f36985387e8d` |
