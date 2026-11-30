package preview

// Video thumbnails: one frame of a film or a clip, decoded by FFmpeg
// compiled to WebAssembly (third_party/ffmpeg) and made upright, in its
// colours, fitted to the box, by the module's own glue. The module never
// holds the file: it reads it through two functions ferry gives it, size
// and read, each read a part of the file on the share — a film of many
// gigabytes is read only where its index and its frame are.

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	"github.com/denisneuling/ferry/internal/thumb"
)

const (
	// VideoMemory is a decoder instance's limit: a 2160p frame and its
	// scaled copy fit in it with room.
	VideoMemory = 96 << 20
	// videoCompileCost is what compiling the module took at its peak
	// (about 65 MB), with a margin.
	videoCompileCost = 96 << 20
	// videoBox is the largest thumbnail the module makes; a smaller box is
	// made from it.
	videoBox = 640
	// maxVideoRead bounds what one thumbnail reads of a file, in all; the
	// module counts too, and stops at the same bound (exit 5).
	maxVideoRead = 256 << 20
	// maxReadPiece bounds one read the module asks for.
	maxReadPiece = 4 << 20
)

// The module's answers (third_party/ffmpeg/README.md).
const (
	videoOK          = 0
	videoInternal    = 1
	videoNoStream    = 2
	videoUndecodable = 3
	videoContainer   = 4
	videoTooLarge    = 5
	videoReadFailed  = 6
)

// ErrReadFailed is the file failing to be read while the module read it:
// the share's trouble, not the file's, and not to be remembered.
var ErrReadFailed = errors.New("preview: reading the file failed")

// videoRuntime is a wazero runtime with the module compiled, and the
// functions it reads the file through.
type videoRuntime struct {
	rt wazero.Runtime
	cm wazero.CompiledModule
}

func (v *videoRuntime) Close() error { return v.rt.Close(context.Background()) }

// videoFile is what the module reads in one job: the file, its size, and
// what it has read so far. It travels in the call's context, as the host
// functions are the runtime's, shared by every instance.
type videoFile struct {
	r     io.ReaderAt
	size  int64
	read  int64
	err   error // the first failure of the share
	buf   []byte
	limit bool // maxVideoRead was reached
}

type videoFileKey struct{}

// initVideo compiles or loads the module under the memory limit, with the
// read functions it imports.
func initVideo(module []byte, cache wazero.CompilationCache, limit int64) (res *videoRuntime, err error) {
	defer func() {
		if r := recover(); r != nil {
			res, err = nil, fmt.Errorf("video: %v", r)
		}
	}()
	ctx := context.Background()
	rc := runtimeConfig().WithMemoryLimitPages(uint32(limit / 65536)).WithCloseOnContextDone(true)
	if cache != nil {
		rc = rc.WithCompilationCache(cache)
	}
	rt := wazero.NewRuntimeWithConfig(ctx, rc)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		_ = rt.Close(ctx)
		return nil, err
	}
	_, err = rt.NewHostModuleBuilder("ferry").
		NewFunctionBuilder().WithFunc(videoSize).Export("size").
		NewFunctionBuilder().WithFunc(videoRead).Export("read").
		Instantiate(ctx)
	if err != nil {
		_ = rt.Close(ctx)
		return nil, err
	}
	cm, err := rt.CompileModule(ctx, module)
	if err != nil {
		_ = rt.Close(ctx)
		return nil, err
	}
	return &videoRuntime{rt: rt, cm: cm}, nil
}

// videoSize is the module's size(): the file's size.
func videoSize(ctx context.Context) int64 {
	f, ok := ctx.Value(videoFileKey{}).(*videoFile)
	if !ok {
		return 0
	}
	return f.size
}

// videoRead is the module's read(offset, ptr, len): at most len bytes of
// the file from offset, into the module's memory at ptr; the bytes read,
// 0 at the end, -1 when the share fails, the request is out of bounds — a
// negative or huge length, an offset past what an int64 adds up to, a
// buffer outside the module's memory — or the job has read its bound.
func videoRead(ctx context.Context, m api.Module, offset int64, ptr, n int32) int32 {
	f, ok := ctx.Value(videoFileKey{}).(*videoFile)
	if !ok || offset < 0 || n < 0 || n > maxReadPiece || ptr < 0 {
		return -1
	}
	if offset >= f.size || n == 0 {
		return 0
	}
	want := int64(n)
	if rest := f.size - offset; want > rest { // offset < size: no overflow
		want = rest
	}
	if f.read+want > maxVideoRead {
		f.limit = true
		return -1
	}
	if int64(cap(f.buf)) < want {
		f.buf = make([]byte, want)
	}
	b := f.buf[:want]
	got, err := f.r.ReadAt(b, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		if f.err == nil {
			f.err = err
		}
		return -1
	}
	f.read += int64(got)
	if !m.Memory().Write(uint32(ptr), b[:got]) {
		return -1 // the module named memory it does not have
	}
	return int32(got)
}

// Video returns a JPEG of one frame of the video r (size bytes), upright,
// fitting a box×box square. What the module answers about the file —
// no video in it, a stream or a container it cannot read, a frame beyond
// its bounds — is ErrUnsupported or ErrTooLarge; the share failing while
// it reads is the share's error.
func (e *Engine) Video(ctx context.Context, r io.ReaderAt, size int64, box int) ([]byte, error) {
	if e.video == nil {
		return nil, ErrUnavailable
	}
	// One video at a time, whatever else runs: a decoder takes a core and
	// much of the budget for a while.
	select {
	case e.videoOne <- struct{}{}:
		defer func() { <-e.videoOne }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return e.run(ctx, "video", func(ctx context.Context) ([]byte, error) {
		return e.videoJob(ctx, r, size, box)
	})
}

func (e *Engine) videoJob(ctx context.Context, r io.ReaderAt, size int64, box int) ([]byte, error) {
	res, done, err := e.video.acquire(ctx, e)
	if err != nil {
		return nil, err
	}
	defer done()
	release, err := e.o.Budget(ctx, JobCost(e.o.VideoMemory))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer release()
	vr := res.(*videoRuntime)
	f := &videoFile{r: r, size: size}
	img, code, err := videoFrame(context.WithValue(ctx, videoFileKey{}, f), vr, min(box, videoBox))
	switch {
	case err != nil:
		return nil, jobError(ctx, err)
	case f.err != nil:
		return nil, fmt.Errorf("%w: %w", ErrReadFailed, f.err)
	case code == videoOK:
		return thumb.FromImage(img, 1, box)
	case code == videoTooLarge || f.limit:
		return nil, ErrTooLarge
	case code == videoNoStream, code == videoUndecodable, code == videoContainer:
		return nil, fmt.Errorf("%w: video answer %d", ErrUnsupported, code)
	case code == videoReadFailed:
		return nil, ErrReadFailed
	default:
		// Out of memory, or the glue's own trouble: not the file's to be
		// remembered by.
		return nil, fmt.Errorf("preview: the video module answered %d", code)
	}
}

// videoFrame runs the module once, in a new instance closed afterwards,
// and copies the frame out of its memory.
func videoFrame(ctx context.Context, vr *videoRuntime, box int) (img *image.RGBA, code int32, err error) {
	defer func() {
		if r := recover(); r != nil {
			img, code, err = nil, 0, fmt.Errorf("video: %v", r)
		}
	}()
	mod, err := vr.rt.InstantiateModule(ctx, vr.cm, wazero.NewModuleConfig().WithName("").WithStdout(io.Discard).WithStderr(io.Discard).WithStartFunctions("_initialize"))
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = mod.Close(context.Background()) }()
	fn := func(name string) api.Function { return mod.ExportedFunction(name) }
	thumbFn, ptr, n, w, h := fn("thumb"), fn("out_ptr"), fn("out_len"), fn("out_w"), fn("out_h")
	if thumbFn == nil || ptr == nil || n == nil || w == nil || h == nil {
		return nil, 0, errors.New("video: the module lacks thumb, out_ptr, out_len, out_w or out_h")
	}
	ret, err := thumbFn.Call(ctx, uint64(box))
	if err != nil {
		return nil, 0, err
	}
	code = int32(uint32(ret[0]))
	if code != videoOK {
		return nil, code, nil
	}
	one := func(f api.Function) (int, error) {
		v, err := f.Call(ctx)
		if err != nil {
			return 0, err
		}
		return int(int32(uint32(v[0]))), nil
	}
	p, err := one(ptr)
	if err != nil {
		return nil, 0, err
	}
	l, err := one(n)
	if err != nil {
		return nil, 0, err
	}
	ww, err := one(w)
	if err != nil {
		return nil, 0, err
	}
	hh, err := one(h)
	if err != nil {
		return nil, 0, err
	}
	// The module's word on its picture is checked, not trusted.
	if ww <= 0 || hh <= 0 || ww > box || hh > box || l != ww*hh*4 || p < 0 {
		return nil, 0, fmt.Errorf("video: a picture of %d×%d in %d bytes", ww, hh, l)
	}
	pix, ok := mod.Memory().Read(uint32(p), uint32(l))
	if !ok {
		return nil, 0, errors.New("video: the picture is outside the module's memory")
	}
	img = image.NewRGBA(image.Rect(0, 0, ww, hh))
	copy(img.Pix, pix) // the instance's memory goes with it
	return img, videoOK, nil
}
