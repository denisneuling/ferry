package preview

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"io"
	"os"
	"testing"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// wazero v1.12.0's compiler gets an f64.select across a call wrong
// (testdata/wazero-select). While it does, this passes and says so; once a
// wazero update fixes it, it fails, so that the workaround is looked at again.
func TestWazeroSelect(t *testing.T) {
	f, err := os.Open("testdata/wazero-select/select.wasm.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	bin, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	run := func(rc wazero.RuntimeConfig) string {
		ctx := context.Background()
		rt := wazero.NewRuntimeWithConfig(ctx, rc)
		defer func() { _ = rt.Close(ctx) }()
		wasi_snapshot_preview1.MustInstantiate(ctx, rt)
		var out bytes.Buffer
		if _, err := rt.InstantiateWithConfig(ctx, bin, wazero.NewModuleConfig().WithArgs("select", "1280", "720", "0").WithStdout(&out)); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	interpreted, compiled := run(wazero.NewRuntimeConfigInterpreter()), run(wazero.NewRuntimeConfigCompiler())
	if interpreted != "640x360\n" {
		t.Fatalf("the interpreter says %q", interpreted)
	}
	if compiled == interpreted {
		t.Fatal("wazero's compiler now gets testdata/wazero-select right: the bug is fixed; " +
			"look at the workaround in docs/spike.md and turn this test into a plain comparison")
	}
	t.Logf("wazero's compiler still says %q for %q (docs/spike.md)", compiled, interpreted)
}

// The modules ferry runs give the same pictures compiled as interpreted:
// the compiler bug above does not reach their results. A HEIC photo and a
// PDF page, at a thumbnail's size.
func TestCompiledMatchesInterpreted(t *testing.T) {
	if testing.Short() {
		t.Skip("the interpreter takes seconds per picture")
	}
	heic := heicSample(t)
	pdf := invoice()
	var sums [2][2][32]byte
	for i, interp := range []bool{false, true} {
		interpreted = interp
		e := engine(t, Options{HEIC: true})
		out, err := render(t, e, pdf, 320)
		if err != nil {
			t.Fatal(err)
		}
		sums[i][0] = sha256.Sum256(out)
		if out, err = e.HEIC(t.Context(), bytes.NewReader(heic), int64(len(heic)), 320, 64<<20, 64<<20); err != nil {
			t.Fatal(err)
		}
		sums[i][1] = sha256.Sum256(out)
	}
	interpreted = false
	if sums[0][0] != sums[1][0] {
		t.Error("pdfium renders a page differently compiled than interpreted")
	}
	if sums[0][1] != sums[1][1] {
		t.Error("libheif decodes a photo differently compiled than interpreted")
	}
}
