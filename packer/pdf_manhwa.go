// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"fmt"
	"strconv"
	"strings"
)

// PDF pages use a common logical width, not a resized bitmap. Each source
// image is embedded once, so tall strips stay sharp without allocating one
// enormous chapter bitmap. A chapter is one uninterrupted PDF page.
const manhwaWidth = 720.0

type manhwaPDF struct {
	w         *pdfWriter
	parent    int
	pageIDs   []int
	pageID    int
	used      float64
	content   strings.Builder
	resources strings.Builder
}

// add appends the complete image below the previous one. All coordinates are
// relative to the chapter's top; flush translates them into PDF coordinates
// once the chapter's full height is known. No clipping or pagination is used.
func (m *manhwaPDF) add(imgID, width, height int) (int, error) {
	h := manhwaWidth * float64(height) / float64(width)
	if m.pageID == 0 {
		m.pageID = m.w.reserve()
	}
	fmt.Fprintf(&m.content, "q\n%s 0 0 %s 0 %s cm\n/Im%d Do\nQ\n",
		formatPDFDim(manhwaWidth), formatPDFDim(h), formatPDFDim(-m.used-h), imgID)
	fmt.Fprintf(&m.resources, "/Im%d %d 0 R ", imgID, imgID)
	m.used += h
	return m.pageID, nil
}

// flush ends a chapter without cutting it. Scale coordinates (not pixels)
// together when necessary to stay within PDF 1.4's page dimension limit.
func (m *manhwaPDF) flush() error {
	if m.pageID == 0 {
		return nil
	}
	scale := min(1.0, pdfMaxPageDim/m.used)
	width, height := manhwaWidth*scale, m.used*scale
	scaleText := strconv.FormatFloat(scale, 'f', -1, 64)
	content := fmt.Sprintf("q\n%s 0 0 %s 0 %s cm\n%sQ\n", scaleText, scaleText, formatPDFDim(height), m.content.String())
	contentID, err := m.w.addStreamObj("", []byte(content))
	if err != nil {
		return err
	}
	body := fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %s %s] /Resources << /XObject << %s >> >> /Contents %d 0 R >>",
		m.parent, formatPDFDim(width), formatPDFDim(height), m.resources.String(), contentID)
	if err := m.w.writeObj(m.pageID, body); err != nil {
		return err
	}
	m.pageIDs = append(m.pageIDs, m.pageID)
	m.pageID, m.used = 0, 0
	m.content.Reset()
	m.resources.Reset()
	return nil
}
