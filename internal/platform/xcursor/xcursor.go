// Package xcursor reads one image out of an Xcursor file, the format of the
// files in a cursor theme's cursors/ directory. Qt cannot load it, so the
// settings hub shows cursor themes through PNGs made from what this decodes.
package xcursor

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
)

// ErrFormat is returned for a file that is not an Xcursor file, is cut short,
// or declares sizes beyond what a cursor has.
var ErrFormat = errors.New("not a readable Xcursor file")

const (
	magic        = "Xcur"
	fileHeader   = 16
	tocEntry     = 12
	imageType    = 0xfffd0002
	imageHeader  = 36
	maxHeaderLen = 1024
	// An animated cursor has a table entry per frame and size; the largest
	// themes stay in the hundreds.
	maxTOC = 8192
	// The format allows 0x7fff. No theme ships a cursor near this size, and
	// the limit bounds what one file can make the decoder allocate.
	maxSide = 1024
)

// Decode returns the image whose nominal size is nearest to want; of two
// equally near, the larger. An animated cursor gives its first frame. Only
// the table of contents and that one image are read, so a multi-megabyte
// animated cursor costs no more than a small one.
func Decode(r io.ReaderAt, want int) (*image.RGBA, error) {
	toc, first, err := readTOC(r)
	if err != nil {
		return nil, err
	}
	pos, err := pickImage(toc, first, want)
	if err != nil {
		return nil, err
	}
	return readImage(r, pos)
}

// readImage decodes the image chunk at pos.
func readImage(r io.ReaderAt, pos int64) (*image.RGBA, error) {
	var head [imageHeader]byte
	if err := readAt(r, head[:], pos); err != nil {
		return nil, err
	}
	word := func(i int) uint32 { return binary.LittleEndian.Uint32(head[4*i:]) }
	headLen, kind, width, height := word(0), word(1), word(4), word(5)
	if headLen < imageHeader || headLen > maxHeaderLen || kind != imageType {
		return nil, fmt.Errorf("%w: bad image chunk at %d", ErrFormat, pos)
	}
	if !sideOK(width) || !sideOK(height) {
		return nil, fmt.Errorf("%w: image of %dx%d", ErrFormat, width, height)
	}
	img := image.NewRGBA(image.Rect(0, 0, int(width), int(height)))
	if err := readAt(r, img.Pix, pos+int64(headLen)); err != nil {
		return nil, err
	}
	// The file holds little-endian ARGB words, so the bytes are B, G, R, A.
	for i := 0; i+3 < len(img.Pix); i += 4 {
		b, g, red, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
		// A color above its alpha is not premultiplied; encoders divide by alpha.
		img.Pix[i], img.Pix[i+1], img.Pix[i+2] = min(red, a), min(g, a), min(b, a)
	}
	return img, nil
}

func sideOK(side uint32) bool { return side > 0 && side <= maxSide }

// readTOC returns the table of contents and the position of the first byte
// after it, where the chunks start.
func readTOC(r io.ReaderAt) (toc []byte, first int64, err error) {
	var head [fileHeader]byte
	if err := readAt(r, head[:], 0); err != nil {
		return nil, 0, err
	}
	headLen := binary.LittleEndian.Uint32(head[4:])
	ntoc := binary.LittleEndian.Uint32(head[12:])
	if string(head[:4]) != magic || headLen < fileHeader || headLen > maxHeaderLen || ntoc == 0 || ntoc > maxTOC {
		return nil, 0, fmt.Errorf("%w: bad header", ErrFormat)
	}
	toc = make([]byte, tocEntry*int(ntoc))
	if err := readAt(r, toc, int64(headLen)); err != nil {
		return nil, 0, err
	}
	return toc, int64(headLen) + int64(len(toc)), nil
}

// pickImage returns the file position of the image chunk to decode.
func pickImage(toc []byte, first int64, want int) (int64, error) {
	var best, bestSize int64
	bestDist := int64(-1)
	for i := 0; i < len(toc); i += tocEntry {
		if binary.LittleEndian.Uint32(toc[i:]) != imageType {
			continue
		}
		size := int64(binary.LittleEndian.Uint32(toc[i+4:]))
		pos := int64(binary.LittleEndian.Uint32(toc[i+8:]))
		if pos < first {
			return 0, fmt.Errorf("%w: chunk inside the header", ErrFormat)
		}
		dist := max(size-int64(want), int64(want)-size)
		// Strict, so the first frame of a size stays the pick.
		if bestDist < 0 || dist < bestDist || (dist == bestDist && size > bestSize) {
			best, bestDist, bestSize = pos, dist, size
		}
	}
	if bestDist < 0 {
		return 0, fmt.Errorf("%w: no images", ErrFormat)
	}
	return best, nil
}

func readAt(r io.ReaderAt, buf []byte, off int64) error {
	if _, err := r.ReadAt(buf, off); err != nil {
		return fmt.Errorf("%w: %d bytes at %d: %w", ErrFormat, len(buf), off, err)
	}
	return nil
}
