# Test videos

Small clips for the video thumbnails' tests (internal/preview). They are
synthetic and ferry's own: GStreamer's test pattern (`videotestsrc
pattern=smpte`, colour bars) and test tone, no footage from anywhere. Each
is made by the commands below (GStreamer 1.x with x264, vpx and libav).

    SRC="videotestsrc num-buffers=60 pattern=smpte ! video/x-raw,width=320,height=180,framerate=30/1"
    gst-launch-1.0 -q $SRC ! x264enc key-int-max=30 bitrate=120 ! video/x-h264,profile=main ! mp4mux faststart=true ! filesink location=landscape.mp4
    gst-launch-1.0 -q $SRC ! x264enc key-int-max=30 bitrate=120 ! video/x-h264,profile=main ! mp4mux faststart=false ! filesink location=late-moov.mp4
    gst-launch-1.0 -q $SRC ! vp9enc deadline=1 keyframe-max-dist=30 target-bitrate=200000 ! webmmux ! filesink location=clip.webm
    gst-launch-1.0 -q audiotestsrc num-buffers=40 ! audio/x-raw,rate=44100,channels=1 ! avenc_aac bitrate=64000 ! mp4mux faststart=true ! filesink location=sound.m4a
    head -c 800 landscape.mp4 > broken.mp4

`portrait.mp4` is `landscape.mp4` with the video track's `tkhd` matrix set
to a 90° rotation (`0 1 0 / -1 0 0 / 0 0 1` in 16.16, as a phone held
upright writes it), so that its upright thumbnail is portrait:

    python3 mp4patch.py rotate landscape.mp4 portrait.mp4 90

| file | what | exit code | box 640 | box 160 |
|---|---|---|---|---|
| landscape.mp4 | H.264, 320×180, 2 s, `moov` first | 0 | 320×180 | 160×90 |
| portrait.mp4 | the same, 90° display matrix | 0 | 180×320 | 90×160 |
| late-moov.mp4 | H.264, 320×180, 2 s, `moov` at the end | 0 | 320×180 | 160×90 |
| clip.webm | VP9, 320×180, 2 s | 0 | 320×180 | 160×90 |
| sound.m4a | AAC only | 2 | – | – |
| broken.mp4 | `landscape.mp4` cut inside its `moov` | 4 | – | – |

The thumbnail is never larger than the video: at box 640 it is the video's
own size.
