package main

import (
	"image"
	"image/color"
	"math"
	"slices"

	"golang.org/x/image/draw"
)

// fitRect scales an imgW x imgH picture to fit entirely inside monW x monH
// (no cropping) and centers it.
func fitRect(imgW, imgH, monW, monH int) image.Rectangle {
	s := math.Min(float64(monW)/float64(imgW), float64(monH)/float64(imgH))
	w := min(int(math.Round(float64(imgW)*s)), monW)
	h := min(int(math.Round(float64(imgH)*s)), monH)
	x, y := (monW-w)/2, (monH-h)/2
	return image.Rect(x, y, x+w, y+h)
}

// BarStyle picks how the bars follow the picture's edge.
type BarStyle string

const (
	BarsSoft  BarStyle = "soft"  // wide blend: sharp features fade gently
	BarsCrisp BarStyle = "crisp" // tight follow: bars track the edge closely
)

func parseBarStyle(s string) BarStyle {
	if BarStyle(s) == BarsCrisp {
		return BarsCrisp
	}
	return BarsSoft
}

// blurDivisor sets the smoothing radius as a fraction of the edge length.
func (b BarStyle) blurDivisor() int {
	if b == BarsCrisp {
		return 60
	}
	return 12
}

// compose trims any flat black frame baked into src (see trimFrame), then
// renders the picture centered on a monW x monH canvas. The bars are painted
// line by line with the color of the picture's adjacent edge, smoothed along
// the edge, so they fade with the picture (e.g. sky at top, snow at bottom).
func compose(src image.Image, monW, monH int, style BarStyle) *image.RGBA {
	src = trimFrame(src)
	sb := src.Bounds()
	dst := fitRect(sb.Dx(), sb.Dy(), monW, monH)
	out := image.NewRGBA(image.Rect(0, 0, monW, monH))
	draw.CatmullRom.Scale(out, dst, src, sb, draw.Src, nil)

	if dst.Dx() < monW { // side bars
		left := edgeProfile(out, dst, true, false, style.blurDivisor())
		right := edgeProfile(out, dst, true, true, style.blurDivisor())
		for i, y := 0, dst.Min.Y; y < dst.Max.Y; i, y = i+1, y+1 {
			fillRow(out, 0, dst.Min.X, y, left[i])
			fillRow(out, dst.Max.X, monW, y, right[i])
		}
	}
	if dst.Dy() < monH { // top/bottom bars
		top := edgeProfile(out, dst, false, false, style.blurDivisor())
		bot := edgeProfile(out, dst, false, true, style.blurDivisor())
		for i, x := 0, dst.Min.X; x < dst.Max.X; i, x = i+1, x+1 {
			fillCol(out, x, 0, dst.Min.Y, top[i])
			fillCol(out, x, dst.Max.Y, monH, bot[i])
		}
	}
	return out
}

// trimFrame crops the flat near-black frame some APOD pictures carry (a
// portrait padded to a wide canvas, say), so the bars follow the picture's
// real edge instead of copying the frame. Each edge is judged on its own: its
// first pixel must be near-black (every channel at most 7/255), the lines in
// from the edge must match that pixel to within 2 levels, and once a line
// differs, a line within the next 16 must differ in more than half its pixels
// (JPEG ringing lifts a few frame pixels in the block next to the picture).
// The frame then ends at that wall of picture. An edge line that is not flat
// is no frame, so noisy dark sky and a picture's own dark edge stay; a lone
// star in clipped black sky has no wall behind it, so it stays too.
func trimFrame(src image.Image) image.Image {
	sub, ok := src.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return src
	}
	b := src.Bounds()
	// frameDepth counts the frame lines along one edge; at(i, j) is pixel j
	// of the i-th line in from that edge.
	frameDepth := func(lines, length int, at func(i, j int) color.Color) int {
		ar, ag, ab, _ := at(0, 0).RGBA()
		if ar > 7*0x101 || ag > 7*0x101 || ab > 7*0x101 {
			return 0
		}
		same := func(a, b uint32) bool { return max(a, b)-min(a, b) <= 2*0x101 }
		first := -1 // first line with any pixel off the anchor
		for i := 0; i < lines; i++ {
			differ := 0
			for j := 0; j < length; j++ {
				r, g, bl, _ := at(i, j).RGBA()
				if !same(r, ar) || !same(g, ag) || !same(bl, ab) {
					differ++
				}
			}
			switch {
			case 2*differ > length:
				return i // the frame ends at a wall of picture
			case differ > 0 && first < 0:
				if i == 0 {
					return 0 // the edge line itself is not flat: dark sky or picture, not a frame
				}
				first = i
			}
			// JPEG ringing lifts a few frame pixels in the block next to the
			// picture, so the wall may sit a few faint lines past the first.
			if first >= 0 && i-first >= 16 {
				return 0 // stray specks with no wall behind them: a star in dark sky
			}
		}
		return 0 // flat all the way across: a plain dark picture, not a frame
	}
	// A thick top and bottom frame hides the side frame from the first pass
	// (the side's wall is under half the full height), so pass again until
	// nothing more comes off.
	for {
		prev := b
		b.Min.X += frameDepth(b.Dx(), b.Dy(), func(i, j int) color.Color { return src.At(b.Min.X+i, b.Min.Y+j) })
		b.Max.X -= frameDepth(b.Dx(), b.Dy(), func(i, j int) color.Color { return src.At(b.Max.X-1-i, b.Min.Y+j) })
		b.Min.Y += frameDepth(b.Dy(), b.Dx(), func(i, j int) color.Color { return src.At(b.Min.X+j, b.Min.Y+i) })
		b.Max.Y -= frameDepth(b.Dy(), b.Dx(), func(i, j int) color.Color { return src.At(b.Min.X+j, b.Max.Y-1-i) })
		if b == prev {
			break
		}
	}
	return sub.SubImage(b)
}

// edgeProfile returns one color per line along an edge of the placed picture:
// per row for a left/right edge (vertical=true), per column for top/bottom.
// Each line's color is the per-channel median of a thin strip at the edge
// (so stars don't count), then the profile is smoothed along the edge.
func edgeProfile(img *image.RGBA, r image.Rectangle, vertical, far bool, blurDiv int) []color.RGBA {
	var n, depth int
	if vertical {
		n, depth = r.Dy(), max(r.Dx()/60, 3)
	} else {
		n, depth = r.Dx(), max(r.Dy()/60, 3)
	}
	at := func(i, d int) color.RGBA {
		if vertical {
			x := r.Min.X + d
			if far {
				x = r.Max.X - 1 - d
			}
			return img.RGBAAt(x, r.Min.Y+i)
		}
		y := r.Min.Y + d
		if far {
			y = r.Max.Y - 1 - d
		}
		return img.RGBAAt(r.Min.X+i, y)
	}

	ch := [3][]float64{make([]float64, n), make([]float64, n), make([]float64, n)}
	rs, gs, bs := make([]uint8, depth), make([]uint8, depth), make([]uint8, depth)
	for i := 0; i < n; i++ {
		for d := 0; d < depth; d++ {
			c := at(i, d)
			rs[d], gs[d], bs[d] = c.R, c.G, c.B
		}
		ch[0][i], ch[1][i], ch[2][i] = median(rs), median(gs), median(bs)
	}
	// Median along the edge first (kills short runs like stars or a meteor
	// trail crossing the edge), then three box blurs (~Gaussian with sigma
	// ~edge/blurDiv): soft (/12) turns a horizon into a gentle blend, crisp
	// (/60) keeps it as a sharper band. The blur runs on reciprocals (a
	// harmonic mean) so dark rows win the average: the blend ramps into the
	// bright side of a horizon and the black sky above it stays black.
	win := max(n/100, 2)
	for c := range ch {
		ch[c] = medianFilter(ch[c], win)
		for i, v := range ch[c] {
			ch[c][i] = 1 / (v + 1)
		}
		for k := 0; k < 3; k++ {
			ch[c] = boxBlur(ch[c], max(n/blurDiv, 1))
		}
		for i, v := range ch[c] {
			ch[c][i] = 1/v - 1
		}
	}
	out := make([]color.RGBA, n)
	for i := range out {
		out[i] = color.RGBA{clamp8(ch[0][i]), clamp8(ch[1][i]), clamp8(ch[2][i]), 255}
	}
	return out
}

func median(v []uint8) float64 {
	s := append([]uint8(nil), v...)
	slices.Sort(s)
	return float64(s[len(s)/2])
}

func medianFilter(v []float64, rad int) []float64 {
	out := make([]float64, len(v))
	buf := make([]float64, 0, 2*rad+1)
	for i := range v {
		buf = buf[:0]
		for j := max(i-rad, 0); j <= min(i+rad, len(v)-1); j++ {
			buf = append(buf, v[j])
		}
		slices.Sort(buf)
		out[i] = buf[len(buf)/2]
	}
	return out
}

func boxBlur(v []float64, rad int) []float64 {
	n := len(v)
	prefix := make([]float64, n+1)
	for i, x := range v {
		prefix[i+1] = prefix[i] + x
	}
	out := make([]float64, n)
	for i := range v {
		// Shrink the window symmetrically near the ends so the result isn't
		// pulled toward the middle (keeps the corners true to the picture).
		r := min(rad, i, n-1-i)
		lo, hi := i-r, i+r
		out[i] = (prefix[hi+1] - prefix[lo]) / float64(hi-lo+1)
	}
	return out
}

func clamp8(f float64) uint8 { return uint8(math.Max(0, math.Min(255, math.Round(f)))) }

func fillRow(img *image.RGBA, x0, x1, y int, c color.RGBA) {
	for x := x0; x < x1; x++ {
		img.SetRGBA(x, y, c)
	}
}

func fillCol(img *image.RGBA, x, y0, y1 int, c color.RGBA) {
	for y := y0; y < y1; y++ {
		img.SetRGBA(x, y, c)
	}
}
