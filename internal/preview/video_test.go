package preview

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"io"
	"os"
	"sync/atomic"
	"testing"
)

func videoSample(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/video/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// countingReader counts what the module reads, and can fail.
type countingReader struct {
	r     io.ReaderAt
	calls int
	bytes int64
	fail  bool
}

func (c *countingReader) ReadAt(p []byte, off int64) (int, error) {
	c.calls++
	if c.fail {
		return 0, errors.New("the share is gone")
	}
	n, err := c.r.ReadAt(p, off)
	c.bytes += int64(n)
	return n, err
}

func videoThumb(t *testing.T, e *Engine, file []byte, box int) (w, h int, err error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), renderWait)
	defer cancel()
	out, err := e.Video(ctx, bytes.NewReader(file), int64(len(file)), box)
	if err != nil {
		return 0, 0, err
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	return img.Bounds().Dx(), img.Bounds().Dy(), nil
}

// testdata/video/README.md: what each sample is, and what it makes.
func TestVideo(t *testing.T) {
	var charged atomic.Int64
	e := engine(t, Options{Video: true, Budget: func(_ context.Context, n int64) (func(), error) {
		charged.Add(n)
		return func() { charged.Add(-n) }, nil
	}})
	for _, c := range []struct {
		file      string
		box, w, h int
	}{
		{"landscape.mp4", 640, 320, 180},
		{"landscape.mp4", 160, 160, 90},
		{"portrait.mp4", 640, 180, 320}, // upright, as it was held
		{"portrait.mp4", 160, 90, 160},
		{"late-moov.mp4", 320, 320, 180},
		{"clip.webm", 160, 160, 90},
	} {
		w, h, err := videoThumb(t, e, videoSample(t, c.file), c.box)
		if err != nil || w != c.w || h != c.h {
			t.Errorf("%s at %d: %d×%d, %v; want %d×%d", c.file, c.box, w, h, err, c.w, c.h)
		}
	}
	for _, c := range []struct {
		file string
		want error
	}{
		{"sound.m4a", ErrUnsupported},  // no film in it
		{"broken.mp4", ErrUnsupported}, // cut inside its index
	} {
		if _, _, err := videoThumb(t, e, videoSample(t, c.file), 320); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.file, err, c.want)
		}
	}
	if n := charged.Load(); n != 0 {
		t.Fatalf("%d bytes still charged", n)
	}
	if !e.Has("video") {
		t.Fatal("video is not among the formats")
	}
}

// The module reads a film through ferry, a part at a time: a film whose
// index is at its end costs a few reads, not the file; a share that fails
// under it is the share's error, not the file's.
func TestVideoReads(t *testing.T) {
	e := engine(t, Options{Video: true})
	file := videoSample(t, "late-moov.mp4")
	r := &countingReader{r: bytes.NewReader(file)}
	ctx, cancel := context.WithTimeout(context.Background(), renderWait)
	defer cancel()
	if _, err := e.Video(ctx, r, int64(len(file)), 160); err != nil {
		t.Fatal(err)
	}
	if r.calls > 8 || r.bytes > int64(len(file))+(1<<20) {
		t.Errorf("%d reads, %d bytes of a %d-byte film", r.calls, r.bytes, len(file))
	}
	failing := &countingReader{r: bytes.NewReader(file), fail: true}
	_, err := e.Video(ctx, failing, int64(len(file)), 160)
	if !errors.Is(err, ErrReadFailed) || errors.Is(err, ErrUnsupported) {
		t.Fatalf("a failing share: %v", err)
	}
	// Off: nothing.
	off := engine(t, Options{})
	if _, err := off.Video(ctx, bytes.NewReader(file), int64(len(file)), 160); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("off: %v", err)
	}
}

// The module's frames are the same compiled as interpreted.
func TestVideoInterpreted(t *testing.T) {
	if testing.Short() {
		t.Skip("the interpreter takes seconds")
	}
	file := videoSample(t, "portrait.mp4")
	var outs [2][]byte
	for i, interp := range []bool{false, true} {
		interpreted = interp
		e := engine(t, Options{Video: true})
		ctx, cancel := context.WithTimeout(context.Background(), renderWait)
		out, err := e.Video(ctx, bytes.NewReader(file), int64(len(file)), 320)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		outs[i] = out
	}
	interpreted = false
	if !bytes.Equal(outs[0], outs[1]) {
		t.Fatal("the module makes another frame compiled than interpreted")
	}
}
