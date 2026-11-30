"""mp4patch.py rotate SRC DST DEG [mirror]: sets the first video tkhd's matrix.
mp4patch.py garble SRC DST: overwrites mdat's payload with random bytes."""
import os, struct, sys

CONTAINERS = {b'moov', b'trak', b'mdia', b'minf', b'stbl', b'edts', b'udta'}

def boxes(buf, start, end):
    p = start
    while p + 8 <= end:
        size, typ = struct.unpack('>I4s', buf[p:p + 8])
        hdr = 8
        if size == 1:
            size = struct.unpack('>Q', buf[p + 8:p + 16])[0]; hdr = 16
        elif size == 0:
            size = end - p
        yield p, hdr, size, typ
        p += size

def find(buf, start, end, want, out):
    for p, hdr, size, typ in boxes(buf, start, end):
        if typ == want:
            out.append((p, hdr, size))
        if typ in CONTAINERS:
            find(buf, p + hdr, p + size, want, out)

def main():
    cmd, src, dst = sys.argv[1:4]
    buf = bytearray(open(src, 'rb').read())
    if cmd == 'rotate':
        deg = int(sys.argv[4]); mirror = len(sys.argv) > 5
        one, neg = 0x10000, -0x10000
        a, b, c, d = {0: (one, 0, 0, one), 90: (0, one, neg, 0), 180: (neg, 0, 0, neg), 270: (0, neg, one, 0)}[deg]
        if mirror:
            a, c = -a, -c
        t = []
        find(buf, 0, len(buf), b'tkhd', t)
        p, hdr, size = t[0]
        ver = buf[p + hdr]
        off = p + hdr + 4 + (32 if ver == 1 else 20) + 8 + 8
        struct.pack_into('>9i', buf, off, a, b, 0, c, d, 0, 0, 0, 0x40000000)
    elif cmd == 'garble':
        t = []
        find(buf, 0, len(buf), b'mdat', t)
        p, hdr, size = t[0]
        buf[p + hdr:p + size] = os.urandom(size - hdr)
    open(dst, 'wb').write(buf)

main()
