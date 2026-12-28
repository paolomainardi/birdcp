package clipboard

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
)

// maxPixels keeps a small file from filling the memory when it opens.
const maxPixels = 100_000_000

// ErrImage means that the image cannot be opened.
var ErrImage = errors.New("the image is damaged")

// ToPNG converts a JPG or GIF image, and returns other data as it is. PNG is
// the one image that every program can paste. An animation keeps its first
// picture only.
func ToPNG(data []byte) ([]byte, error) {
	var size func([]byte) (image.Config, error)
	var open func([]byte) (image.Image, error)
	switch {
	case len(data) > MaxSize:
		return nil, ErrLarge
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		size = func(b []byte) (image.Config, error) { return jpeg.DecodeConfig(bytes.NewReader(b)) }
		open = func(b []byte) (image.Image, error) {
			img, err := jpeg.Decode(bytes.NewReader(b))
			if err != nil {
				return nil, err
			}
			return upright(img, orientation(b)), nil
		}
	case bytes.HasPrefix(data, []byte("GIF87a")), bytes.HasPrefix(data, []byte("GIF89a")):
		size = func(b []byte) (image.Config, error) { return gif.DecodeConfig(bytes.NewReader(b)) }
		open = func(b []byte) (image.Image, error) { return gif.Decode(bytes.NewReader(b)) }
	default:
		return data, nil
	}
	c, err := size(data)
	if err != nil {
		return nil, ErrImage
	}
	if c.Width*c.Height > maxPixels {
		return nil, ErrLarge
	}
	img, err := open(data)
	if err != nil {
		return nil, ErrImage
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, ErrImage
	}
	return out.Bytes(), nil
}

// orientation reads how the camera was held, from 1 to 8. A PNG has no place
// for it that programs read.
func orientation(data []byte) int {
	for data = data[2:]; len(data) >= 4 && data[0] == 0xff && data[1] != 0xda; {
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
	out := image.NewRGBA(size)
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
			out.Set(toX, toY, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}
