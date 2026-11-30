// Package preview makes thumbnails of formats Go cannot decode — a PDF's
// first page so far — by running C libraries compiled to WebAssembly in
// wazero, inside ferry's process and yet apart from it.
//
// A module sees nothing but the bytes it is handed: no file system (the
// libraries' defaults would mount the host's root), no network, no clock
// worth anything, and a fixed amount of memory. Each job gets a new
// instance, which is killed afterwards — after a malformed file too — and
// never reused. A job that runs past its context is aborted inside the
// module (WithCloseOnContextDone).
//
// Compiling a module to machine code is the expensive part: pdfium's takes
// about 1.8 s and 340 MB at its peak, more than a container sized for ferry
// can spare next to its thumbnails. The image therefore ships the compiled
// code (`ferry precompile`, run when the image is built); a runtime is made
// from it when the first job comes and closed again after a while without
// one. Without that code, a compile is a cost like any other and is taken
// from the budget the caller passes, or the format is off for the process.
// docs/operations.md has the measurements.
package preview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"golang.org/x/sys/cpu"

	"github.com/denisneuling/ferry/internal/thumb"
	"github.com/denisneuling/ferry/third_party/ffmpeg"
	"github.com/denisneuling/ferry/third_party/heif"
)

var (
	// ErrUnavailable is a format that is off, or that this process could not
	// prepare (no compiled code and no budget for compiling it).
	ErrUnavailable = errors.New("preview: not available")
	// ErrUnsupported is a file the library could not read.
	ErrUnsupported = errors.New("preview: cannot read the file")
	// ErrBlank is a rendering of one colour. pdfium answers a page it ran
	// out of memory on with a white one instead of an error, so such a
	// result is not trusted: it gets no thumbnail and is not cached.
	ErrBlank = errors.New("preview: the result is blank")
	// ErrTimeout is a job that ran past Options.Timeout and was aborted.
	// It says nothing about the file: under load the same file may make it
	// next time.
	ErrTimeout = errors.New("preview: the job took too long")
)

const (
	// PDFMemory is a pdfium instance's memory limit: a page with a
	// 12-megapixel scan took 48 MiB.
	PDFMemory = 96 << 20
	// compileCost is what compiling pdfium took at its peak (340 MB),
	// with a margin.
	compileCost = 400 << 20
	// DefaultIdle is how long a runtime is kept without a job.
	DefaultIdle = 5 * time.Minute
)

// JobCost is what a job is charged against the caller's budget: wazero
// keeps an instance's memory in a Go slice and copies it as it grows, so
// a job holds up to about twice its limit, and the rest — the result, the
// bitmap — fits in 16 MB.
func JobCost(limit int64) int64 { return 2*limit + 16<<20 }

// Budget takes n bytes from the caller's memory budget, waiting under ctx,
// and returns the function that gives them back. It fails at once when n
// is more than the whole budget.
type Budget func(ctx context.Context, n int64) (release func(), err error)

// Options configure an Engine.
type Options struct {
	// PDF turns PDF previews on.
	PDF bool
	// PDFMemory is a pdfium instance's limit; 0 is PDFMemory.
	PDFMemory int64
	// HEIC turns HEIC previews on; HEIFModule replaces the module ferry
	// carries (FERRY_HEIF_WASM); HEIFMemory is an instance's limit.
	HEIC       bool
	HEIFModule []byte
	HEIFMemory int64
	// Video turns video thumbnails on; VideoModule replaces the module ferry
	// carries (FERRY_VIDEO_WASM); VideoMemory is an instance's limit.
	Video       bool
	VideoModule []byte
	VideoMemory int64
	// CodeDir holds compiled code made by Precompile; it may be read-only.
	// Empty, or made by another build or for another CPU: modules are
	// compiled when needed.
	CodeDir string
	// CacheDir, writable, keeps the code compiled here — for a CPU the
	// image's code was not made for — so that it is compiled once per
	// version and CPU, not after every restart or idle close. Empty: code
	// compiled here lives only as long as its runtime.
	CacheDir string
	// Budget is charged for every job and every compile; BudgetSize is all
	// of it. A format whose job alone would not fit is off from the start.
	Budget     Budget
	BudgetSize int64
	// Concurrency is how many jobs run at once; at least 1.
	Concurrency int
	// Idle closes a runtime after this long without a job (DefaultIdle).
	Idle time.Duration
	// Timeout bounds a job from the moment it holds its slot: preparing
	// the runtime, waiting for its share of the budget, decoding. The wait
	// for the slot is not counted; the caller's context bounds that. 0 is
	// no bound but the caller's.
	Timeout time.Duration
	// Observe, when set, is told of every job: its format ("pdf", "heic"),
	// its outcome (see Outcome), how long it waited for a slot and how
	// long it ran once it had one.
	Observe func(format, outcome string, wait, run time.Duration)
	Log     *slog.Logger
}

// Engine runs the jobs. Its methods are safe for concurrent use.
type Engine struct {
	o     Options
	slots chan struct{}
	pdf   *slot
	heic  *slot
	video *slot
	// videoOne lets one video job run at a time.
	videoOne chan struct{}
}

// slot is one format's runtime: made with the first job, closed when idle.
type slot struct {
	name string // in the log: "pdf", "heic"
	// load compiles the module, or loads it from cache when given one.
	load func(cache wazero.CompilationCache) (closer, error)
	// compile is what compiling takes at its peak, charged to the budget.
	compile int64
	// key and want find the module in the compiled code's marker.
	key, want string

	mu    sync.Mutex
	res   closer
	cache wazero.CompilationCache
	off   error     // why the format is off, until offAt+Idle
	offAt time.Time // when it went off: it is tried again after Idle
	jobs  int
	timer *time.Timer
}

type closer interface{ Close() error }

// New makes an Engine; nothing is compiled or loaded yet.
func New(o Options) *Engine {
	if o.Concurrency < 1 {
		o.Concurrency = 1
	}
	if o.Idle <= 0 {
		o.Idle = DefaultIdle
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.PDFMemory <= 0 {
		o.PDFMemory = PDFMemory
	}
	if o.HEIFMemory <= 0 {
		o.HEIFMemory = HEIFMemory
	}
	if o.VideoMemory <= 0 {
		o.VideoMemory = VideoMemory
	}
	if o.Budget == nil {
		o.Budget = func(context.Context, int64) (func(), error) { return func() {}, nil }
	}
	e := &Engine{o: o, slots: make(chan struct{}, o.Concurrency), videoOne: make(chan struct{}, 1)}
	if o.PDF {
		if o.BudgetSize > 0 && JobCost(o.PDFMemory) > o.BudgetSize {
			// Said once here rather than on every PDF; the interface does not
			// ask for what Formats leaves out.
			o.Log.Warn("pdf previews are off: a page needs more than the thumbnail budget",
				"needs", JobCost(o.PDFMemory), "budget", o.BudgetSize)
		} else {
			limit := o.PDFMemory
			e.pdf = &slot{
				name: "pdf", compile: compileCost, key: "pdf", want: current().Modules["pdf"],
				load: func(c wazero.CompilationCache) (closer, error) { return initPDF(c, limit) },
			}
		}
	}
	if o.HEIC {
		module := o.HEIFModule
		var err error
		if module == nil {
			module, err = heif.Module()
		}
		switch {
		case err != nil:
			o.Log.Warn("heic previews are off", "error", err.Error())
		case o.BudgetSize > 0 && JobCost(o.HEIFMemory) > o.BudgetSize:
			o.Log.Warn("heic previews are off: a photo needs more than the thumbnail budget",
				"needs", JobCost(o.HEIFMemory), "budget", o.BudgetSize)
		default:
			limit := o.HEIFMemory
			e.heic = &slot{
				name: "heic", compile: heifCompileCost, key: "heif", want: moduleHash(module),
				load: func(c wazero.CompilationCache) (closer, error) { return initHEIF(module, c, limit) },
			}
		}
	}
	if o.Video {
		module := o.VideoModule
		var err error
		if module == nil {
			module, err = ffmpeg.Module()
		}
		switch {
		case err != nil:
			o.Log.Warn("video thumbnails are off", "error", err.Error())
		case o.BudgetSize > 0 && JobCost(o.VideoMemory) > o.BudgetSize:
			o.Log.Warn("video thumbnails are off: a frame needs more than the thumbnail budget",
				"needs", JobCost(o.VideoMemory), "budget", o.BudgetSize)
		default:
			limit := o.VideoMemory
			e.video = &slot{
				name: "video", compile: videoCompileCost, key: "video", want: moduleHash(module),
				load: func(c wazero.CompilationCache) (closer, error) { return initVideo(module, c, limit) },
			}
		}
	}
	return e
}

// Formats lists what the Engine makes previews of, for the interface.
func (e *Engine) Formats() []string {
	var f []string
	if e.pdf != nil {
		f = append(f, "pdf")
	}
	if e.heic != nil {
		f = append(f, "heic")
	}
	if e.video != nil {
		f = append(f, "video")
	}
	return f
}

// Has says whether the Engine makes previews of the format, as Formats
// lists them.
func (e *Engine) Has(format string) bool {
	for _, f := range e.Formats() {
		if f == format {
			return true
		}
	}
	return false
}

// Close closes the runtimes.
func (e *Engine) Close() {
	for _, s := range []*slot{e.pdf, e.heic, e.video} {
		if s != nil {
			s.mu.Lock()
			s.close()
			s.mu.Unlock()
		}
	}
}

// PDF returns a JPEG of the first page of the PDF read from r (size bytes),
// fitting a box×box square. r is read through the job's context only; it
// may be a file on a share.
func (e *Engine) PDF(ctx context.Context, r io.ReadSeeker, size int64, box int) ([]byte, error) {
	if e.pdf == nil {
		return nil, ErrUnavailable
	}
	return e.run(ctx, "pdf", func(ctx context.Context) ([]byte, error) {
		return e.pdfJob(ctx, r, size, box)
	})
}

func (e *Engine) pdfJob(ctx context.Context, r io.ReadSeeker, size int64, box int) ([]byte, error) {
	// The runtime first, then the job's share: a compile charges the budget
	// while it holds the slot's lock, and a job that held its share while
	// waiting for that lock could leave the compile waiting for ever.
	res, done, err := e.pdf.acquire(ctx, e)
	if err != nil {
		return nil, err
	}
	defer done()
	pool := res.(pdfium.Pool)
	release, err := e.o.Budget(ctx, JobCost(e.o.PDFMemory))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer release()
	return renderPDF(ctx, pool, r, size, box)
}

// run runs job in a slot, under the job's time limit, and reports it to
// Observe. A job aborted by its own limit, not by the caller, is
// ErrTimeout, whatever the job made of its context ending.
func (e *Engine) run(ctx context.Context, format string, job func(context.Context) ([]byte, error)) (out []byte, err error) {
	start := time.Now()
	select {
	case e.slots <- struct{}{}:
		defer func() { <-e.slots }()
	case <-ctx.Done():
		e.observe(format, ctx.Err(), time.Since(start), 0)
		return nil, ctx.Err()
	}
	wait := time.Since(start)
	jctx := ctx
	if e.o.Timeout > 0 {
		var cancel context.CancelFunc
		jctx, cancel = context.WithTimeout(ctx, e.o.Timeout)
		defer cancel()
	}
	out, err = job(jctx)
	if err != nil && ctx.Err() == nil && jctx.Err() != nil {
		err = ErrTimeout
	}
	e.observe(format, err, wait, time.Since(start)-wait)
	return out, err
}

func (e *Engine) observe(format string, err error, wait, run time.Duration) {
	if e.o.Observe != nil {
		e.o.Observe(format, Outcome(err), wait, run)
	}
}

// Outcome names a job's result for metrics: made, timeout, cancelled (the
// caller left), unavailable, blank, too_large, unsupported, or failed
// (reading the file failed).
func Outcome(err error) string {
	switch {
	case err == nil:
		return "made"
	case errors.Is(err, ErrTimeout):
		return "timeout"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "cancelled"
	case errors.Is(err, ErrUnavailable):
		return "unavailable"
	case errors.Is(err, ErrBlank):
		return "blank"
	case errors.Is(err, ErrTooLarge):
		return "too_large"
	case errors.Is(err, ErrUnsupported):
		return "unsupported"
	default:
		return "failed"
	}
}

// acquire returns the pool, preparing it first, and counts the job so that
// the runtime is not closed under it.
func (s *slot) acquire(ctx context.Context, e *Engine) (closer, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.off != nil {
		// Off for a while, not for good: what failed — the budget taken, a
		// disk full — may not fail on the next try.
		if time.Since(s.offAt) < e.o.Idle {
			return nil, nil, s.off
		}
		s.off = nil
	}
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	if s.res == nil {
		if err := s.open(ctx, e); err != nil {
			if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
				s.off, s.offAt = fmt.Errorf("%w: %w", ErrUnavailable, err), time.Now()
				e.o.Log.Warn(s.name+" previews are off for now", "error", err.Error(), "retry_after", e.o.Idle.String())
				return nil, nil, s.off
			}
			return nil, nil, err
		}
	}
	s.jobs++
	return s.res, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.jobs--; s.jobs == 0 && s.res != nil {
			s.timer = time.AfterFunc(e.o.Idle, func() {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.jobs == 0 {
					s.close()
				}
			})
		}
	}, nil
}

func (s *slot) close() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	if s.res != nil {
		_ = s.res.Close()
		s.res = nil
	}
	if s.cache != nil {
		_ = s.cache.Close(context.Background())
		s.cache = nil
	}
	// The module's code and the instances' memory go back now rather than
	// at the next collection, so that an idle ferry is small again.
	runtime.GC()
	debug.FreeOSMemory()
}

// open makes the runtime. The image's compiled code is used when it was
// made by this build for this CPU; then code compiled here before, kept in
// CacheDir; otherwise the module is compiled — charged to the budget — and
// kept in CacheDir for next time.
//
// wazero files its code under a key that includes the CPU's features, and
// on a miss compiles and writes, which the image's read-only directory
// refuses. So ferry decides from the marker, which records the CPU, before
// it asks wazero: a compile must be charged before it starts, never found
// out about by its failure.
func (s *slot) open(ctx context.Context, e *Engine) error {
	start := time.Now()
	// Compiling takes more memory than any job: all of the budget at
	// most, so that thumbnails wait while it runs rather than run beside
	// it, and a budget smaller than the compile's peak — which the
	// process's memory around it covers — does not turn the format off.
	cost := s.compile
	if e.o.BudgetSize > 0 && cost > e.o.BudgetSize {
		cost = e.o.BudgetSize
	}
	for _, dir := range []string{e.o.CodeDir, e.o.CacheDir} {
		if dir == "" {
			continue
		}
		if !markerMatches(dir, s.key, s.want) {
			if dir == e.o.CodeDir && markerFor(dir) {
				e.o.Log.Info("the image's compiled "+s.name+" code is for another CPU or build; compiling once",
					"into", cacheName(e.o.CacheDir))
			}
			continue
		}
		// The image's code is charged as a compile while it loads: the
		// marker names the CPU's features as x/sys/cpu sees them, and
		// should wazero's key still differ (it reads one more, LZCNT),
		// wazero compiles before it finds it cannot write — and that must
		// not run outside the budget. Loading takes 50 ms; thumbnails wait
		// those. Code ferry compiled into CacheDir itself, on this CPU, is
		// loaded without the charge.
		release := func() {}
		if dir == e.o.CodeDir {
			r, err := e.o.Budget(ctx, cost)
			if err != nil {
				return fmt.Errorf("no budget to load the compiled code: %w", err)
			}
			release = r
		}
		cache, err := wazero.NewCompilationCacheWithDir(dir)
		if err != nil {
			release()
			continue
		}
		res, err := s.load(cache)
		release()
		if err == nil {
			s.res, s.cache = res, cache
			e.o.Log.Info(s.name+" previews ready", "compiled", false, "from", dirName(e, dir), "seconds", time.Since(start).Seconds())
			return nil
		}
		_ = cache.Close(context.Background())
		e.o.Log.Warn("compiled "+s.name+" code refused, compiling anew", "from", dirName(e, dir), "error", err.Error())
	}
	release, err := e.o.Budget(ctx, cost)
	if err != nil {
		return fmt.Errorf("no budget to compile: %w", err)
	}
	defer release()
	var cache wazero.CompilationCache
	if e.o.CacheDir != "" {
		if err := os.MkdirAll(e.o.CacheDir, 0o700); err == nil {
			cache, _ = wazero.NewCompilationCacheWithDir(e.o.CacheDir)
		}
	}
	res, err := s.load(cache)
	if err != nil && cache != nil {
		// The cache directory may be what failed (full, not writable):
		// compile once more without it.
		_ = cache.Close(context.Background())
		cache = nil
		res, err = s.load(nil)
	}
	if err != nil {
		return err
	}
	s.res, s.cache = res, cache
	if compiledHook != nil {
		compiledHook(s.name)
	}
	if cache != nil {
		if err := markCompiled(e.o.CacheDir, s.key, s.want); err != nil {
			e.o.Log.Warn("compiled "+s.name+" code not marked; it is compiled again next time", "error", err.Error())
		}
	}
	e.o.Log.Info(s.name+" previews ready", "compiled", true, "kept", cache != nil, "seconds", time.Since(start).Seconds())
	return nil
}

// compiledHook, when tests set it, is told of every module compiled here.
var compiledHook func(name string)

func dirName(e *Engine, dir string) string {
	if dir == e.o.CodeDir {
		return "image"
	}
	return "cache"
}

func cacheName(dir string) string {
	if dir == "" {
		return "memory"
	}
	return dir
}

// initPDF compiles or loads pdfium. Every instance gets the memory limit,
// is aborted when its context ends, and sees no file system: go-pdfium
// would mount the host's root by default.
func initPDF(cache wazero.CompilationCache, limit int64) (pool pdfium.Pool, err error) {
	defer func() {
		// wazero panics on some damaged code rather than failing.
		if r := recover(); r != nil {
			pool, err = nil, fmt.Errorf("pdfium: %v", r)
		}
	}()
	rc := runtimeConfig().
		WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling).
		WithMemoryLimitPages(uint32(limit / 65536)).
		WithCloseOnContextDone(true)
	if cache != nil {
		rc = rc.WithCompilationCache(cache)
	}
	return webassembly.Init(webassembly.Config{
		MinIdle: 0, MaxIdle: 0, MaxTotal: 64,
		RuntimeConfig: rc,
		FSConfig:      wazero.NewFSConfig(),
		Stdout:        io.Discard,
		Stderr:        io.Discard,
	})
}

func renderPDF(ctx context.Context, pool pdfium.Pool, r io.ReadSeeker, size int64, box int) ([]byte, error) {
	inst, err := pool.GetInstanceWithContext(ctx)
	if err != nil {
		return nil, err
	}
	// A new instance for every job, killed afterwards, never handed back.
	// go-pdfium calls the module under its own context, not the job's: the
	// job's end kills the instance, and WithCloseOnContextDone turns that
	// into an abort of the call in progress.
	// Kill interrupts a call in flight but must not run twice.
	kill := sync.OnceFunc(func() { _ = inst.Kill() })
	defer kill()
	stop := context.AfterFunc(ctx, kill)
	defer stop()

	doc, err := inst.OpenDocument(&requests.OpenDocument{FileReader: r, FileReaderSize: size})
	if err != nil {
		return nil, jobError(ctx, err)
	}
	res, err := inst.RenderPageInPixels(&requests.RenderPageInPixels{
		Page:  requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: 0}},
		Width: box, Height: box,
	})
	if err != nil {
		return nil, jobError(ctx, err)
	}
	defer res.Cleanup()
	img := res.Result.RenderedImage
	if img == nil || blank(img) {
		return nil, ErrBlank
	}
	// The bitmap lives in the instance's memory until Cleanup: encode first.
	return thumb.FromImage(img, 1, box)
}

// jobError tells the job's end from a file the library could not read.
func jobError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("%w: %w", ErrUnsupported, err)
}

// blank reports whether every pixel is the same colour.
func blank(img image.Image) bool {
	if rgba, ok := img.(*image.RGBA); ok {
		p := rgba.Pix
		for i := 4; i+4 <= len(p); i += 4 {
			if p[i] != p[0] || p[i+1] != p[1] || p[i+2] != p[2] || p[i+3] != p[3] {
				return false
			}
		}
		return true
	}
	b := img.Bounds()
	first := color.RGBAModel.Convert(img.At(b.Min.X, b.Min.Y))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if color.RGBAModel.Convert(img.At(x, y)) != first {
				return false
			}
		}
	}
	return true
}

// ── Compiled code ─────────────────────────────────────────────────────────

const markerName = "ferry-compiled.json"

// marker says what compiled code was made from: wazero's version and each
// module's, the architecture and the CPU's features. wazero keeps its code
// under a key of all of these; the marker is what tells ferry, before it
// asks wazero, whether the code is there at all — a cold compile must be
// charged before it starts.
type marker struct {
	Wazero  string            `json:"wazero"`
	GOARCH  string            `json:"goarch"`
	CPU     string            `json:"cpu"`
	Modules map[string]string `json:"modules"`
}

// cpuFeatures names the CPU features wazero's compiler chooses its code by
// (SSE4.1, BMI1 and LZCNT on amd64, LSE atomics on arm64), and a few beside,
// so that code made on one CPU is never taken for another's. Naming more
// than wazero uses costs at most one compile on a CPU that differs only
// there.
func cpuFeatures() string {
	var f []string
	add := func(name string, has bool) {
		if has {
			f = append(f, name)
		}
	}
	switch runtime.GOARCH {
	case "amd64":
		add("sse41", cpu.X86.HasSSE41)
		add("sse42", cpu.X86.HasSSE42)
		add("popcnt", cpu.X86.HasPOPCNT)
		add("bmi1", cpu.X86.HasBMI1)
		add("bmi2", cpu.X86.HasBMI2)
		add("avx", cpu.X86.HasAVX)
		add("avx2", cpu.X86.HasAVX2)
	case "arm64":
		add("atomics", cpu.ARM64.HasATOMICS)
	}
	return strings.Join(f, ",")
}

func current() marker {
	m := marker{GOARCH: runtime.GOARCH, CPU: cpuFeatures(), Modules: map[string]string{}}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			v := d.Version
			if d.Replace != nil {
				v = d.Replace.Version
			}
			switch d.Path {
			case "github.com/tetratelabs/wazero":
				m.Wazero = v
			case "github.com/klippa-app/go-pdfium":
				m.Modules["pdf"] = v
			}
		}
	}
	return m
}

func markerMatches(dir, key, want string) bool {
	b, err := os.ReadFile(filepath.Join(dir, markerName))
	if err != nil {
		return false
	}
	var m marker
	if json.Unmarshal(b, &m) != nil {
		return false
	}
	c := current()
	return c.Wazero != "" && m.Wazero == c.Wazero && m.GOARCH == c.GOARCH && m.CPU == c.CPU &&
		want != "" && m.Modules[key] == want
}

// markerFor says whether dir has a marker at all, matching or not.
func markerFor(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, markerName))
	return err == nil
}

// markMu keeps two modules compiled at once from writing CacheDir's marker
// over each other.
var markMu sync.Mutex

// markCompiled records in dir's marker that the module key, at version
// want, is compiled there for this build and CPU. A marker for another
// build or CPU is replaced: wazero's code for those is no use here.
func markCompiled(dir, key, want string) error {
	markMu.Lock()
	defer markMu.Unlock()
	m := current()
	if b, err := os.ReadFile(filepath.Join(dir, markerName)); err == nil {
		var old marker
		if json.Unmarshal(b, &old) == nil && old.Wazero == m.Wazero && old.GOARCH == m.GOARCH && old.CPU == m.CPU {
			for k, v := range old.Modules {
				m.Modules[k] = v
			}
		}
	}
	m.Modules[key] = want
	b, _ := json.MarshalIndent(m, "", "  ")
	tmp := filepath.Join(dir, markerName+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, markerName))
}

// Precompile compiles every module into dir and writes the marker last, so
// that a dir without a marker is never trusted. `ferry precompile` runs it
// when the image is built.
func Precompile(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	cache, err := wazero.NewCompilationCacheWithDir(dir)
	if err != nil {
		return err
	}
	defer func() { _ = cache.Close(context.Background()) }()
	pool, err := initPDF(cache, PDFMemory)
	if err != nil {
		return err
	}
	_ = pool.Close()
	module, err := heif.Module()
	if err != nil {
		return err
	}
	h, err := initHEIF(module, cache, HEIFMemory)
	if err != nil {
		return err
	}
	_ = h.Close()
	vm, err := ffmpeg.Module()
	if err != nil {
		return err
	}
	v, err := initVideo(vm, cache, VideoMemory)
	if err != nil {
		return err
	}
	_ = v.Close()
	m := current()
	m.Modules["heif"] = moduleHash(module)
	m.Modules["video"] = moduleHash(vm)
	if m.Wazero == "" {
		return errors.New("preview: no build information, cannot mark the compiled code")
	}
	// wazero writes its code for its own user only (0700, 0600); the image
	// writes it as root and runs ferry as another, which must read it.
	err = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if d.IsDir() {
			mode = 0o755
		}
		return os.Chmod(p, mode)
	})
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	return os.WriteFile(filepath.Join(dir, markerName), b, 0o644)
}
