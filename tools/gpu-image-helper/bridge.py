"""Local binary-pipe bridge: CPU WebP decoding + CUDA JPEG encoding.

No network, resizing, cropping, or file-path input. The Go caller only sends
opaque WebP images. A failed item is returned empty for the Go CPU fallback.
"""
import os
import sys
import struct
from pathlib import Path

# Keep native library diagnostics away from the binary response pipe.
output = os.fdopen(os.dup(sys.stdout.fileno()), "wb", buffering=0)
os.dup2(sys.stderr.fileno(), sys.stdout.fileno())
sys.stdout = sys.stderr
root = Path(getattr(sys, "_MEIPASS", Path(__file__).resolve().parent))
dll_dirs = []
if os.name == "nt":
    for p in (root / "nvidia/nvimgcodec", root / "nvidia/nvimgcodec/extensions", root / "nvidia/cu13/bin/x86_64"):
        if p.is_dir():
            dll_dirs.append(os.add_dll_directory(str(p)))

from nvidia import nvimgcodec as nv

decoder = nv.Decoder(device_id=0, max_num_cpu_threads=4,
    backends=[nv.Backend(nv.BackendKind.CPU_ONLY)], decoder_ids=["opencv_webp_decoder"])
encoder = nv.Encoder(device_id=0, max_num_cpu_threads=4,
    backends=[nv.Backend(nv.BackendKind.HYBRID_CPU_GPU)], encoder_ids=["nvjpeg_cuda_encoder"])
decode_params = nv.DecodeParams(apply_exif_orientation=False)

def read_exact(n):
    data = bytearray()
    while len(data) < n:
        part = sys.stdin.buffer.read(n - len(data))
        if not part:
            raise EOFError
        data.extend(part)
    return bytes(data)

try:
    while True:
        magic, quality, count = struct.unpack("<4sII", read_exact(12))
        if magic != b"MGPU" or not 1 <= quality <= 100 or not 1 <= count <= 8:
            raise ValueError("invalid request")
        payload = []
        for _ in range(count):
            length, = struct.unpack("<I", read_exact(4))
            if not 0 < length <= 64 * 1024 * 1024:
                raise ValueError("invalid image length")
            payload.append(read_exact(length))
        result = [b""] * count
        try:
            images = decoder.decode(payload, params=decode_params)
            if all(im is not None for im in images):
                params = nv.EncodeParams(quality_type=nv.QualityType.QUALITY,
                    quality_value=quality, chroma_subsampling=nv.ChromaSubsampling.CSS_420)
                encoded = encoder.encode(images, "jpeg", params=params)
                result = [memoryview(im).tobytes() if im is not None else b"" for im in encoded]
        except Exception as error:
            print("GPU batch failed:", error, file=sys.stderr)
        output.write(struct.pack("<4sI", b"MGPU", count))
        for data in result:
            output.write(struct.pack("<I", len(data)))
            output.write(data)
except EOFError:
    pass
finally:
    del encoder
    del decoder
    output.close()
