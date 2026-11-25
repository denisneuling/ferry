# A wazero compiler bug, kept as a test

wazero v1.12.0's compiler (amd64) gives a wrong value where its interpreter
is right: clang `-O2` keeps an `f64.select`'s operands on the WebAssembly
operand stack across a call (`fmax`), and the compiled `select` then yields
a constant pushed before the call. `select.c` is the reduction of the video
module's sizing that shows it: `1280 720 0` prints `640x320` compiled and
`640x360` interpreted.

`select.wasm.gz` is `select.c` built with the WASI SDK 34:

    clang --target=wasm32-wasip1 --sysroot=$WASI_SDK/share/wasi-sysroot -O2 -o select.wasm select.c
    gzip -9 select.wasm

sha256 of `select.wasm`: `904960a767a8af36ac589d3737a9ee0b3a06801f8775f494296416e2d228212e`

`TestWazeroSelect` (wazero_test.go) runs it both ways. While they differ
the bug is there and the test passes, saying so; when a wazero update makes
them agree, the test fails, so that the workaround (docs/spike.md) is
looked at again.
