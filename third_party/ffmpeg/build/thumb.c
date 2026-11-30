/*
 * The glue between ferry and FFmpeg: one thumbnail of one video, as RGBA.
 *
 * ferry gives the module the file through two imports instead of copying
 * it into the module's memory, so a video of any size costs the reads a
 * thumbnail needs. thumb(box) opens the container over them, decodes one
 * frame near a tenth of the duration, turns it upright, converts its
 * colours and scales it to fit box×box. The picture is then out_w×out_h
 * RGBA at out_ptr; exit codes are in ../README.md.
 *
 * Every size here is computed in integers: wazero v1.12.0's compiler can
 * return a stale f64.select across a call (internal/preview/testdata/
 * wazero-select), and a float min or max on a size is exactly that.
 */
#include <errno.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "libavcodec/avcodec.h"
#include "libavformat/avformat.h"
#include "libavformat/avio.h"
#include "libavutil/dict.h"
#include "libavutil/imgutils.h"
#include "libavutil/log.h"
#include "libavutil/mem.h"
#include "libswscale/swscale.h"

#define EXIT_OK 0
#define EXIT_INTERNAL 1
#define EXIT_NO_VIDEO 2
#define EXIT_UNDECODABLE 3
#define EXIT_CONTAINER 4
#define EXIT_BOUND 5
#define EXIT_READ 6

#define BOX_MAX 1024
#define DIM_MAX 8192
#define READ_MAX ((int64_t)256 << 20)
#define IO_BUFFER (256 << 10)
/* ferry refuses a single read over 4 MiB; FFmpeg asks for more when it
 * reads around the buffer, so one call is cut to this. */
#define READ_CHUNK (1 << 20)
/* How many packets of the video stream are tried for one good frame. */
#define PACKETS_MAX 600

__attribute__((import_module("ferry"), import_name("size"))) int64_t ferry_size(void);
__attribute__((import_module("ferry"), import_name("read"))) int32_t ferry_read(int64_t offset, uint8_t *ptr, int32_t len);

int thumb(int box);
uint8_t *out_ptr(void);
int out_len(void);
int out_w(void);
int out_h(void);

static uint8_t *out_buf;
static int out_size, out_width, out_height;

uint8_t *out_ptr(void) { return out_buf; }
int out_len(void) { return out_size; }
int out_w(void) { return out_width; }
int out_h(void) { return out_height; }

/* Whether an allocation has failed: the linker routes the C library's
 * allocators through the wrappers below (build.sh, --wrap), so that running
 * out of memory is told apart from a file that does not decode, whatever
 * error FFmpeg made of it. */
static int oom;

void *__real_malloc(size_t);
void *__real_calloc(size_t, size_t);
void *__real_realloc(void *, size_t);
int __real_posix_memalign(void **, size_t, size_t);
void *__wrap_malloc(size_t n);
void *__wrap_calloc(size_t n, size_t m);
void *__wrap_realloc(void *p, size_t n);
int __wrap_posix_memalign(void **p, size_t a, size_t n);

void *__wrap_malloc(size_t n)
{
	void *p = __real_malloc(n);
	if (!p && n)
		oom = 1;
	return p;
}

void *__wrap_calloc(size_t n, size_t m)
{
	void *p = __real_calloc(n, m);
	if (!p && n && m)
		oom = 1;
	return p;
}

void *__wrap_realloc(void *p, size_t n)
{
	void *q = __real_realloc(p, n);
	if (!q && n)
		oom = 1;
	return q;
}

int __wrap_posix_memalign(void **p, size_t a, size_t n)
{
	int r = __real_posix_memalign(p, a, n);
	if (r == ENOMEM)
		oom = 1;
	return r;
}

/* The file as FFmpeg sees it, and what reading it has cost so far. */
static struct {
	int64_t pos, size, total;
	int failed, over;
} io;

static int io_read(void *opaque, uint8_t *buf, int n)
{
	(void)opaque;
	if (n > READ_CHUNK)
		n = READ_CHUNK;
	if (n <= 0)
		return AVERROR(EINVAL);
	if (io.pos >= io.size)
		return AVERROR_EOF;
	if (io.total + n > READ_MAX) {
		io.over = 1;
		return AVERROR(EFBIG);
	}
	int32_t r = ferry_read(io.pos, buf, n);
	if (r < 0 || r > n) {
		io.failed = 1;
		return AVERROR(EIO);
	}
	if (r == 0)
		return AVERROR_EOF;
	io.pos += r;
	io.total += r;
	return r;
}

static int64_t io_seek(void *opaque, int64_t offset, int whence)
{
	(void)opaque;
	int64_t to;
	if (whence & AVSEEK_SIZE)
		return io.size;
	switch (whence & ~AVSEEK_FORCE) {
	case SEEK_SET: to = offset; break;
	case SEEK_CUR: to = io.pos + offset; break;
	case SEEK_END: to = io.size + offset; break;
	default: return AVERROR(EINVAL);
	}
	if (to < 0 || to > io.size)
		return AVERROR(EINVAL);
	io.pos = to;
	return to;
}

/* An error code for what went wrong, the reads and the memory first: a
 * failed read, the read bound or a failed allocation shows up in FFmpeg as
 * any error at all. */
static int fail(int code)
{
	if (io.failed)
		return EXIT_READ;
	if (io.over)
		return EXIT_BOUND;
	if (oom)
		return EXIT_INTERNAL;
	return code;
}

/* How the decoded picture is turned upright: transpose first, then flip
 * along the result's axes (the transpose, hflip and vflip of FFmpeg's
 * autorotation, fftools/ffmpeg_filter.c). */
struct orient {
	int transpose, flip_x, flip_y;
};

static int64_t iabs64(int64_t v) { return v < 0 ? -v : v; }

/* From a display matrix (16.16 fixed point), with integer comparisons
 * where FFmpeg takes atan2: the angle is the nearest of 0, 90, 180, 270. */
static struct orient from_matrix(const int32_t *m)
{
	struct orient o = {0, 0, 0};
	if (iabs64(m[0]) >= iabs64(m[1])) {
		if (m[0] >= 0) {
			o.flip_y = m[4] < 0;
		} else {
			o.flip_x = 1;
			o.flip_y = m[4] < 0;
		}
	} else if (m[1] > 0) { /* 90 */
		o.transpose = 1;
		if (m[3] <= 0)
			o.flip_y = 1; /* transpose=clock; else cclock_flip */
	} else { /* 270 */
		o.transpose = 1;
		if (m[3] < 0) {
			o.flip_x = 1; /* transpose=clock_flip */
			o.flip_y = 1;
		} else {
			o.flip_x = 1; /* transpose=cclock */
		}
	}
	return o;
}

static struct orient orientation(const AVStream *st, const AVFrame *f)
{
	struct orient none = {0, 0, 0};
	const AVPacketSideData *sd = av_packet_side_data_get(st->codecpar->coded_side_data,
		st->codecpar->nb_coded_side_data, AV_PKT_DATA_DISPLAYMATRIX);
	if (sd && sd->size >= 9 * 4)
		return from_matrix((const int32_t *)sd->data);
	const AVFrameSideData *fd = av_frame_get_side_data(f, AV_FRAME_DATA_DISPLAYMATRIX);
	if (fd && fd->size >= 9 * 4)
		return from_matrix((const int32_t *)fd->data);
	/* An older muxer's "rotate" tag: degrees clockwise. */
	const AVDictionaryEntry *e = av_dict_get(st->metadata, "rotate", NULL, 0);
	if (e) {
		long deg = strtol(e->value, NULL, 10) % 360;
		if (deg < 0)
			deg += 360;
		if (deg == 90)
			return (struct orient){1, 0, 1};
		if (deg == 180)
			return (struct orient){0, 1, 1};
		if (deg == 270)
			return (struct orient){1, 1, 0};
	}
	return none;
}

static int sws_space(enum AVColorSpace cs, int height)
{
	switch (cs) {
	case AVCOL_SPC_BT709: return SWS_CS_ITU709;
	case AVCOL_SPC_BT470BG:
	case AVCOL_SPC_SMPTE170M: return SWS_CS_ITU601;
	case AVCOL_SPC_FCC: return SWS_CS_FCC;
	case AVCOL_SPC_SMPTE240M: return SWS_CS_SMPTE240M;
	case AVCOL_SPC_BT2020_NCL:
	case AVCOL_SPC_BT2020_CL: return SWS_CS_BT2020;
	default:
		/* Unspecified: what players assume, HD is BT.709. */
		return height >= 720 ? SWS_CS_ITU709 : SWS_CS_ITU601;
	}
}

static int full_range(const AVFrame *f)
{
	switch (f->format) {
	case AV_PIX_FMT_YUVJ420P:
	case AV_PIX_FMT_YUVJ422P:
	case AV_PIX_FMT_YUVJ444P:
	case AV_PIX_FMT_YUVJ440P:
	case AV_PIX_FMT_YUVJ411P:
		return 1;
	default:
		return f->color_range == AVCOL_RANGE_JPEG;
	}
}

/* fit scales w×h down (never up) into box×box, keeping the aspect ratio. */
static void fit(int64_t w, int64_t h, int box, int *ow, int *oh)
{
	if (w >= h) {
		int64_t x = w < box ? w : box;
		int64_t y = (h * x + w / 2) / w;
		*ow = (int)x;
		*oh = (int)(y < 1 ? 1 : y);
	} else {
		int64_t y = h < box ? h : box;
		int64_t x = (w * y + h / 2) / h;
		*oh = (int)y;
		*ow = (int)(x < 1 ? 1 : x);
	}
}

/* convert scales frame f to RGBA that fits box×box upright. */
static int convert(const AVStream *st, const AVFrame *f, int box)
{
	if (f->width <= 0 || f->height <= 0)
		return EXIT_UNDECODABLE;
	if (f->width > DIM_MAX || f->height > DIM_MAX)
		return EXIT_BOUND;
	if (!sws_isSupportedInput(f->format))
		return EXIT_UNDECODABLE;

	struct orient o = orientation(st, f);
	/* The display size: the sample aspect ratio stretches the width. */
	int64_t dw = f->width, dh = f->height;
	AVRational sar = f->sample_aspect_ratio;
	if (sar.num <= 0 || sar.den <= 0)
		sar = st->codecpar->sample_aspect_ratio;
	if (sar.num > 0 && sar.den > 0 && sar.num != sar.den) {
		dw = (dw * sar.num + sar.den / 2) / sar.den;
		if (dw < 1)
			dw = 1;
		if (dw > DIM_MAX * 4)
			return EXIT_BOUND;
	}
	int sw, sh; /* scaled, before the orientation */
	if (o.transpose) {
		int ow, oh;
		fit(dh, dw, box, &ow, &oh);
		sw = oh;
		sh = ow;
	} else {
		fit(dw, dh, box, &sw, &sh);
	}

	struct SwsContext *sws = sws_getContext(f->width, f->height, f->format,
		sw, sh, AV_PIX_FMT_RGBA, SWS_FAST_BILINEAR, NULL, NULL, NULL);
	if (!sws)
		return EXIT_UNDECODABLE;
	const int *coef = sws_getCoefficients(sws_space(f->colorspace, f->height));
	sws_setColorspaceDetails(sws, coef, full_range(f),
		sws_getCoefficients(SWS_CS_DEFAULT), 1, 0, 1 << 16, 1 << 16);

	int stride = sw * 4;
	/* Room past the end for scalers that write a little beyond a line. */
	uint8_t *rgba = av_malloc((size_t)stride * sh + 64);
	if (!rgba) {
		sws_freeContext(sws);
		return EXIT_INTERNAL;
	}
	uint8_t *dst[4] = {rgba, NULL, NULL, NULL};
	int dst_stride[4] = {stride, 0, 0, 0};
	int r = sws_scale(sws, (const uint8_t *const *)f->data, f->linesize, 0, f->height, dst, dst_stride);
	sws_freeContext(sws);
	if (r != sh) {
		av_free(rgba);
		return EXIT_UNDECODABLE;
	}

	int ow = o.transpose ? sh : sw, oh = o.transpose ? sw : sh;
	uint8_t *out = malloc((size_t)ow * oh * 4);
	if (!out) {
		av_free(rgba);
		return EXIT_INTERNAL;
	}
	const uint32_t *src = (const uint32_t *)rgba;
	uint32_t *dp = (uint32_t *)out;
	for (int y = 0; y < oh; y++) {
		for (int x = 0; x < ow; x++) {
			int u = o.transpose ? y : x, v = o.transpose ? x : y;
			int sx = o.flip_x ? sw - 1 - u : u;
			int sy = o.flip_y ? sh - 1 - v : v;
			dp[(size_t)y * ow + x] = src[(size_t)sy * sw + sx];
		}
	}
	av_free(rgba);
	out_buf = out;
	out_width = ow;
	out_height = oh;
	out_size = ow * oh * 4;
	return EXIT_OK;
}

/* A frame is good when the decoder vouches for it. */
static int good(const AVFrame *f)
{
	return !(f->flags & AV_FRAME_FLAG_CORRUPT) && f->decode_error_flags == 0;
}

/* decode reads packets of stream idx from where the demuxer is until the
 * decoder gives one good frame (0), or until it can't (an exit code). */
static int decode(AVFormatContext *fmt, AVCodecContext *dec, int idx, AVPacket *pkt, AVFrame *frame)
{
	int packets = 0, draining = 0;
	for (;;) {
		int r = avcodec_receive_frame(dec, frame);
		if (r == 0) {
			if (good(frame))
				return 0;
			av_frame_unref(frame);
			continue;
		}
		if (r == AVERROR_EOF)
			return fail(EXIT_UNDECODABLE);
		if (r != AVERROR(EAGAIN))
			return fail(r == AVERROR(ENOMEM) ? EXIT_INTERNAL : EXIT_UNDECODABLE);
		if (draining)
			return fail(EXIT_UNDECODABLE);
		if (packets >= PACKETS_MAX)
			return fail(EXIT_UNDECODABLE);

		r = av_read_frame(fmt, pkt);
		if (r == AVERROR_EOF) {
			draining = 1;
			if (avcodec_send_packet(dec, NULL) < 0)
				return fail(EXIT_UNDECODABLE);
			continue;
		}
		if (r < 0)
			return fail(r == AVERROR(ENOMEM) ? EXIT_INTERNAL : EXIT_CONTAINER);
		if (pkt->stream_index != idx) {
			av_packet_unref(pkt);
			continue;
		}
		packets++;
		r = avcodec_send_packet(dec, pkt);
		av_packet_unref(pkt);
		if (r == AVERROR(ENOMEM))
			return fail(EXIT_INTERNAL);
		/* A packet the decoder refuses is skipped: the next may do. */
	}
}

static int open_decoder(const AVStream *st, const AVCodec *codec, AVCodecContext **out)
{
	AVCodecContext *dec = avcodec_alloc_context3(codec);
	if (!dec)
		return EXIT_INTERNAL;
	if (avcodec_parameters_to_context(dec, st->codecpar) < 0) {
		avcodec_free_context(&dec);
		return EXIT_UNDECODABLE;
	}
	dec->thread_count = 1;
	dec->max_pixels = (int64_t)DIM_MAX * DIM_MAX;
	dec->pkt_timebase = st->time_base;
	if (avcodec_open2(dec, codec, NULL) < 0) {
		avcodec_free_context(&dec);
		return fail(EXIT_UNDECODABLE);
	}
	*out = dec;
	return 0;
}

int thumb(int box)
{
	free(out_buf);
	out_buf = NULL;
	out_size = out_width = out_height = 0;
	if (box < 1 || box > BOX_MAX)
		return EXIT_INTERNAL;
	av_log_set_level(AV_LOG_QUIET);

	memset(&io, 0, sizeof io);
	oom = 0;
	io.size = ferry_size();
	if (io.size < 0)
		return EXIT_READ;

	int code = EXIT_INTERNAL;
	AVFormatContext *fmt = NULL;
	AVCodecContext *dec = NULL;
	AVPacket *pkt = NULL;
	AVFrame *frame = NULL;
	uint8_t *buf = av_malloc(IO_BUFFER);
	AVIOContext *avio = buf ? avio_alloc_context(buf, IO_BUFFER, 0, NULL, io_read, NULL, io_seek) : NULL;
	if (!avio) {
		av_free(buf);
		return EXIT_INTERNAL;
	}
	fmt = avformat_alloc_context();
	if (!fmt)
		goto out;
	fmt->pb = avio;
	fmt->flags |= AVFMT_FLAG_CUSTOM_IO;
	if (avformat_open_input(&fmt, NULL, NULL, NULL) < 0) {
		/* avformat_open_input frees fmt on failure. */
		code = fail(EXIT_CONTAINER);
		goto out;
	}

	const AVCodec *codec = NULL;
	int idx = av_find_best_stream(fmt, AVMEDIA_TYPE_VIDEO, -1, -1, &codec, 0);
	if (idx == AVERROR_STREAM_NOT_FOUND ||
	    (idx >= 0 && (fmt->streams[idx]->disposition & AV_DISPOSITION_ATTACHED_PIC))) {
		code = fail(EXIT_NO_VIDEO);
		goto out;
	}
	if (idx < 0 || !codec) {
		code = fail(EXIT_UNDECODABLE);
		goto out;
	}
	AVStream *st = fmt->streams[idx];
	if (st->codecpar->width > DIM_MAX || st->codecpar->height > DIM_MAX) {
		code = EXIT_BOUND;
		goto out;
	}
	for (unsigned i = 0; i < fmt->nb_streams; i++)
		fmt->streams[i]->discard = (int)i == idx ? AVDISCARD_DEFAULT : AVDISCARD_ALL;

	if ((code = open_decoder(st, codec, &dec)) != 0)
		goto out;
	pkt = av_packet_alloc();
	frame = av_frame_alloc();
	if (!pkt || !frame) {
		code = EXIT_INTERNAL;
		goto out;
	}

	/* A tenth into the video, at the keyframe before it; in stream ticks. */
	int64_t duration = st->duration;
	int64_t start = st->start_time == AV_NOPTS_VALUE ? 0 : st->start_time;
	if (duration == AV_NOPTS_VALUE || duration <= 0) {
		duration = fmt->duration > 0 ? av_rescale_q(fmt->duration, AV_TIME_BASE_Q, st->time_base) : 0;
	}
	int sought = duration > 0 && av_seek_frame(fmt, idx, start + duration / 10, AVSEEK_FLAG_BACKWARD) >= 0;
	if (sought) {
		code = decode(fmt, dec, idx, pkt, frame);
		if (code == EXIT_READ || code == EXIT_BOUND || code == EXIT_INTERNAL)
			goto out;
	}
	if (!sought || code != 0) {
		/* From the start: the seek failed (nothing has been read past the
		 * header then), or nothing after it decoded. */
		if (sought) {
			av_frame_unref(frame);
			avcodec_free_context(&dec);
			if ((code = open_decoder(st, codec, &dec)) != 0)
				goto out;
			if (av_seek_frame(fmt, idx, start, AVSEEK_FLAG_BACKWARD) < 0) {
				code = fail(EXIT_UNDECODABLE);
				goto out;
			}
		}
		code = decode(fmt, dec, idx, pkt, frame);
		if (code != 0)
			goto out;
	}
	code = convert(st, frame, box);

out:
	av_frame_free(&frame);
	av_packet_free(&pkt);
	avcodec_free_context(&dec);
	avformat_close_input(&fmt);
	if (avio) {
		av_freep(&avio->buffer);
		avio_context_free(&avio);
	}
	if (code != EXIT_OK) {
		code = fail(code);
		free(out_buf);
		out_buf = NULL;
		out_size = out_width = out_height = 0;
	}
	return code;
}
