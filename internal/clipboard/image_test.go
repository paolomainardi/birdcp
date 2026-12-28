package clipboard

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

// corners is 32 x 16 pixels: white at the top left, black everywhere else.
func corners() image.Image {
	img := image.NewGray(image.Rect(0, 0, 32, 16))
	for y := range 8 {
		for x := range 8 {
			img.SetGray(x, y, color.Gray{Y: 255})
		}
	}
	return img
}

func jpegOf(t *testing.T, exif string) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, corners(), nil); err != nil {
		t.Fatal(err)
	}
	if exif == "" {
		return b.Bytes()
	}
	exif = "Exif\x00\x00" + exif
	size := len(exif) + 2
	head := append([]byte{0xff, 0xd8, 0xff, 0xe1, byte(size >> 8), byte(size)}, exif...)
	return append(head, b.Bytes()[2:]...)
}

func TestToPNGTurnsPhotos(t *testing.T) {
	big := func(v byte) string {
		return "MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00" + string(rune(v)) + "\x00\x00"
	}
	const little = "II\x2a\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00"
	const wide, tall = 32, 16
	for name, tc := range map[string]struct {
		exif        string
		width       int
		right, down bool // where the white corner goes
	}{
		"none":         {"", wide, false, false},
		"1":            {big(1), wide, false, false},
		"2":            {big(2), wide, true, false},
		"3":            {big(3), wide, true, true},
		"4":            {big(4), wide, false, true},
		"5":            {big(5), tall, false, false},
		"6":            {big(6), tall, true, false},
		"7":            {big(7), tall, true, true},
		"8":            {big(8), tall, false, true},
		"little":       {little, tall, true, false},
		"out of range": {big(9), wide, false, false},
		"cut":          {big(6)[:15], wide, false, false},
		"far":          {"MM\x00\x2a\xff\xff\xff\xff", wide, false, false},
	} {
		data, err := toPNG(jpegOf(t, tc.exif))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		size := img.Bounds()
		x, y := 2, 2
		if tc.right {
			x = size.Dx() - 3
		}
		if tc.down {
			y = size.Dy() - 3
		}
		if r, _, _, _ := img.At(x, y).RGBA(); size.Dx() != tc.width || size.Dx()+size.Dy() != 48 || r < 0xc000 {
			t.Errorf("%s: size %v, brightness %x at %d,%d", name, size, r, x, y)
		}
	}
}

func TestToPNG(t *testing.T) {
	var animation bytes.Buffer
	frame := image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{color.Black, color.White})
	if err := gif.EncodeAll(&animation, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{1, 1}}); err != nil {
		t.Fatal(err)
	}
	data, err := toPNG(animation.Bytes())
	if err != nil || !bytes.HasPrefix(data, pngStart) {
		t.Errorf("GIF: %v", err)
	}
	for _, same := range []string{"", "text", "GIF8 is a file signature", string(pngStart) + "rest", "a\x00b"} {
		if got, err := toPNG([]byte(same)); err != nil || string(got) != same {
			t.Errorf("%q: got %q, %v", same, got, err)
		}
	}
	// A first picture that covers a part keeps its place.
	var part bytes.Buffer
	small := image.NewPaletted(image.Rect(4, 5, 6, 7), color.Palette{color.White})
	if err := gif.EncodeAll(&part, &gif.GIF{Image: []*image.Paletted{small}, Delay: []int{0}, Config: image.Config{Width: 10, Height: 12}}); err != nil {
		t.Fatal(err)
	}
	if data, err = toPNG(part.Bytes()); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := img.At(4, 5).RGBA(); img.Bounds() != image.Rect(0, 0, 10, 12) || a == 0 {
		t.Errorf("part: %v, alpha %x", img.Bounds(), a)
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Error("the rest of the GIF is not transparent")
	}
	// Any number of 0xff can come before a segment.
	photo := jpegOf(t, "II\x2a\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00")
	if got := orientation(append([]byte("\xff\xd8\xff\xff"), photo[2:]...)); got != 6 {
		t.Errorf("padding: orientation %d", got)
	}
	whole := jpegOf(t, "")
	for name, bad := range map[string][]byte{"JPG start": whole[:4], "half a JPG": whole[:len(whole)/2], "GIF start": []byte("GIF89a")} {
		if _, err := toPNG(bad); !errors.Is(err, ErrImage) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// 65535 x 65535 pixels in a few bytes.
	if _, err := toPNG([]byte("GIF89a\xff\xff\xff\xff\x00\x00\x00")); !errors.Is(err, ErrPixels) {
		t.Errorf("huge: %v", err)
	}
}
