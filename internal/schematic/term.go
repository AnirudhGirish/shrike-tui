package schematic

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	_ "image/png" // register PNG decoder
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/AnirudhGirish/shrike-tui/internal/execx"
)

// Protocol is a terminal image protocol.
type Protocol string

const (
	ProtoKitty  Protocol = "kitty"
	ProtoITerm  Protocol = "iterm2"
	ProtoSixel  Protocol = "sixel"
	ProtoChafa  Protocol = "chafa"
	ProtoBlocks Protocol = "blocks" // pure-Go half-block renderer
	ProtoNone   Protocol = "none"
)

// Env is the subset of the environment used for detection.
type Env func(string) string

// Detect chooses the best protocol for the terminal. haveChafa reports
// whether chafa is installed. The pure-Go half-block renderer is the
// final fallback and works in any truecolor/256-color terminal.
func Detect(env Env, haveChafa bool) Protocol {
	term := env("TERM")
	prog := env("TERM_PROGRAM")
	switch {
	case env("KITTY_WINDOW_ID") != "" || term == "xterm-kitty" || prog == "ghostty" || term == "xterm-ghostty":
		return ProtoKitty
	case prog == "iTerm.app" || prog == "WezTerm" || env("LC_TERMINAL") == "iTerm2":
		return ProtoITerm
	case strings.Contains(term, "sixel") || prog == "foot" || strings.HasPrefix(term, "foot") || term == "mlterm" || prog == "contour":
		return ProtoSixel
	case haveChafa:
		return ProtoChafa
	default:
		return ProtoBlocks
	}
}

// ParseProtocol validates a user override ("auto" returns "").
func ParseProtocol(s string) (Protocol, error) {
	switch strings.ToLower(s) {
	case "", "auto":
		return "", nil
	case "kitty", "iterm2", "sixel", "chafa", "blocks", "none":
		return Protocol(strings.ToLower(s)), nil
	}
	return "", fmt.Errorf("unknown protocol %q", s)
}

// Inline reports whether a protocol emits terminal graphics escape sequences
// (as opposed to plain colored text that can live inside a TUI layout).
func (p Protocol) Inline() bool { return p == ProtoKitty || p == ProtoITerm || p == ProtoSixel }

// Renderer turns a PNG into terminal output sized to cols×rows cells.
type Renderer struct {
	Protocol Protocol
	Chafa    string
	Runner   execx.Runner
}

// Render returns the bytes to write to the terminal.
func (r Renderer) Render(ctx context.Context, pngPath string, cols, rows int) (string, error) {
	if cols < 4 {
		cols = 4
	}
	if rows < 2 {
		rows = 2
	}
	switch r.Protocol {
	case ProtoKitty:
		data, err := os.ReadFile(pngPath)
		if err != nil {
			return "", err
		}
		return Kitty(data, cols, rows), nil
	case ProtoITerm:
		data, err := os.ReadFile(pngPath)
		if err != nil {
			return "", err
		}
		return ITerm2(data, cols, rows), nil
	case ProtoSixel:
		img, err := loadPNG(pngPath)
		if err != nil {
			return "", err
		}
		// assume ~10x20 px cells
		return Sixel(Fit(img, cols*10, rows*20)), nil
	case ProtoChafa:
		if r.Chafa != "" && r.Runner != nil {
			out, err := r.Runner.Output(ctx, execx.Cmd{Name: r.Chafa, Args: []string{
				"--format=symbols", "--animate=off", "--polite=on",
				fmt.Sprintf("--size=%dx%d", cols, rows), pngPath}})
			if err == nil {
				return strings.TrimRight(out, "\n"), nil
			}
		}
		fallthrough
	case ProtoBlocks:
		img, err := loadPNG(pngPath)
		if err != nil {
			return "", err
		}
		return HalfBlocks(img, cols, rows), nil
	default:
		return "", nil
	}
}

func loadPNG(p string) (image.Image, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}

// Kitty encodes PNG data with the Kitty graphics protocol (chunked base64).
func Kitty(png []byte, cols, rows int) string {
	enc := base64.StdEncoding.EncodeToString(png)
	var b strings.Builder
	const chunk = 4096
	for i := 0; i < len(enc); i += chunk {
		end := i + chunk
		if end > len(enc) {
			end = len(enc)
		}
		more := 0
		if end < len(enc) {
			more = 1
		}
		if i == 0 {
			fmt.Fprintf(&b, "\x1b_Gf=100,a=T,q=2,c=%d,r=%d,m=%d;%s\x1b\\", cols, rows, more, enc[i:end])
		} else {
			fmt.Fprintf(&b, "\x1b_Gm=%d;%s\x1b\\", more, enc[i:end])
		}
	}
	return b.String()
}

// ITerm2 encodes PNG data with the iTerm2 inline image protocol.
func ITerm2(png []byte, cols, rows int) string {
	return fmt.Sprintf("\x1b]1337;File=inline=1;size=%d;width=%d;height=%d;preserveAspectRatio=1:%s\a",
		len(png), cols, rows, base64.StdEncoding.EncodeToString(png))
}

// Fit scales img (area-average) to fit within w×h pixels, preserving aspect.
func Fit(img image.Image, w, h int) image.Image {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw == 0 || sh == 0 || w <= 0 || h <= 0 {
		return img
	}
	scale := min(float64(w)/float64(sw), float64(h)/float64(sh))
	if scale > 1 {
		scale = 1
	}
	dw, dh := max(1, int(float64(sw)*scale)), max(1, int(float64(sh)*scale))
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		y0, y1 := b.Min.Y+y*sh/dh, b.Min.Y+(y+1)*sh/dh
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < dw; x++ {
			x0, x1 := b.Min.X+x*sw/dw, b.Min.X+(x+1)*sw/dw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, bl, a, n uint32
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					cr, cg, cb, ca := img.At(xx, yy).RGBA()
					r, g, bl, a, n = r+cr, g+cg, bl+cb, a+ca, n+1
				}
			}
			dst.Set(x, y, color.RGBA64{uint16(r / n), uint16(g / n), uint16(bl / n), uint16(a / n)})
		}
	}
	return dst
}

// HalfBlocks renders an image as truecolor "▀" cells (2 pixel rows per cell),
// letterboxed to fit cols×rows. Pure Go; no external tools.
func HalfBlocks(img image.Image, cols, rows int) string {
	small := Fit(img, cols, rows*2)
	// Fit never upscales; upscale small images for readability.
	if b := small.Bounds(); b.Dx() < cols && b.Dy() < rows*2 {
		small = upscale(img, cols, rows*2)
	}
	b := small.Bounds()
	var out strings.Builder
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		for x := b.Min.X; x < b.Max.X; x++ {
			t := rgb(small.At(x, y))
			bt := t
			if y+1 < b.Max.Y {
				bt = rgb(small.At(x, y+1))
			}
			fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀", t[0], t[1], t[2], bt[0], bt[1], bt[2])
		}
		out.WriteString("\x1b[0m")
		if y+2 < b.Max.Y {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func upscale(img image.Image, w, h int) image.Image {
	b := img.Bounds()
	scale := min(float64(w)/float64(b.Dx()), float64(h)/float64(b.Dy()))
	dw, dh := max(1, int(float64(b.Dx())*scale)), max(1, int(float64(b.Dy())*scale))
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			dst.Set(x, y, img.At(b.Min.X+x*b.Dx()/dw, b.Min.Y+y*b.Dy()/dh))
		}
	}
	return dst
}

func rgb(c color.Color) [3]uint8 {
	r, g, b, a := c.RGBA()
	if a == 0 {
		return [3]uint8{0x11, 0x11, 0x11}
	}
	return [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
}

// Sixel encodes an image as DEC sixel graphics using a 6x6x6 color cube
// plus 40 grays (256 colors).
func Sixel(img image.Image) string {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	pal := sixelPalette()
	idx := make([]uint8, w*h)
	used := make([]bool, len(pal))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := rgb(img.At(b.Min.X+x, b.Min.Y+y))
			i := nearest(pal, c)
			idx[y*w+x] = i
			used[i] = true
		}
	}
	var out bytes.Buffer
	out.WriteString("\x1bPq")
	fmt.Fprintf(&out, "\"1;1;%d;%d", w, h)
	for i, c := range pal {
		if used[i] {
			fmt.Fprintf(&out, "#%d;2;%d;%d;%d", i, int(c[0])*100/255, int(c[1])*100/255, int(c[2])*100/255)
		}
	}
	for band := 0; band < h; band += 6 {
		first := true
		for ci := range pal {
			if !used[ci] {
				continue
			}
			row := make([]byte, w)
			hit := false
			for x := 0; x < w; x++ {
				var bits byte
				for k := 0; k < 6 && band+k < h; k++ {
					if idx[(band+k)*w+x] == uint8(ci) {
						bits |= 1 << k
					}
				}
				row[x] = 63 + bits
				if bits != 0 {
					hit = true
				}
			}
			if !hit {
				continue
			}
			if !first {
				out.WriteByte('$')
			}
			first = false
			fmt.Fprintf(&out, "#%d", ci)
			writeRLE(&out, row)
		}
		out.WriteByte('-')
	}
	out.WriteString("\x1b\\")
	return out.String()
}

func writeRLE(out *bytes.Buffer, row []byte) {
	for i := 0; i < len(row); {
		j := i
		for j < len(row) && row[j] == row[i] {
			j++
		}
		if n := j - i; n > 3 {
			fmt.Fprintf(out, "!%d%c", n, row[i])
		} else {
			for k := 0; k < n; k++ {
				out.WriteByte(row[i])
			}
		}
		i = j
	}
}

var sixelPalette = sync.OnceValue(func() [][3]uint8 {
	var p [][3]uint8
	lv := []uint8{0, 51, 102, 153, 204, 255}
	for _, r := range lv {
		for _, g := range lv {
			for _, b := range lv {
				p = append(p, [3]uint8{r, g, b})
			}
		}
	}
	for i := 0; i < 40; i++ {
		v := uint8(8 + i*6)
		p = append(p, [3]uint8{v, v, v})
	}
	return p
})

func nearest(pal [][3]uint8, c [3]uint8) uint8 {
	best, bd := 0, 1<<30
	for i, p := range pal {
		dr, dg, db := int(p[0])-int(c[0]), int(p[1])-int(c[1]), int(p[2])-int(c[2])
		if d := dr*dr + dg*dg + db*db; d < bd {
			best, bd = i, d
		}
	}
	return uint8(best)
}

// OpenCmd returns the OS command that opens a file in the default viewer.
func OpenCmd(path string) execx.Cmd {
	switch runtime.GOOS {
	case "darwin":
		return execx.Cmd{Name: "open", Args: []string{path}}
	case "windows":
		return execx.Cmd{Name: "rundll32", Args: []string{"url.dll,FileProtocolHandler", path}}
	default:
		return execx.Cmd{Name: "xdg-open", Args: []string{path}}
	}
}
