package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestFitRectPortraitOnUltrawide(t *testing.T) {
	// 1200x801 image on 3440x1440 -> scaled to 1440 tall, centered horizontally.
	r := fitRect(1200, 801, 3440, 1440)
	if r.Dy() != 1440 || r.Dx() != 2157 {
		t.Fatalf("size %dx%d", r.Dx(), r.Dy())
	}
	if r.Min.X != (3440-2157)/2 || r.Min.Y != 0 {
		t.Fatalf("origin %v", r.Min)
	}
}

func TestFitRectWideImageOnStrip(t *testing.T) {
	// 6000x4076 on 2560x720 -> height-bound: 720 tall.
	r := fitRect(6000, 4076, 2560, 720)
	if r.Dy() != 720 || r.Dx() != 1060 {
		t.Fatalf("size %dx%d", r.Dx(), r.Dy())
	}
	// A panorama wider than the screen gets top/bottom bars.
	r = fitRect(8000, 1000, 2560, 1440)
	if r.Dx() != 2560 || r.Dy() != 320 || r.Min.Y != (1440-320)/2 {
		t.Fatalf("panorama rect %v", r)
	}
}

// vgradient makes a w x h image fading from top color to bottom color.
func vgradient(w, h int, top, bot color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		t := float64(y) / float64(h-1)
		c := color.RGBA{
			uint8(float64(top.R)*(1-t) + float64(bot.R)*t),
			uint8(float64(top.G)*(1-t) + float64(bot.G)*t),
			uint8(float64(top.B)*(1-t) + float64(bot.B)*t), 255}
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func near(a, b color.RGBA, tol int) bool {
	d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
	return d(a.R, b.R) <= tol && d(a.G, b.G) <= tol && d(a.B, b.B) <= tol
}

func TestComposeBarsFollowEdgeGradient(t *testing.T) {
	navy, snow := color.RGBA{20, 30, 110, 255}, color.RGBA{220, 225, 240, 255}
	out := compose(vgradient(400, 300, navy, snow), 1600, 600, BarsSoft)
	if out.Bounds() != image.Rect(0, 0, 1600, 600) {
		t.Fatalf("bounds %v", out.Bounds())
	}
	// Both bars: dark at the top, light at the bottom, matching the image edge row by row.
	for _, x := range []int{5, 1595} {
		for _, y := range []int{20, 300, 580} {
			bar, edge := out.RGBAAt(x, y), out.RGBAAt(600, y)
			if !near(bar, edge, 12) {
				t.Errorf("bar(%d,%d)=%v edge=%v", x, y, bar, edge)
			}
		}
	}
	if !near(out.RGBAAt(5, 5), navy, 15) || !near(out.RGBAAt(5, 594), snow, 15) {
		t.Errorf("top %v bottom %v", out.RGBAAt(5, 5), out.RGBAAt(5, 594))
	}
}

func TestComposeBarsIgnoreStars(t *testing.T) {
	navy := color.RGBA{10, 12, 40, 255}
	src := vgradient(400, 300, navy, navy)
	for _, y := range []int{40, 41, 150, 220} { // bright stars right on the edge
		src.SetRGBA(0, y, color.RGBA{255, 255, 255, 255})
		src.SetRGBA(399, y, color.RGBA{255, 255, 255, 255})
	}
	out := compose(src, 1600, 600, BarsSoft)
	for y := 0; y < 600; y++ {
		if c := out.RGBAAt(10, y); !near(c, navy, 6) {
			t.Fatalf("left bar row %d = %v, star leaked", y, c)
		}
		if c := out.RGBAAt(1590, y); !near(c, navy, 6) {
			t.Fatalf("right bar row %d = %v, star leaked", y, c)
		}
	}
}

func TestComposeTopBottomBarsFollowEdge(t *testing.T) {
	// Panorama on a 16:9 screen -> top/bottom bars, following each column.
	src := image.NewRGBA(image.Rect(0, 0, 800, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 800; x++ {
			c := color.RGBA{200, 40, 40, 255}
			if x >= 400 {
				c = color.RGBA{40, 40, 200, 255}
			}
			src.SetRGBA(x, y, c)
		}
	}
	out := compose(src, 1600, 900, BarsSoft)
	if c := out.RGBAAt(100, 10); !near(c, color.RGBA{200, 40, 40, 255}, 12) {
		t.Errorf("top-left bar %v", c)
	}
	if c := out.RGBAAt(1500, 890); !near(c, color.RGBA{40, 40, 200, 255}, 12) {
		t.Errorf("bottom-right bar %v", c)
	}
}

func TestComposeBarsBlendHardHorizon(t *testing.T) {
	// Top half black sky, bottom half bright snow: a hard horizon at mid-height.
	sky, snow := color.RGBA{5, 5, 10, 255}, color.RGBA{230, 230, 240, 255}
	src := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 400; x++ {
			c := sky
			if y >= 150 {
				c = snow
			}
			src.SetRGBA(x, y, c)
		}
	}
	out := compose(src, 1600, 600, BarsSoft) // horizon lands at row 300
	// Far from the horizon the bar keeps the picture's colors...
	if c := out.RGBAAt(5, 10); !near(c, sky, 20) {
		t.Errorf("top of bar %v, want ~sky", c)
	}
	if c := out.RGBAAt(5, 590); !near(c, snow, 20) {
		t.Errorf("bottom of bar %v, want ~snow", c)
	}
	// ...the blend never brightens the sky above the horizon...
	for y := 0; y < 300; y++ {
		if c := out.RGBAAt(5, y); !near(c, sky, 20) {
			t.Fatalf("row %d = %v: snow leaked into the sky above the horizon", y, c)
		}
	}
	// ...and 8% of the height below it the bar is still clearly blending,
	// rather than holding a crisp band.
	if c := out.RGBAAt(5, 348); near(c, sky, 30) || near(c, snow, 30) {
		t.Errorf("row 348 = %v: still a hard band, not a gentle blend", c)
	}
}

func TestComposeCrispStyleKeepsHorizonSharp(t *testing.T) {
	sky, snow := color.RGBA{20, 25, 80, 255}, color.RGBA{230, 230, 240, 255}
	src := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 400; x++ {
			c := sky
			if y >= 150 {
				c = snow
			}
			src.SetRGBA(x, y, c)
		}
	}
	out := compose(src, 1600, 600, BarsCrisp)
	// Crisp: 8% away from the horizon the bar still holds the picture's color.
	if c := out.RGBAAt(5, 252); !near(c, sky, 15) {
		t.Errorf("row 252 = %v, want ~sky", c)
	}
	if c := out.RGBAAt(5, 348); !near(c, snow, 15) {
		t.Errorf("row 348 = %v, want ~snow", c)
	}
}

func TestComposeTrimsBakedInBlackFrame(t *testing.T) {
	// A 400x300 picture that is really a 300x300 red square with a 50px flat
	// black frame on each side baked in. Without trimming, the bars copy that black.
	red := color.RGBA{200, 40, 40, 255}
	src := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for y := 0; y < 300; y++ {
		for x := 50; x < 350; x++ {
			src.SetRGBA(x, y, red)
		}
	}
	out := compose(src, 1600, 600, BarsSoft)
	for _, x := range []int{5, 1595} {
		if c := out.RGBAAt(x, 300); !near(c, red, 12) {
			t.Errorf("bar at x=%d is %v, want ~red: black frame was not trimmed", x, c)
		}
	}
	// The real picture fills the height and is centered: 600x600 at x=500.
	if c := out.RGBAAt(500, 300); !near(c, red, 12) {
		t.Errorf("picture edge at x=500 is %v, want ~red", c)
	}
}

func TestTrimFrameLeavesNoisyDarkContentAlone(t *testing.T) {
	// Dark sky with sensor noise (values 0..7) is content, not padding, even
	// though every pixel is "near black". Neither a dark top half nor a fully
	// dark picture is trimmed.
	noisy := func(w, h, darkRows int) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				v := uint8((x*7 + y*3) % 8)
				if y >= darkRows {
					v = 200
				}
				img.SetRGBA(x, y, color.RGBA{v, v, v, 255})
			}
		}
		return img
	}
	for _, src := range []*image.RGBA{noisy(40, 30, 15), noisy(40, 30, 30)} {
		if got := trimFrame(src).Bounds(); got != src.Bounds() {
			t.Errorf("noisy dark content trimmed to %v", got)
		}
	}
}

// framed makes a w x h picture: flat gray content inside a frame of the given
// widths, each frame pixel set by frameAt(x, y).
func framed(w, h, left, right, top, bottom int, frameAt func(x, y int) uint8) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8(200)
			if x < left || x >= w-right || y < top || y >= h-bottom {
				v = frameAt(x, y)
			}
			img.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	return img
}

func flat(v uint8) func(x, y int) uint8 { return func(int, int) uint8 { return v } }

func TestTrimFrameKeepsClippedBlackSky(t *testing.T) {
	// A processed astrophoto: background clipped to exactly 0, a galaxy in the
	// middle, one stray star. Every edge line is flat black, but the first line
	// that differs holds a single star (left, top) or the galaxy's edge, well
	// under half the line (right, bottom), so nothing is a frame.
	src := framed(1000, 600, 1000, 0, 0, 0, flat(0))
	white := color.RGBA{255, 255, 255, 255}
	for y := 250; y < 350; y++ {
		for x := 400; x < 600; x++ {
			src.SetRGBA(x, y, white)
		}
	}
	src.SetRGBA(100, 50, white)
	if got := trimFrame(src).Bounds(); got != src.Bounds() {
		t.Errorf("clipped black sky trimmed to %v", got)
	}
}

func TestTrimFrameTolerance(t *testing.T) {
	// A 10px frame on each side of a 60x40 picture. The frame may wobble 2
	// levels around its first pixel and that pixel may be up to 7/255; one
	// more of either and the frame is left alone.
	content := image.Rect(10, 0, 50, 40)
	for _, c := range []struct {
		name    string
		frameAt func(x, y int) uint8
		trimmed bool
	}{
		{"spread of 2 levels trims", func(x, y int) uint8 { return uint8((x + y) % 3) }, true},
		{"spread of 3 levels stays", func(x, y int) uint8 { return uint8((x + y) % 4) }, false},
		{"first pixel 7 trims", flat(7), true},
		{"first pixel 8 stays", flat(8), false},
	} {
		src := framed(60, 40, 10, 10, 0, 0, c.frameAt)
		want := src.Bounds()
		if c.trimmed {
			want = content
		}
		if got := trimFrame(src).Bounds(); got != want {
			t.Errorf("%s: got %v, want %v", c.name, got, want)
		}
	}
}

func TestComposeFlatBlackPicture(t *testing.T) {
	// A picture that is one flat color has no frame to find, and must still be
	// drawn (opaque black at the center) rather than collapse or panic.
	src := framed(40, 30, 40, 0, 0, 0, flat(0))
	if got := trimFrame(src).Bounds(); got != src.Bounds() {
		t.Errorf("flat black picture trimmed to %v", got)
	}
	if c := compose(src, 64, 32, BarsSoft).RGBAAt(32, 16); c != (color.RGBA{0, 0, 0, 255}) {
		t.Errorf("center pixel %v, want black", c)
	}
}

func TestTrimFrameShapes(t *testing.T) {
	// Each row is a 120x80 picture with a flat black frame on some sides; the
	// result must be exactly the content rectangle. A top and bottom frame
	// together thicker than half the height hides the side frame from the
	// first pass. After the table: a 30px frame on the left with one bright
	// pixel 20px before the wall of picture (past the 16-line ringing
	// allowance) is a star in black sky, not a frame edge, so nothing is
	// trimmed.
	for _, c := range []struct {
		name                     string
		left, right, top, bottom int
		want                     image.Rectangle
	}{
		{"left only", 10, 0, 0, 0, image.Rect(10, 0, 120, 80)},
		{"right only", 0, 10, 0, 0, image.Rect(0, 0, 110, 80)},
		{"top only", 0, 0, 8, 0, image.Rect(0, 8, 120, 80)},
		{"bottom only", 0, 0, 0, 8, image.Rect(0, 0, 120, 72)},
		{"top and bottom", 0, 0, 8, 8, image.Rect(0, 8, 120, 72)},
		{"left and right", 10, 10, 0, 0, image.Rect(10, 0, 110, 80)},
		{"all four", 10, 10, 8, 8, image.Rect(10, 8, 110, 72)},
		{"all four, thick top and bottom", 10, 10, 25, 25, image.Rect(10, 25, 110, 55)},
	} {
		src := framed(120, 80, c.left, c.right, c.top, c.bottom, flat(0))
		if got := trimFrame(src).Bounds(); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	sparse := framed(120, 80, 30, 0, 0, 0, flat(0))
	sparse.SetRGBA(10, 40, color.RGBA{255, 255, 255, 255}) // one star 10px into the "frame"
	if got := trimFrame(sparse).Bounds(); got != image.Rect(0, 0, 120, 80) {
		t.Errorf("sparse first line: got %v, want untouched", got)
	}
}

func TestTrimFrameJPEG(t *testing.T) {
	// Production pictures usually arrive as JPEG (*image.YCbCr). With the frame edge
	// off the 8px block grid and textured gray content, ringing lifts a few
	// frame pixels in the blocks next to the picture, so the trim must look
	// past those faint lines and still land within 3px of the real edge.
	// (Colored content also bleeds chroma across its 16px block, which tints
	// the frame there; that tint is real and is left in place, which is why
	// this test's content is gray.)
	src := framed(400, 300, 53, 53, 0, 0, flat(0))
	for y := 0; y < 300; y++ {
		for x := 53; x < 347; x++ {
			v := uint8(60 + (x*3+y*5)%180)
			src.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	dec, err := jpeg.Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := dec.(*image.YCbCr); !ok {
		t.Fatalf("decoded as %T, want *image.YCbCr", dec)
	}
	got := trimFrame(dec).Bounds()
	within := func(a, b int) bool { return max(a-b, b-a) <= 3 }
	if !within(got.Min.X, 53) || !within(got.Max.X, 347) || got.Min.Y != 0 || got.Max.Y != 300 {
		t.Errorf("JPEG frame trimmed to %v, want about (53,0)-(347,300)", got)
	}
}

func TestParseBarStyle(t *testing.T) {
	for in, want := range map[string]BarStyle{"soft": BarsSoft, "crisp": BarsCrisp, "": BarsSoft, "bogus": BarsSoft} {
		if got := parseBarStyle(in); got != want {
			t.Errorf("parseBarStyle(%q) = %q, want %q", in, got, want)
		}
	}
}
