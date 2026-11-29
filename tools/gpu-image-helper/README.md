# Optional GPU image helper (Windows)

`bridge.py` runs as a persistent local child process. It decodes opaque lossy
WebP on CPU using NVIDIA nvImageCodec's native OpenCV decoder, then encodes
JPEG with its explicitly selected `nvjpeg_cuda_encoder` on the NVIDIA GPU.
No network access, resizing, cropping, or image path input is used.

The Go application finds `gpu-image-helper/gpu-image-helper.exe` beside its
own executable. It starts up to the selected GPU worker count (four by default) and sends batches of up to
eight images, limited by an estimated 2 GiB of temporary image memory per
batch. Parallel chapter preparation keeps these helpers busy in bundle mode.
Helpers exit when the parent closes their input pipe. Windows child windows
are hidden. Output quality follows the existing JPEG-quality option.

The binary pipe protocol uses little-endian integers. Request: `MGPU`, u32
quality, u32 image count, then u32 length + encoded WebP bytes per image.
Response: `MGPU`, u32 count, then u32 length + JPEG bytes per image. An empty
result requests CPU fallback. The Go caller checks JPEG signatures and exact
source dimensions. A failed helper, malformed result or 30-second timeout
falls back to the established CPU path. Transparent/lossless WebP, AVIF and
other formats keep the CPU path. JPEG encoders can produce different bytes
and file sizes at the same nominal quality; this is not a lossless conversion.

CPU preparation uses up to four concurrent conversions across all chapter
workers. It limits estimated temporary conversion storage to 768 MiB;
oversized images run alone. Original downloaded bytes and prepared output
bytes are additional to this estimate.

## Build

Use 64-bit Python 3.12, the pinned packages in `requirements.txt`, and
PyInstaller's `--onedir --console` mode. The helper needs no system Python
after packaging. Include the `nvidia.nvimgcodec.nvimgcodec_impl` extension,
NumPy, `nvimgcodec_0.dll`, `extensions/nvjpeg_ext_0.dll`,
`extensions/opencv_ext_0.dll`, and `nvidia/cu13/bin/x86_64/nvjpeg64_13.dll`.
Preserve their Python-package-relative directories under `_internal`, and
include the dependency licenses. The NVIDIA display driver is still required.

## Local validation

On an RTX 5070 / Ryzen 7 5800X3D, the same 32 strips took approximately
0.82 s with one persistent GPU helper, 0.53 s with two, and 0.41 s with four,
excluding startup. The native helper's initial startup is about one second.
Times include IPC and image transfer. These are preparation-only timings,
not a promise of total download speed. A real 24-chapter PDF smoke test
completed in 6.5 s including download and output creation in that run.

An independent PDF renderer verified 32 full-resolution pages, four chapter
bookmarks, and image order. Sampled RGB PSNR against source WebP was at least
43.2 dB at JPEG quality 90. An image strip was rendered for visual inspection.

For local tests, set `PREPARATION_GPU_HELPER` to the packaged executable and
`PREPARATION_BENCH_DIR` to eight WebP fixtures in `work/`. Run
`go test -tags nodynamic ./packer -run TestGPURealBundleEndToEnd -v` or
`go test -tags nodynamic ./packer -run '^$' -bench BenchmarkGPUPreparationInstances -benchtime=3x`.

### GPU worker count

GPU workers defaults to 4. The desktop Options panel offers 4 and 8, plus a custom whole number from 1 to 64. The choice is saved and applies to the next download. The CLI uses `--gpu-workers N`. This controls both GPU helper processes and parallel chapter preparation. Larger counts consume more RAM and GPU memory and can be slower. Unsupported images retain the bounded CPU fallback.

Helpers persist only within an active download run. The last active run closes and reaps the pool on success, cancellation or error. The shared download flow then forces collection and returns unused Go heap memory to the OS. This addresses memory retained after completion; peak memory during a large bundle is unchanged.

Image processing offers CPU and GPU modes. CPU skips GPU helper initialization and uses the bounded CPU conversion pipeline. GPU remains the default and accelerates supported JPEG encoding, while WebP decoding uses the CPU. CLI: `--cpu-only`. Worker presets are 4 and 8, with a custom field. Excessive workers may exhaust RAM or GPU memory and crash the app or system.
