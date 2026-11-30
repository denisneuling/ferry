// Package ffmpeg carries FFmpeg and dav1d, compiled to WebAssembly with a
// glue of ferry's own, for video thumbnails (internal/preview). README.md
// says what it is made of, under which licences, how to build it and how to
// run ferry with another.
package ffmpeg

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
)

//go:embed video.wasm.gz
var gzipped []byte

// Module returns the module's bytes.
func Module() ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(gzipped))
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}
