package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// IconBytes renders the Winchy tray icon (a blue deck/server glyph) as an ICO.
func IconBytes() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	bg := color.NRGBA{R: 30, G: 110, B: 235, A: 255}
	bar := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	dot := color.NRGBA{R: 120, G: 230, B: 140, A: 255}

	// rounded square background
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if rounded(x, y, size, 7) {
				img.SetNRGBA(x, y, bg)
			}
		}
	}
	// three server bars
	rects := [][4]int{{6, 8, 20, 4}, {6, 14, 20, 4}, {6, 20, 20, 4}}
	for _, r := range rects {
		for y := r[1]; y < r[1]+r[3]; y++ {
			for x := r[0]; x < r[0]+r[2]; x++ {
				img.SetNRGBA(x, y, bar)
			}
		}
	}
	// status LEDs
	for _, y := range []int{9, 15, 21} {
		for dy := 0; dy < 2; dy++ {
			for dx := 0; dx < 2; dx++ {
				img.SetNRGBA(8+dx, y+dy, dot)
			}
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return icoFromPNG(buf.Bytes(), size)
}

func rounded(x, y, s, r int) bool {
	corners := [][2]int{{r, r}, {s - 1 - r, r}, {r, s - 1 - r}, {s - 1 - r, s - 1 - r}}
	for _, cx := range corners {
		dx, dy := x-cx[0], y-cx[1]
		inCornerZone := false
		switch {
		case x < r && y < r:
			inCornerZone = true
		case x >= s-r && y < r:
			inCornerZone = true
		case x < r && y >= s-r:
			inCornerZone = true
		case x >= s-r && y >= s-r:
			inCornerZone = true
		}
		if inCornerZone && dx*dx+dy*dy > r*r {
			return false
		}
	}
	return true
}

func icoFromPNG(pngData []byte, size int) []byte {
	var out bytes.Buffer
	out.Write([]byte{0, 0, 1, 0, 1, 0}) // ICONDIR: 1 image
	out.Write([]byte{
		byte(size), byte(size), // width, height
		0,    // palette
		0,    // reserved
		1, 0, // planes
		32, 0, // bpp
		byte(len(pngData)), byte(len(pngData) >> 8), byte(len(pngData) >> 16), byte(len(pngData) >> 24),
		22, 0, 0, 0, // offset
	})
	out.Write(pngData)
	return out.Bytes()
}
