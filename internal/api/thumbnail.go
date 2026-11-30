package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"

	v1 "github.com/denisneuling/ferry/api/v1"
	"github.com/denisneuling/ferry/internal/cache"
	"github.com/denisneuling/ferry/internal/docs"
	"github.com/denisneuling/ferry/internal/meta"
	"github.com/denisneuling/ferry/internal/preview"
	"github.com/denisneuling/ferry/internal/raw"
	"github.com/denisneuling/ferry/internal/smb"
	"github.com/denisneuling/ferry/internal/thumb"
	"github.com/denisneuling/ferry/internal/zipread"
)

var probNotAnImage = problem{status: http.StatusUnsupportedMediaType, code: "not_an_image", title: "ferry cannot make a thumbnail of this file."}

func (a *API) GetThumbnail(w http.ResponseWriter, r *http.Request, share v1.ShareName, params v1.GetThumbnailParams) {
	size := 320
	if params.Size != nil {
		size = int(*params.Size)
	}
	switch size {
	case 160, 320, 640:
	default:
		probInvalidRequest.write(w)
		return
	}
	conn, ctx, done, ok := a.onShare(w, r, share, smb.PoolBackground)
	if !ok {
		return
	}
	defer done()
	p, ok := cleanParam(w, params.Path)
	if !ok {
		return
	}
	at, ok := atParam(w, params.At)
	if !ok {
		return
	}
	f, again, err := a.openDerived(ctx, r, conn, share, p, at)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	defer again()
	defer func() { _ = f.Close() }()

	// The ETag follows the file and the size asked for: revalidating costs
	// an open on the share, not a decode.
	tag := etag(f.Size, f.ModTime)
	tag = atTag(tag[:len(tag)-1]+"-"+strconv.Itoa(size)+`"`, at)
	h := w.Header()
	h.Set("ETag", tag)
	cacheDerived(h, params.V, f.Size, f.ModTime)
	if inm := r.Header.Get("If-None-Match"); inm != "" && etagMatches(inm, tag) {
		a.metrics.Thumbnail("not_modified")
		w.WriteHeader(http.StatusNotModified)
		return
	}
	// The file is open for reading under this person's session: whoever
	// gets this far may have what was made of it, by whomever.
	key := derivedKey("thumbnail", atVariant(strconv.Itoa(size), at), share, p, f)
	if a.cache != nil {
		if out, ok := a.cache.Get(key); ok {
			a.metrics.Thumbnail("cached")
			writeThumbnail(w, out)
			return
		}
	}
	// A file that made no thumbnail a moment ago makes none now: the same
	// answer, without reading or decoding it again.
	if err, ok := a.failures.get(key); ok {
		a.metrics.Thumbnail("remembered")
		thumbProblemWrite(w, err)
		return
	}

	// The picture is the file itself, or the cover a recording carries: then
	// only the cover is read, found by the tags' headers.
	src, srcSize := io.Reader(f), f.Size
	held := false // a cover slot, see API.coverSlots
	release := func() {
		if held {
			held = false
			<-a.coverSlots
		}
	}
	defer release()
	// 1 KB: pdfium takes a PDF whose header comes after other bytes, up to
	// 1024 of them.
	peek := make([]byte, min(f.Size, 1024))
	if _, err := f.ReadAt(peek, 0); err != nil && !errors.Is(err, io.EOF) {
		a.fail(w, r, err)
		return
	}
	if bytes.Contains(peek, []byte("%PDF-")) {
		a.pdfThumbnail(ctx, w, r, f, key, size)
		return
	}
	if isHEIC(peek) {
		a.heicThumbnail(ctx, w, r, f, key, size)
		return
	}
	// A camera's raw photo: the JPEG preview it carries, turned as the raw
	// file says. A TIFF without one is read as the image it is.
	orientation := 0
	if raw.Is(peek) {
		p, err := raw.Find(f, f.Size)
		switch {
		case err == nil:
			src, srcSize, orientation = chunked{io.NewSectionReader(f, p.Offset, p.Length)}, p.Length, p.Orientation
		case !errors.Is(err, raw.ErrNoPreview):
			a.fail(w, r, err)
			return
		}
	}
	// A document or a book: the picture it carries for its preview, read
	// out of its ZIP without unpacking anything else.
	if docs.IsZip(peek) {
		e, err := docs.Thumbnail(f, f.Size)
		var rd io.Reader
		if err == nil {
			rd, err = zipread.Open(f, f.Size, e, a.cfg.ThumbnailMaxBytes)
		}
		switch {
		case errors.Is(err, zipread.ErrTooLarge):
			a.thumbFailed(w, key, thumb.ErrTooLarge)
			return
		case isDocumentErr(err):
			a.thumbFailed(w, key, thumb.ErrUnsupported)
			return
		case err != nil:
			a.fail(w, r, err)
			return
		}
		src, srcSize = chunked{rd}, e.Size
	}
	// A Matroska or WebM film carries no cover ferry reads: a frame of it.
	if isMatroska(peek) {
		a.videoThumbnail(ctx, w, r, f, key, size)
		return
	}
	if meta.IsAudio(peek) {
		at := &firstError{r: f}
		gate := func() error {
			select {
			case a.coverSlots <- struct{}{}:
				held = true
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		c, err := meta.FindCover(at, f.Size, a.cfg.ThumbnailMaxBytes, gate)
		switch {
		case at.err != nil:
			a.fail(w, r, at.err)
			return
		case ctx.Err() != nil:
			probUnreachable.write(w)
			return
		case errors.Is(err, meta.ErrCoverTooLarge):
			a.thumbFailed(w, key, thumb.ErrTooLarge)
			return
		case errors.Is(err, meta.ErrNoCover) && isMP4(peek) && a.preview.Has("video"):
			// An MP4 or QuickTime file without a cover: a frame of its film,
			// if it has one (a recording without a picture has none).
			release()
			a.videoThumbnail(ctx, w, r, f, key, size)
			return
		case err != nil:
			a.thumbFailed(w, key, thumb.ErrUnsupported)
			return
		}
		src, srcSize = chunked{c.Reader()}, c.Size
	}
	if srcSize > a.cfg.ThumbnailMaxBytes {
		a.metrics.Thumbnail("too_large")
		probTooLarge.write(w)
		return
	}

	// What the thumbnail will cost is known from the header and the file's
	// size, before the file is read: the memory budget covers the source
	// buffer too, so many requests at once cannot hold many large buffers.
	head := make([]byte, min(srcSize, thumb.HeaderBytes))
	if _, err := io.ReadFull(src, head); err != nil {
		a.fail(w, r, err)
		return
	}
	cost, err := thumb.Estimate(head, srcSize, a.cfg.ThumbnailMaxPixels)
	if err == nil && cost > a.cfg.ThumbnailMemory {
		err = thumb.ErrTooLarge
	}
	if err != nil {
		a.thumbFailed(w, key, err)
		return
	}
	if err := a.thumbMemory.Acquire(ctx, cost); err != nil {
		probUnreachable.write(w)
		return
	}
	release() // the cover, if one was held in memory, is counted now
	a.thumbUsed.Add(cost)
	defer func() {
		a.thumbUsed.Add(-cost)
		a.thumbMemory.Release(cost)
	}()

	// The rest of the image: into a buffer of its size, filled by the file's
	// own 1 MiB reads (io.Copy takes File.WriteTo).
	buf := bytes.NewBuffer(make([]byte, 0, srcSize))
	buf.Write(head)
	if _, err := io.Copy(buf, io.LimitReader(src, srcSize-int64(len(head)))); err != nil {
		a.fail(w, r, err)
		return
	}

	// Decoding also costs CPU: only so many run at once, whatever the memory
	// allows, and the rest wait within the request's time.
	select {
	case a.thumbs <- struct{}{}:
	case <-ctx.Done():
		probUnreachable.write(w)
		return
	}
	out, err := thumb.MakeOriented(buf.Bytes(), size, a.cfg.ThumbnailMaxPixels, orientation)
	<-a.thumbs
	if err != nil {
		a.thumbFailed(w, key, err)
		return
	}
	a.metrics.Thumbnail("made")
	if a.cache != nil {
		a.cache.Put(key, out)
	}
	writeThumbnail(w, out)
}

// pdfThumbnail renders a PDF's first page through the preview engine,
// which charges the thumbnail budget itself. The engine reads the file as
// pdfium asks — the cross-reference table, the first page's objects —
// rather than all of it, so FERRY_THUMBNAIL_MAX_BYTES does not apply.
func (a *API) pdfThumbnail(ctx context.Context, w http.ResponseWriter, r *http.Request, f *smb.File, key cache.Key, size int) {
	src := &firstErrorSeeker{f: f}
	out, err := a.preview.PDF(ctx, src, f.Size, size)
	switch {
	case src.err != nil:
		// The share failed under pdfium; what pdfium made of that is beside
		// the point.
		a.fail(w, r, src.err)
	case err == nil:
		a.metrics.Thumbnail("made")
		if a.cache != nil {
			a.cache.Put(key, out)
		}
		writeThumbnail(w, out)
	case ctx.Err() != nil:
		probUnreachable.write(w)
	case errors.Is(err, preview.ErrTimeout):
		a.previewTimeout(w)
	case errors.Is(err, preview.ErrUnavailable):
		// Off, or no budget now: an icon, and nothing remembered.
		a.thumbProblem(w, thumb.ErrUnsupported)
	case errors.Is(err, preview.ErrUnsupported), errors.Is(err, preview.ErrBlank):
		// Unreadable, or white — for want of the instance's memory, which
		// is the same for this file every time: an icon, remembered for a
		// while but not cached.
		a.failures.put(key, err)
		a.thumbProblem(w, thumb.ErrUnsupported)
	default:
		a.thumbProblem(w, err)
	}
}

// heicThumbnail makes a HEIC photo's thumbnail through the preview engine:
// up to 320 from the thumbnail the photo carries, larger from the photo,
// within FERRY_THUMBNAIL_MAX_BYTES and FERRY_THUMBNAIL_MAX_PIXELS.
func (a *API) heicThumbnail(ctx context.Context, w http.ResponseWriter, r *http.Request, f *smb.File, key cache.Key, size int) {
	src := &firstError{r: f}
	out, err := a.preview.HEIC(ctx, src, f.Size, size, a.cfg.ThumbnailMaxBytes, a.cfg.ThumbnailMaxPixels)
	switch {
	case src.err != nil:
		a.fail(w, r, src.err)
	case err == nil:
		a.metrics.Thumbnail("made")
		if a.cache != nil {
			a.cache.Put(key, out)
		}
		writeThumbnail(w, out)
	case ctx.Err() != nil:
		probUnreachable.write(w)
	case errors.Is(err, preview.ErrTimeout):
		a.previewTimeout(w)
	case errors.Is(err, preview.ErrTooLarge):
		a.thumbFailed(w, key, thumb.ErrTooLarge)
	default:
		// Off, unreadable, or more than the instance may hold: an icon,
		// remembered when the file decided it.
		a.failures.put(key, err)
		a.thumbProblem(w, thumb.ErrUnsupported)
	}
}

// videoThumbnail makes a thumbnail of one frame of a film through the
// preview engine, which reads the file as the decoder asks — its index and
// the frame — not all of it, so FERRY_THUMBNAIL_MAX_BYTES does not apply.
func (a *API) videoThumbnail(ctx context.Context, w http.ResponseWriter, r *http.Request, f *smb.File, key cache.Key, size int) {
	src := &firstError{r: f}
	out, err := a.preview.Video(ctx, src, f.Size, size)
	switch {
	case src.err != nil:
		a.fail(w, r, src.err)
	case err == nil:
		a.metrics.Thumbnail("made")
		if a.cache != nil {
			a.cache.Put(key, out)
		}
		writeThumbnail(w, out)
	case ctx.Err() != nil:
		probUnreachable.write(w)
	case errors.Is(err, preview.ErrTimeout):
		a.previewTimeout(w)
	case errors.Is(err, preview.ErrTooLarge):
		a.thumbFailed(w, key, thumb.ErrTooLarge)
	case errors.Is(err, preview.ErrUnsupported):
		// The file decided it — no film in it, a codec or a container the
		// decoder does not read: an icon, remembered for a while.
		a.failures.put(key, err)
		a.thumbProblem(w, thumb.ErrUnsupported)
	default:
		// Off, no budget now, the share failing under the decoder, or the
		// module's own trouble: an icon, and nothing remembered.
		a.thumbProblem(w, thumb.ErrUnsupported)
	}
}

// isMatroska tells a Matroska or WebM file by its EBML header.
func isMatroska(h []byte) bool {
	return bytes.HasPrefix(h, []byte{0x1a, 0x45, 0xdf, 0xa3})
}

// isMP4 tells an ISO base media file — MP4, M4V, QuickTime — by its ftyp box.
func isMP4(h []byte) bool {
	return len(h) >= 8 && string(h[4:8]) == "ftyp"
}

// isHEIC tells a HEIF photo coded in HEVC by its ftyp brands; AVIF and
// other HEIF flavours libheif is not built for are left alone.
func isHEIC(h []byte) bool {
	if len(h) < 12 || string(h[4:8]) != "ftyp" {
		return false
	}
	n := int(h[0])<<24 | int(h[1])<<16 | int(h[2])<<8 | int(h[3])
	n = min(n, len(h))
	for i := 8; i+4 <= n; i += 4 {
		if i == 12 {
			continue // the minor version
		}
		switch string(h[i : i+4]) {
		case "heic", "heix", "heim", "heis", "hevc", "hevx":
			return true
		}
	}
	return false
}

// firstErrorSeeker is a file read by pdfium: its first failure of the
// share is kept, as pdfium reports any failed read as a damaged file.
type firstErrorSeeker struct {
	f   *smb.File
	err error
}

func (s *firstErrorSeeker) Read(p []byte) (int, error) {
	n, err := s.f.Read(p)
	if err != nil && !errors.Is(err, io.EOF) && s.err == nil {
		s.err = err
	}
	return n, err
}

func (s *firstErrorSeeker) Seek(off int64, whence int) (int64, error) {
	n, err := s.f.Seek(off, whence)
	if err != nil && s.err == nil {
		s.err = err
	}
	return n, err
}

// previewTimeout answers a preview job that ran past FERRY_PREVIEW_TIMEOUT.
// It may well work when ferry is less busy: a 503, not the 415 of a file
// that makes no preview, and nothing is cached.
func (a *API) previewTimeout(w http.ResponseWriter) {
	a.metrics.Thumbnail("timeout")
	probPreviewTimeout.write(w)
}

// thumbProblemWrite answers a remembered failure as it was answered.
func thumbProblemWrite(w http.ResponseWriter, err error) {
	if errors.Is(err, thumb.ErrTooLarge) {
		probTooLarge.write(w)
		return
	}
	probNotAnImage.write(w)
}

func writeThumbnail(w http.ResponseWriter, out []byte) {
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(out)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
}

// thumbFailed answers a thumbnail that failed and remembers it, when the
// file decided it (failures).
func (a *API) thumbFailed(w http.ResponseWriter, key cache.Key, err error) {
	a.failures.put(key, err)
	a.thumbProblem(w, err)
}

func (a *API) thumbProblem(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, thumb.ErrUnsupported):
		a.metrics.Thumbnail("unsupported")
		probNotAnImage.write(w)
	case errors.Is(err, thumb.ErrTooLarge):
		a.metrics.Thumbnail("too_large")
		probTooLarge.write(w)
	default:
		a.metrics.Thumbnail("failed")
		a.log.Warn("thumbnail failed", errAttrs(err)...)
		probInternal.write(w)
	}
}

// firstError keeps the first error the file gave a parser that, on a
// malformed file, carries on without one: a connection that failed while
// looking for a cover is a failure, not a recording without one.
type firstError struct {
	r   io.ReaderAt
	err error
}

func (e *firstError) ReadAt(p []byte, off int64) (int, error) {
	n, err := e.r.ReadAt(p, off)
	if err != nil && !errors.Is(err, io.EOF) && e.err == nil {
		e.err = err
	}
	return n, err
}

// chunked reads at most smb.StreamChunk at a time: a cover is a part of the
// file, read with ReadAt, and without it one request would read the whole
// picture in a single call (docs/spike.md, the 1 MiB reads).
type chunked struct{ r io.Reader }

func (c chunked) Read(p []byte) (int, error) {
	if len(p) > smb.StreamChunk {
		p = p[:smb.StreamChunk]
	}
	return c.r.Read(p)
}

// isDocumentErr is an answer about the file itself from the document
// readers: no ZIP, nothing to show, an entry damaged or not readable —
// never a failure of the share, which is reported as it is.
func isDocumentErr(err error) bool {
	return errors.Is(err, docs.ErrNone) || errors.Is(err, zipread.ErrNotZip) ||
		errors.Is(err, zipread.ErrUnsupported) || errors.Is(err, zipread.ErrCorrupt)
}
