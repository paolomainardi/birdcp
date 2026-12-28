package clipboard

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	_ "image/gif" // for image.Decode
	_ "image/jpeg"
	"image/png"
)

// maxPixels keeps a small file from filling the memory when it opens. A JPG can
// take 15 bytes for each pixel.
const maxPixels = 50_000_000

// What can be wrong with an image that needs a conversion.
var (
	ErrImage  = errors.New("the image is damaged")
	ErrPixels = errors.New("the image is too large for a clipboard")
)

// toPNG converts a JPG or GIF image, and returns other data as it is. PNG is
// the one image that every program can paste. An animation keeps its first
// picture only.
func toPNG(data []byte) ([]byte, error) {
	isJPG := bytes.HasPrefix(data, []byte("\xff\xd8\xff"))
	if !isJPG && !bytes.HasPrefix(data, []byte("GIF87a")) && !bytes.HasPrefix(data, []byte("GIF89a")) {
		return data, nil
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrImage
	}
	if c.Width > maxPixels/max(c.Height, 1) {
		return nil, ErrPixels
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrImage
	}
	if isJPG {
		img = upright(img, orientation(data))
	} else if whole := image.Rect(0, 0, c.Width, c.Height); img.Bounds() != whole {
		// The first picture of a GIF can cover only a part of it.
		canvas := image.NewRGBA(whole)
		draw.Draw(canvas, whole, img, image.Point{}, draw.Src)
		img = canvas
	}
	var out limited
	if err := png.Encode(&out, img); err != nil {
		return nil, ErrPixels // the only error: more than MaxSize
	}
	return out.buf.Bytes(), nil
}

// orientation reads how the camera was held, from 1 to 8. A PNG has no place
// for it that programs read.
func orientation(data []byte) int {
	for data = data[2:]; len(data) >= 4 && data[0] == 0xff && data[1] != 0xda; {
		if data[1] == 0xff { // padding
			data = data[1:]
			continue
		}
		size := int(binary.BigEndian.Uint16(data[2:])) + 2
		if size < 4 || size > len(data) {
			break
		}
		if exif, ok := bytes.CutPrefix(data[4:size], []byte("Exif\x00\x00")); ok && data[1] == 0xe1 {
			return exifOrientation(exif)
		}
		data = data[size:]
	}
	return 1
}

func exifOrientation(exif []byte) int {
	if len(exif) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.BigEndian
	if exif[0] == 'I' {
		order = binary.LittleEndian
	}
	first := uint64(order.Uint32(exif[4:]))
	if first+2 > uint64(len(exif)) {
		return 1
	}
	const entry, tag = 12, 0x0112
	fields := exif[first+2:]
	for range order.Uint16(exif[first:]) {
		if len(fields) < entry {
			break
		}
		if order.Uint16(fields) == tag {
			if v := int(order.Uint16(fields[8:])); v >= 1 && v <= 8 {
				return v
			}
			break
		}
		fields = fields[entry:]
	}
	return 1
}

// upright turns the picture as a photo viewer does.
func upright(img image.Image, orientation int) image.Image {
	if orientation == 1 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	size := image.Rect(0, 0, w, h)
	if orientation >= 5 {
		size = image.Rect(0, 0, h, w)
	}
	in, out := image.NewRGBA(image.Rect(0, 0, w, h)), image.NewRGBA(size)
	draw.Draw(in, in.Rect, img, b.Min, draw.Src)
	for y := range h {
		for x := range w {
			toX, toY := x, y
			switch orientation {
			case 2:
				toX = w - 1 - x
			case 3:
				toX, toY = w-1-x, h-1-y
			case 4:
				toY = h - 1 - y
			case 5:
				toX, toY = y, x
			case 6:
				toX, toY = h-1-y, x
			case 7:
				toX, toY = h-1-y, w-1-x
			case 8:
				toX, toY = y, w-1-x
			}
			copy(out.Pix[out.PixOffset(toX, toY):], in.Pix[in.PixOffset(x, y):][:4])
		}
	}
	return out
}
