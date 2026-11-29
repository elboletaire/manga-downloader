// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import "encoding/binary"

// avifDimensions reads ISOBMFF spatial-extent properties without an image
// decoder. Taking their maximum is conservative for grids and thumbnails.
// Missing/malformed properties use the caller's whole-budget fallback.
func avifDimensions(data []byte) (width, height int64) {
	var boxes func([]byte, int) bool
	boxes = func(data []byte, depth int) bool {
		if depth > 3 {
			return false
		}
		for len(data) > 0 {
			if len(data) < 8 {
				return false
			}
			size, header := uint64(binary.BigEndian.Uint32(data)), 8
			kind := string(data[4:8])
			if size == 1 {
				if len(data) < 16 {
					return false
				}
				size, header = binary.BigEndian.Uint64(data[8:16]), 16
			} else if size == 0 {
				size = uint64(len(data))
			}
			if size < uint64(header) || size > uint64(len(data)) {
				return false
			}
			body := data[header:int(size)]
			switch kind {
			case "meta":
				if len(body) < 4 || !boxes(body[4:], depth+1) {
					return false
				}
			case "iprp", "ipco":
				if !boxes(body, depth+1) {
					return false
				}
			case "ispe":
				if len(body) < 12 {
					return false
				}
				width = max(width, int64(binary.BigEndian.Uint32(body[4:8])))
				height = max(height, int64(binary.BigEndian.Uint32(body[8:12])))
			}
			data = data[int(size):]
		}
		return true
	}
	if !boxes(data, 0) {
		return 0, 0
	}
	return width, height
}
