# Crops the 2054x1444 captures to the README's 2000x1390, keeping the shadow
# around the window (85 px at the sides, 56 above, 114 below).
#
# usage: python3 crop.py RAW_DIR OUT_DIR
import glob
import os
import sys

from PIL import Image

src, out = sys.argv[1], sys.argv[2]
os.makedirs(out, exist_ok=True)
for f in sorted(glob.glob(os.path.join(src, '*.png'))):
    im = Image.open(f)
    # 03's popup opens upwards for a language low in the list (es, ja), and its
    # shadow above the window makes the capture taller: the extra is all on top
    w, h = im.size
    assert w == 2054 and h >= 1444, (f, im.size)
    top = 20 + h - 1444
    im.crop((27, top, 2027, top + 1390)).save(os.path.join(out, os.path.basename(f)))
