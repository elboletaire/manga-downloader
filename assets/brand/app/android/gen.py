#!/usr/bin/env python3
"""Converts the adaptive icon's SVG layers to the vector drawables in drawable/.

    python3 assets/brand/app/android/gen.py          # rewrite drawable/*.xml
    python3 assets/brand/app/android/gen.py --check  # exit 1 if they are stale

Standard library only. It knows the SVG these three layers use, not SVG in general:
paths, ellipses, circles, one group transform (translate and uniform scale) and a
full-canvas rect with a linear gradient. Anything else stops it with an error.
"""
import os
import re
import sys
import xml.etree.ElementTree as ET

HERE = os.path.dirname(os.path.abspath(__file__))
SVG = '{http://www.w3.org/2000/svg}'
LAYERS = ('foreground', 'monochrome', 'background')

HEAD = '''<?xml version="1.0" encoding="utf-8"?>
<!-- Generated from assets/brand/app/android/{src}; edit the SVG and convert again. -->
<vector xmlns:android="http://schemas.android.com/apk/res/android"{extra}
    android:width="{w}dp"
    android:height="{h}dp"
    android:viewportWidth="{w}"
    android:viewportHeight="{h}">
'''


def num(v):
    return f'{float(v):.4f}'.rstrip('0').rstrip('.')


def ellipse(cx, cy, rx, ry):
    cx, cy, rx, ry = float(cx), float(cy), float(rx), float(ry)
    return (f'M{num(cx - rx)} {num(cy)}a{num(rx)} {num(ry)} 0 1 0 {num(2 * rx)} 0'
            f'a{num(rx)} {num(ry)} 0 1 0 {num(-2 * rx)} 0Z')


def shape(e):
    """The path data of a path, ellipse or circle."""
    tag = e.tag.replace(SVG, '')
    if tag == 'path':
        return e.get('d')
    if tag == 'ellipse':
        return ellipse(e.get('cx'), e.get('cy'), e.get('rx'), e.get('ry'))
    if tag == 'circle':
        return ellipse(e.get('cx'), e.get('cy'), e.get('r'), e.get('r'))
    sys.exit(f'gen.py: <{tag}> is not supported')


def transform(text):
    """A list of translate() and uniform scale() as (scale, x, y)."""
    s, x, y = 1.0, 0.0, 0.0
    for name, args in re.findall(r'(\w+)\(([^)]*)\)', text):
        a = [float(v) for v in re.split(r'[\s,]+', args.strip())]
        if name == 'translate':
            x, y = x + s * a[0], y + s * (a[1] if len(a) > 1 else 0)
        elif name == 'scale' and len(a) == 1:
            s *= a[0]
        else:
            sys.exit(f'gen.py: transform {name}({args}) is not supported')
    return s, x, y


def path(e, data, color):
    """One <path> of the drawable, with e's paint. color replaces every paint when set."""
    fill, stroke = e.get('fill'), e.get('stroke')
    if fill is None and stroke is None:
        sys.exit('gen.py: an element has neither fill nor stroke')
    # A stroked path without a fill is a line here (SVG would fill it black).
    if fill in (None, 'none'):
        fill = None
    attrs = [f'android:pathData="{data}"']
    if fill:
        attrs.append(f'android:fillColor="{color or fill}"')
    if e.get('fill-rule') == 'evenodd':
        attrs.append('android:fillType="evenOdd"')
    if stroke and stroke != 'none':
        attrs.append(f'android:strokeColor="{color or stroke}"')
        attrs.append(f'android:strokeWidth="{e.get("stroke-width", "1")}"')
        if e.get('stroke-linecap'):
            attrs.append(f'android:strokeLineCap="{e.get("stroke-linecap")}"')
        if e.get('stroke-linejoin'):
            attrs.append(f'android:strokeLineJoin="{e.get("stroke-linejoin")}"')
    return '        <path\n' + '\n'.join(f'            {a}' for a in attrs) + ' />\n'


def artwork(root, color):
    """A layer that is one transformed group of shapes."""
    groups = list(root)
    if len(groups) != 1 or groups[0].tag != SVG + 'g' or not groups[0].get('transform'):
        sys.exit('gen.py: expected one <g transform> holding the artwork')
    s, x, y = transform(groups[0].get('transform'))
    out = f'''    <group
        android:scaleX="{num(s)}"
        android:scaleY="{num(s)}"
        android:translateX="{num(round(x, 4))}"
        android:translateY="{num(round(y, 4))}">
'''
    for e in groups[0]:
        if e.tag == SVG + 'g':  # shapes sharing a paint become one path
            out += path(e, ''.join(shape(c) for c in e), color)
        else:
            out += path(e, shape(e), color)
    return out + '    </group>\n'


def gradient(root, w, h):
    """A layer that is a canvas-sized rect filled with a linear gradient."""
    rect = root.find(SVG + 'rect')
    grad = root.find(f'{SVG}defs/{SVG}linearGradient')
    if rect is None or grad is None or len(root) != 2:
        sys.exit('gen.py: expected <defs> with a linearGradient and one <rect>')
    if (rect.get('width'), rect.get('height')) != (w, h) or rect.get('fill') != f'url(#{grad.get("id")})':
        sys.exit('gen.py: the rect must cover the canvas and use the gradient')
    # The gradient's 0-1 coordinates are fractions of the rect, which is the canvas.
    x1, y1, x2, y2 = (num(float(grad.get(k, d)) * float(size)) for k, d, size in
                      (('x1', 0, w), ('y1', 0, h), ('x2', 1, w), ('y2', 0, h)))
    items = ''.join(
        f'                <item android:offset="{s.get("offset")}" android:color="#FF{s.get("stop-color")[1:]}" />\n'
        for s in grad)
    return f'''    <path android:pathData="M0 0H{w}V{h}H0Z">
        <aapt:attr name="android:fillColor">
            <gradient
                android:type="linear"
                android:startX="{x1}"
                android:startY="{y1}"
                android:endX="{x2}"
                android:endY="{y2}">
{items}            </gradient>
        </aapt:attr>
    </path>
'''


def convert(layer):
    src = f'ic_launcher_{layer}.svg'
    root = ET.parse(os.path.join(HERE, src)).getroot()
    _, _, w, h = root.get('viewBox').split()
    if layer == 'background':
        extra, body = '\n    xmlns:aapt="http://schemas.android.com/aapt"', gradient(root, w, h)
    else:
        # The launcher uses only the monochrome layer's alpha, so it is written in opaque black.
        extra, body = '', artwork(root, '#FF000000' if layer == 'monochrome' else None)
    return HEAD.format(src=src, extra=extra, w=w, h=h) + body + '</vector>\n'


def main():
    check = sys.argv[1:] == ['--check']
    if sys.argv[1:] and not check:
        sys.exit(__doc__)
    stale = False
    for layer in LAYERS:
        out = os.path.join(HERE, 'drawable', f'ic_launcher_{layer}.xml')
        text = convert(layer)
        if check:
            if not os.path.exists(out) or open(out, encoding='utf-8').read() != text:
                print(f'stale: {out}')
                stale = True
            continue
        os.makedirs(os.path.dirname(out), exist_ok=True)
        with open(out, 'w', encoding='utf-8') as f:
            f.write(text)
        print(f'wrote {out}')
    sys.exit(1 if stale else 0)


if __name__ == '__main__':
    main()
