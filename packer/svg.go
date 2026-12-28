// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	xdraw "golang.org/x/image/draw"

	"github.com/elboletaire/manga-downloader/packer/imgfmt"
)

const (
	svgNamespace   = "http://www.w3.org/2000/svg"
	xlinkNamespace = "http://www.w3.org/1999/xlink"
	xmlNamespace   = "http://www.w3.org/XML/1998/namespace"
)

// Guards, checked before anything is allocated. The canvas is 4 bytes a pixel
// (160 MB at the cap) and the tiles up to 8 (AVIF decodes to RGBA64), so about
// 320 MB; CatmullRom scaling also needs 32 bytes an entry of temporary buffer.
const (
	svgMaxSide     = 65535 // JPEG's own limit on each side
	svgMaxPixels   = 40_000_000
	svgMaxElements = 256 // image and use elements
	svgMaxNodes    = 10_000
	svgMaxDepth    = 32
	// svgMaxScaleWork picks the scaler: above it a scaled box times its tile's
	// side would need a CatmullRom buffer of 32 bytes an entry (160 MB at the cap)
	svgMaxScaleWork = svgMaxPixels / 8
	// svgMaxPainted caps the box area painted over all images, so repeated
	// draws can't keep the packer busy
	svgMaxPainted = 4 * svgMaxPixels
	// svgMaxCoord bounds the canvas coordinates of a placed image, so the
	// conversion to int can't overflow; anything past it isn't on the canvas
	svgMaxCoord = 4 * svgMaxSide
)

// svgAttrs lists the attributes each element may carry. Any other is an error
// rather than ignored, since ignoring it would draw the page differently.
var svgAttrs = map[string][]string{
	"svg":   {"version", "baseProfile", "id", "xml:space", "width", "height", "viewBox", "preserveAspectRatio"},
	"image": {"id", "x", "y", "width", "height", "href", "xlink:href", "preserveAspectRatio"},
	"use":   {"id", "href", "xlink:href", "x", "y", "width", "height"},
	"g":     {"id"},
	"defs":  {"id"},
}

// svgTileFormats are the formats an embedded image may be; a nested SVG is
// refused, so the rendering never recurses.
var svgTileFormats = []string{"avif", "webp", "png", "jpg", "gif"}

// rasterizeSVG flattens an SVG page of embedded raster images into one JPEG at
// the given quality. Anything outside the subset is an error, so the caller
// keeps the original page rather than a wrong one; nothing is fetched.
func rasterizeSVG(data []byte, quality int) ([]byte, error) {
	canvas, err := renderSVG(data)
	if err != nil {
		return nil, err
	}

	buf := &bytes.Buffer{}
	if err := jpeg.Encode(buf, canvas, &jpeg.Options{Quality: quality}); err != nil {
		return nil, fmt.Errorf("encoding jpeg: %w", err)
	}
	return buf.Bytes(), nil
}

// renderSVG paints an SVG page of embedded raster images onto a white canvas
// at the page's size, which rasterizeSVG encodes and a page join draws as is.
func renderSVG(data []byte) (*image.RGBA, error) {
	root, err := parseSVG(data)
	if err != nil {
		return nil, err
	}

	ids := map[string]*svgNode{}
	var uses []*svgNode
	elements := 0
	err = walkSVG(root, func(n *svgNode) error {
		switch n.name {
		case "image":
			elements++
			if id := n.attrs["id"]; id != "" {
				if ids[id] != nil {
					return fmt.Errorf("duplicate image id %q", id)
				}
				ids[id] = n
			}
		case "use":
			elements++
			uses = append(uses, n)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if elements > svgMaxElements {
		return nil, fmt.Errorf("%d image and use elements, the limit is %d", elements, svgMaxElements)
	}
	for _, u := range uses {
		id, ok := strings.CutPrefix(hrefOf(u), "#")
		if !ok || ids[id] == nil {
			return nil, fmt.Errorf("use href %q does not name an image", hrefOf(u))
		}
	}

	view, err := newSVGView(root)
	if err != nil {
		return nil, err
	}

	r := &svgRaster{view: view, ids: ids, tiles: map[*svgNode]image.Image{}}
	canvas := image.NewRGBA(view.canvas)
	draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)
	if err := r.paint(root, canvas); err != nil {
		return nil, err
	}
	if len(r.tiles) == 0 {
		return nil, errors.New("no raster images")
	}
	return canvas, nil
}

// svgNode is an element of the subset: its name, its attributes keyed as
// attrName spells them, and its children. Skipped elements aren't kept.
type svgNode struct {
	name     string
	attrs    map[string]string
	children []*svgNode
}

// parseSVG reads the document into a tree of the subset's elements. Processing
// instructions, comments and directives are skipped, which with the strict
// decoder means no entity is expanded and no DTD is read.
func parseSVG(data []byte) (*svgNode, error) {
	p := &svgParser{d: xml.NewDecoder(bytes.NewReader(data))}
	for {
		tok, err := p.d.Token()
		if err != nil {
			return nil, fmt.Errorf("reading the svg: %w", err)
		}
		if start, ok := tok.(xml.StartElement); ok {
			if start.Name.Space != svgNamespace || start.Name.Local != "svg" {
				return nil, fmt.Errorf("root element is <%s>, not an svg", start.Name.Local)
			}
			return p.element(start, true, 0)
		}
	}
}

// svgParser counts the elements it reads, so the node cap holds for the page.
type svgParser struct {
	d     *xml.Decoder
	nodes int
}

// element reads start and its content, validating each element and attribute,
// at the given depth below the root. It returns nil for title, desc and
// metadata, whose content is skipped unread.
func (p *svgParser) element(start xml.StartElement, root bool, depth int) (*svgNode, error) {
	if start.Name.Space != svgNamespace {
		return nil, fmt.Errorf("element <%s> is not in the SVG namespace", start.Name.Local)
	}
	name := start.Name.Local
	switch name {
	case "title", "desc", "metadata":
		return nil, p.d.Skip()
	case "svg":
		if !root {
			return nil, errors.New("nested <svg> is not supported")
		}
	case "image", "use", "defs", "g":
	default:
		return nil, fmt.Errorf("unsupported element <%s>", name)
	}
	if depth > svgMaxDepth {
		return nil, fmt.Errorf("elements nested deeper than %d", svgMaxDepth)
	}
	if p.nodes++; p.nodes > svgMaxNodes {
		return nil, fmt.Errorf("more than %d elements", svgMaxNodes)
	}

	node := &svgNode{name: name, attrs: make(map[string]string, len(start.Attr))}
	for _, a := range start.Attr {
		key := attrName(a)
		if !attrAllowed(name, key) {
			return nil, fmt.Errorf("unsupported attribute %q on <%s>", key, name)
		}
		node.attrs[key] = a.Value
	}

	for {
		tok, err := p.d.Token()
		if err != nil {
			return nil, fmt.Errorf("reading the svg: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if name == "image" || name == "use" {
				return nil, fmt.Errorf("<%s> can't have children", name)
			}
			child, err := p.element(t, false, depth+1)
			if err != nil {
				return nil, err
			}
			if child != nil {
				node.children = append(node.children, child)
			}
		case xml.EndElement:
			return node, nil
		}
	}
}

// attrName spells an attribute the way svgAttrs does: its plain name, or its
// namespace as the prefix it's usually written with.
func attrName(a xml.Attr) string {
	switch a.Name.Space {
	case "":
		return a.Name.Local
	case "xmlns":
		return "xmlns:" + a.Name.Local
	case xlinkNamespace:
		return "xlink:" + a.Name.Local
	case xmlNamespace:
		return "xml:" + a.Name.Local
	}
	return a.Name.Space + ":" + a.Name.Local
}

// attrAllowed reports whether element may carry the attribute named attr.
func attrAllowed(element, attr string) bool {
	if element == "svg" && (attr == "xmlns" || strings.HasPrefix(attr, "xmlns:")) {
		return true
	}
	return slices.Contains(svgAttrs[element], attr)
}

// walkSVG calls fn on every element below n, in document order.
func walkSVG(n *svgNode, fn func(*svgNode) error) error {
	for _, child := range n.children {
		if err := fn(child); err != nil {
			return err
		}
		if err := walkSVG(child, fn); err != nil {
			return err
		}
	}
	return nil
}

// hrefOf returns an image or use element's href, which wins over xlink:href.
func hrefOf(n *svgNode) string {
	if href, ok := n.attrs["href"]; ok {
		return href
	}
	return n.attrs["xlink:href"]
}

// number parses a unitless or px length, the only units the subset takes.
// NaN and infinities are refused, so they can't reach the coordinates.
func number(s string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(s), "px"), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%q is not a length in px", s)
	}
	return v, nil
}

// attrNumber reads a number attribute, or def when it's absent.
func attrNumber(n *svgNode, attr string, def float64) (float64, error) {
	s, ok := n.attrs[attr]
	if !ok {
		return def, nil
	}
	v, err := number(s)
	if err != nil {
		return 0, fmt.Errorf("<%s> %s: %w", n.name, attr, err)
	}
	return v, nil
}

// svgView maps the document's user units onto the canvas's pixels.
type svgView struct {
	canvas     image.Rectangle
	minX, minY float64
	sx, sy     float64
}

// newSVGView sizes the canvas from the root's width and height, or from its
// viewBox when those are missing or relative, and refuses a viewBox whose
// aspect ratio the canvas doesn't keep, as letterboxing isn't drawn.
func newSVGView(root *svgNode) (svgView, error) {
	var view svgView
	var vbW, vbH float64
	vb, hasViewBox := root.attrs["viewBox"]
	if hasViewBox {
		fields := strings.FieldsFunc(vb, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
		if len(fields) != 4 {
			return view, fmt.Errorf("viewBox %q needs four numbers", vb)
		}
		nums := make([]float64, 4)
		for i, f := range fields {
			v, err := number(f)
			if err != nil {
				return view, fmt.Errorf("viewBox: %w", err)
			}
			nums[i] = v
		}
		view.minX, view.minY, vbW, vbH = nums[0], nums[1], nums[2], nums[3]
		if !(vbW > 0 && vbH > 0) {
			return view, fmt.Errorf("viewBox %q has no area", vb)
		}
	}

	w, hasW := root.attrs["width"]
	h, hasH := root.attrs["height"]
	var width, height float64
	switch {
	case hasW && hasH && !strings.HasSuffix(w, "%") && !strings.HasSuffix(h, "%"):
		var err error
		if width, err = number(w); err != nil {
			return view, fmt.Errorf("<svg> width: %w", err)
		}
		if height, err = number(h); err != nil {
			return view, fmt.Errorf("<svg> height: %w", err)
		}
	case hasViewBox:
		width, height = vbW, vbH
	default:
		return view, errors.New("svg has neither a width and height nor a viewBox")
	}

	wp, hp := math.Round(width), math.Round(height)
	if wp < 1 || hp < 1 || wp > svgMaxSide || hp > svgMaxSide {
		return view, fmt.Errorf("canvas of %gx%g px, each side must be 1 to %d", width, height, svgMaxSide)
	}
	// compared by division, so the product can't overflow an int
	if wp > svgMaxPixels/hp {
		return view, fmt.Errorf("canvas of %gx%g px is over %d px", wp, hp, svgMaxPixels)
	}
	view.canvas = image.Rect(0, 0, int(wp), int(hp))

	view.sx, view.sy = 1, 1
	if hasViewBox {
		view.sx = wp / vbW
		view.sy = hp / vbH
		// the viewBox fits uniformly, and what's left over must be a pixel at most
		fit := min(view.sx, view.sy)
		if wp-vbW*fit > 1 || hp-vbH*fit > 1 {
			return view, errors.New("viewBox aspect ratio doesn't match the canvas (letterboxing is not supported)")
		}
	}
	if math.IsInf(view.sx, 0) || math.IsInf(view.sy, 0) {
		return view, errors.New("viewBox is too small to map onto the canvas")
	}
	return view, nil
}

// rect maps the box at (x, y) of the given size in user units onto the canvas
// pixels, rounding its edges.
func (v svgView) rect(x, y, w, h float64) (image.Rectangle, error) {
	x0, y0 := (x-v.minX)*v.sx, (y-v.minY)*v.sy
	x1, y1 := (x+w-v.minX)*v.sx, (y+h-v.minY)*v.sy
	for _, c := range []float64{x0, y0, x1, y1} {
		if !(math.Abs(c) <= svgMaxCoord) {
			return image.Rectangle{}, errors.New("an image is placed off the canvas")
		}
	}
	return image.Rect(int(math.Round(x0)), int(math.Round(y0)), int(math.Round(x1)), int(math.Round(y1))), nil
}

// svgRaster holds what painting needs: the view, the images by id, and the
// tiles decoded so far, each decoded once however many times it's used.
type svgRaster struct {
	view    svgView
	ids     map[string]*svgNode
	tiles   map[*svgNode]image.Image
	pixels  int
	painted int64
}

// paint draws n's descendants in document order onto dst. Anything inside
// defs is only drawn where a use points at it.
func (r *svgRaster) paint(n *svgNode, dst *image.RGBA) error {
	for _, child := range n.children {
		var err error
		switch child.name {
		case "image":
			err = r.drawImage(dst, child, 0, 0)
		case "use":
			target := r.ids[strings.TrimPrefix(hrefOf(child), "#")]
			var dx, dy float64
			if dx, err = attrNumber(child, "x", 0); err == nil {
				dy, err = attrNumber(child, "y", 0)
			}
			if err == nil {
				err = r.drawImage(dst, target, dx, dy)
			}
		case "g":
			err = r.paint(child, dst)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// drawImage draws the image element el, offset by (dx, dy), into dst.
func (r *svgRaster) drawImage(dst *image.RGBA, el *svgNode, dx, dy float64) error {
	tile, err := r.tileOf(el)
	if err != nil {
		return err
	}
	bounds := tile.Bounds()

	x, err := attrNumber(el, "x", 0)
	if err != nil {
		return err
	}
	y, err := attrNumber(el, "y", 0)
	if err != nil {
		return err
	}
	w, err := attrNumber(el, "width", float64(bounds.Dx()))
	if err != nil {
		return err
	}
	h, err := attrNumber(el, "height", float64(bounds.Dy()))
	if err != nil {
		return err
	}
	if !(w > 0 && h > 0) {
		return errors.New("<image> has a width or height of zero or less")
	}
	x, y = x+dx, y+dy

	par, err := r.aspectMode(el)
	if err != nil {
		return err
	}
	if par == "meet" {
		// fitted and centred in its box, keeping the tile's proportions
		scale := min(w/float64(bounds.Dx()), h/float64(bounds.Dy()))
		fitW, fitH := float64(bounds.Dx())*scale, float64(bounds.Dy())*scale
		x, y = x+(w-fitW)/2, y+(h-fitH)/2
		w, h = fitW, fitH
	}

	box, err := r.view.rect(x, y, w, h)
	if err != nil {
		return err
	}
	if box.Empty() {
		return nil
	}
	vis := box.Intersect(dst.Bounds())
	r.painted += int64(vis.Dx()) * int64(vis.Dy())
	if r.painted > svgMaxPainted {
		return fmt.Errorf("images are painted over more than %d px", svgMaxPainted)
	}
	if box.Dx() == bounds.Dx() && box.Dy() == bounds.Dy() {
		draw.Draw(dst, box, tile, bounds.Min, draw.Over)
		return nil
	}
	// checked by division, as the canvas is, so the products can't overflow.
	// ApproxBiLinear needs no buffer and only visits the box's visible pixels.
	if box.Dx() > svgMaxScaleWork/bounds.Dy() || box.Dy() > svgMaxScaleWork/bounds.Dx() {
		xdraw.ApproxBiLinear.Scale(dst, box, tile, bounds, xdraw.Over, nil)
		return nil
	}
	xdraw.CatmullRom.Scale(dst, box, tile, bounds, xdraw.Over, nil)
	return nil
}

// aspectMode returns "none" to stretch an image over its box, or "meet" to fit
// it centred, the default. Other preserveAspectRatio values are refused.
func (r *svgRaster) aspectMode(el *svgNode) (string, error) {
	fields := strings.Fields(el.attrs["preserveAspectRatio"])
	switch strings.Join(fields, " ") {
	case "", "xMidYMid", "xMidYMid meet":
		return "meet", nil
	case "none":
		return "none", nil
	}
	return "", fmt.Errorf("preserveAspectRatio %q is not supported", el.attrs["preserveAspectRatio"])
}

// tileOf decodes an image element's embedded tile, once per element, after
// checking its size from its header so an oversized tile is never decoded.
func (r *svgRaster) tileOf(el *svgNode) (image.Image, error) {
	if img, ok := r.tiles[el]; ok {
		return img, nil
	}

	data, err := dataURI(hrefOf(el))
	if err != nil {
		return nil, err
	}
	if format := imgfmt.Sniff(data); !slices.Contains(svgTileFormats, format) {
		return nil, fmt.Errorf("embedded image is %q, not a raster image", format)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("reading an embedded image: %w", err)
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > svgMaxSide || cfg.Height > svgMaxSide || cfg.Width > svgMaxPixels/cfg.Height {
		return nil, fmt.Errorf("embedded image is %dx%d px, over the limits", cfg.Width, cfg.Height)
	}
	r.pixels += cfg.Width * cfg.Height
	if r.pixels > svgMaxPixels {
		return nil, fmt.Errorf("embedded images are over %d px together", svgMaxPixels)
	}

	img, err := decodeImage(data)
	if err != nil {
		return nil, fmt.Errorf("decoding an embedded image: %w", err)
	}
	r.tiles[el] = img
	return img, nil
}

// dataURI returns the bytes of a base64 data URI, the only kind of href the
// subset takes. Whitespace in the payload is dropped, and the padding is
// optional.
func dataURI(href string) ([]byte, error) {
	rest, ok := strings.CutPrefix(href, "data:")
	if !ok {
		return nil, fmt.Errorf("image href %.40q is not a data URI", href)
	}
	meta, payload, ok := strings.Cut(rest, ",")
	if !ok || !strings.HasSuffix(meta, ";base64") {
		return nil, errors.New("image data URI is not base64")
	}
	payload = strings.Map(func(r rune) rune {
		if strings.ContainsRune(" \t\r\n\f", r) {
			return -1
		}
		return r
	}, payload)
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(payload, "="))
	if err != nil {
		return nil, fmt.Errorf("decoding an embedded image: %w", err)
	}
	return data, nil
}
