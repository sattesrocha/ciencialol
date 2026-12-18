package main

// Animação de entrada do Ciência LOL, no começo da tela de carregamento (~3,4 s):
// a tela escurece, a logo do frasco entra com um pulinho e anéis dourados, o líquido brilha e
// solta bolhas, "CIÊNCIA" aparece letra por letra, "L O L" se espalha, uma linha dourada abre,
// um brilho atravessa o título e tudo some antes das caixas dos jogadores.
// Desenhada aqui em Go: só a região do meio muda a cada quadro; o escurecimento da tela inteira é
// pintado uma vez e só a transparência dele muda.

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	introMS     = 3400.0 // animação "corrida"
	introHoldAt = 2400.0 // aqui tudo já apareceu: segura parado...
	introHold   = 2500.0 // ...por mais este tempo antes de sumir
	introTotal  = introMS + introHold
)

// tempo real (ms) → tempo da animação: entra no ritmo normal, fica parada um tempo, depois some
func introClock(real float64) float64 {
	switch {
	case real < introHoldAt:
		return real
	case real < introHoldAt+introHold:
		return introHoldAt
	}
	return real - introHold
}

var (
	introOnce  sync.Once
	introLogo  image.Image
	introFont  *opentype.Font
	introFaces = map[float64]font.Face{}
	introMu    sync.Mutex
)

func introAssets() {
	introOnce.Do(func() {
		if b, err := remoteFS.ReadFile("remote/logo.png"); err == nil {
			introLogo, _ = png.Decode(bytes.NewReader(b))
		}
		if b, err := remoteFS.ReadFile("remote/cinzel.ttf"); err == nil {
			introFont, _ = opentype.Parse(b)
		}
	})
}

func cinzel(px float64) font.Face {
	introAssets()
	px = math.Round(px*2) / 2
	introMu.Lock()
	defer introMu.Unlock()
	if f, ok := introFaces[px]; ok {
		return f
	}
	if introFont == nil {
		return ovFace(px, true)
	}
	f, err := opentype.NewFace(introFont, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return ovFace(px, true)
	}
	introFaces[px] = f
	return f
}

// ---- tempo ----

func seg(t, start, dur float64) float64 { return clamp01((t - start) / dur) }
func easeOut(x float64) float64         { return 1 - math.Pow(1-x, 3) }
func easeInOut(x float64) float64 {
	if x < .5 {
		return 4 * x * x * x
	}
	return 1 - math.Pow(-2*x+2, 3)/2
}

// keyframes simples: pares (posição 0..1, valor)
func keys(x float64, k ...float64) float64 {
	for i := 2; i < len(k); i += 2 {
		if x <= k[i] {
			a, b := k[i-2], k[i]
			if b <= a {
				return k[i+1]
			}
			return k[i-1] + (k[i+1]-k[i-1])*(x-a)/(b-a)
		}
	}
	return k[len(k)-1]
}

// transparência do escurecimento (0..1) no instante t (ms)
func introVeil(t float64) float64 {
	return easeInOut(keys(t/introMS, 0, 0, .12, 1, .82, 1, 1, 0))
}

// ---- desenho ----

type introCanvas struct {
	img *image.RGBA
	s   float64
}

func (c *introCanvas) blob(cx, cy, rx, ry float64, col color.NRGBA, alpha float64) {
	if alpha <= 0 {
		return
	}
	b := c.img.Bounds()
	for y := int(cy - ry); y <= int(cy+ry); y++ {
		for x := int(cx - rx); x <= int(cx+rx); x++ {
			if !image.Pt(x, y).In(b) {
				continue
			}
			dx, dy := (float64(x)-cx)/rx, (float64(y)-cy)/ry
			d := math.Sqrt(dx*dx + dy*dy)
			if d >= 1 {
				continue
			}
			a := (1 - d) * (1 - d) * alpha
			blendPx(c.img, x, y, col, a)
		}
	}
}

func (c *introCanvas) ring(cx, cy, r, w float64, col color.NRGBA, alpha float64) {
	if alpha <= 0 {
		return
	}
	b := c.img.Bounds()
	R := r + w
	for y := int(cy - R - 1); y <= int(cy+R+1); y++ {
		for x := int(cx - R - 1); x <= int(cx+R+1); x++ {
			if !image.Pt(x, y).In(b) {
				continue
			}
			d := math.Hypot(float64(x)+.5-cx, float64(y)+.5-cy)
			cov := clamp01(w/2 + .5 - math.Abs(d-r))
			if cov > 0 {
				blendPx(c.img, x, y, col, cov*alpha)
			}
		}
	}
}

func (c *introCanvas) disc(cx, cy, r float64, col color.NRGBA, alpha float64) {
	b := c.img.Bounds()
	for y := int(cy - r - 1); y <= int(cy+r+1); y++ {
		for x := int(cx - r - 1); x <= int(cx+r+1); x++ {
			if !image.Pt(x, y).In(b) {
				continue
			}
			cov := clamp01(r + .5 - math.Hypot(float64(x)+.5-cx, float64(y)+.5-cy))
			if cov > 0 {
				blendPx(c.img, x, y, col, cov*alpha)
			}
		}
	}
}

// imagem (com transparência) por cima, centrada em cx,cy, com tamanho e opacidade
func (c *introCanvas) sprite(src image.Image, cx, cy, size, alpha float64) {
	n := int(size)
	if src == nil || n < 2 || alpha <= 0 {
		return
	}
	tmp := image.NewRGBA(image.Rect(0, 0, n, n))
	xdraw.ApproxBiLinear.Scale(tmp, tmp.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	ox, oy := int(cx)-n/2, int(cy)-n/2
	b := c.img.Bounds()
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			X, Y := ox+x, oy+y
			if !image.Pt(X, Y).In(b) {
				continue
			}
			i := tmp.PixOffset(x, y)
			a := tmp.Pix[i+3]
			if a == 0 {
				continue
			}
			col := color.NRGBA{uint8(int(tmp.Pix[i]) * 255 / int(a)), uint8(int(tmp.Pix[i+1]) * 255 / int(a)), uint8(int(tmp.Pix[i+2]) * 255 / int(a)), a}
			blendPx(c.img, X, Y, col, alpha)
		}
	}
}

func textWidth(f font.Face, s string) float64 { return float64(font.MeasureString(f, s)) / 64 }

func (c *introCanvas) glyph(f font.Face, x, y float64, s string, col color.NRGBA, alpha float64) {
	c.glyphW(f, x, y, s, col, alpha, 0)
}

// weight > 0 engrossa o traço (a Cinzel embutida só tem o peso normal)
func (c *introCanvas) glyphW(f font.Face, x, y float64, s string, col color.NRGBA, alpha, weight float64) {
	if alpha <= 0 {
		return
	}
	col.A = uint8(float64(col.A) * clamp01(alpha))
	offs := [][2]float64{{0, 0}}
	if weight > 0 {
		offs = [][2]float64{{0, 0}, {weight * .5, 0}, {weight, 0}, {weight * .5, -weight * .35}}
	}
	for _, o := range offs {
		d := &font.Drawer{Dst: c.img, Src: image.NewUniform(col), Face: f, Dot: fixed.Point26_6{X: fixed.Int26_6((x + o[0]) * 64), Y: fixed.Int26_6((y + o[1]) * 64)}}
		d.DrawString(s)
	}
}

type introSnow struct{ x, y, r, v, w float64 }

var (
	introFlakes   []introSnow
	introFlakesMu sync.Mutex
)

// quadro da animação no instante t (ms), do tamanho w×h (a região do meio da tela)
func renderIntro(t float64, w, h int, s float64, natal bool, hint string) *image.RGBA {
	introAssets()
	c := &introCanvas{img: image.NewRGBA(image.Rect(0, 0, w, h)), s: s}
	x := t / introMS
	wrap := keys(x, 0, 0, .06, 1, .80, 1, 1, 0)
	if wrap <= 0 {
		return c.img
	}
	cx := float64(w) / 2
	L := 150 * s
	ly := float64(h) * 0.34 // centro da logo (com folga pros anéis)
	gold := color.NRGBA{200, 170, 110, 255}
	teal := color.NRGBA{25, 211, 197, 255}

	// neve (tema de Natal), só na região, sumindo nas bordas
	if natal {
		introFlakesMu.Lock()
		if len(introFlakes) == 0 {
			r := rand.New(rand.NewSource(7))
			for i := 0; i < 70; i++ {
				introFlakes = append(introFlakes, introSnow{r.Float64(), r.Float64(), 1 + r.Float64()*2.2, .05 + r.Float64()*.12, r.Float64() * 6})
			}
		}
		for _, f := range introFlakes {
			fy := math.Mod(f.y+f.v*t/1000, 1)
			fx := f.x + math.Sin(t/900+f.w)*.01
			edge := math.Min(math.Min(fx, 1-fx), math.Min(fy, 1-fy)) * 6
			c.disc(fx*float64(w), fy*float64(h), f.r*s, color.NRGBA{255, 255, 255, 255}, .75*wrap*clamp01(edge))
		}
		introFlakesMu.Unlock()
	}

	// anéis dourados
	for i, st := range []float64{350, 630} {
		p := seg(t, st, 1300)
		if p <= 0 || p >= 1 {
			continue
		}
		e := easeOut(p)
		sc := .6 + 2.0*e
		a := keys(p, 0, 0, .1, .9, 1, 0)
		c.ring(cx, ly, L/2*sc, math.Max(1.5, 2*s), gold, a*wrap)
		_ = i
	}
	// logo: pulinho (0,55 → 1,1 → 1,0) e brilho por trás
	lp := seg(t, 150, 800)
	sc := .55
	if lp > 0 {
		if lp < .55 {
			sc = .55 + (1.1-.55)*easeOut(lp/.55)
		} else {
			sc = 1.1 - .1*easeOut((lp-.55)/.45)
		}
	}
	la := clamp01(lp*3) * wrap
	glowA := keys(lp, 0, 0, .55, .55, 1, .35)
	gc := teal
	if lp >= .55 {
		gc = lerpC(teal, gold, (lp-.55)/.45)
	}
	c.blob(cx, ly, L*.85*sc, L*.85*sc, gc, glowA*wrap)
	c.sprite(introLogo, cx, ly, L*sc, la)
	// líquido brilhando e bolhas
	gp := seg(t, 500, 1800)
	if gp > 0 {
		ga := keys(gp, 0, 0, .3, 1, .6, .4, .8, .9, 1, .5)
		c.blob(cx, ly+L*.08*sc, L*.32*sc, L*.2*sc, teal, ga*.8*wrap)
	}
	rnd := rand.New(rand.NewSource(3))
	for i := 0; i < 7; i++ {
		dx := (rnd.Float64() - .5) * .3
		rise := .35 + rnd.Float64()*.35
		dur := 900 + rnd.Float64()*500
		p := seg(t, 600+float64(i)*130, dur)
		if p <= 0 || p >= 1 {
			continue
		}
		a := keys(p, 0, 0, .15, 1, 1, 0)
		bx := cx + (dx+math.Sin(p*3+float64(i))*.04)*L
		by := ly + L*.22 - easeOut(p)*rise*L
		c.disc(bx, by, 3.5*s*(.6+.4*p), color.NRGBA{185, 255, 248, 255}, a*wrap)
	}
	// título letra por letra
	tf := cinzel(66 * s)
	title := []rune("CIÊNCIA")
	sp := 66 * s * .12
	tw := 0.0
	for i, r := range title {
		tw += textWidth(tf, string(r)) + 3*s
		if i < len(title)-1 {
			tw += sp
		}
	}
	ty := ly + L/2 + 66*s*1.15
	tx := cx - tw/2
	titleCol := color.NRGBA{226, 200, 144, 255}
	xs := make([]float64, len(title))
	xx := tx
	for i, r := range title {
		xs[i] = xx
		p := easeOut(seg(t, 900+float64(i)*70, 420))
		c.glyphW(tf, xx, ty+(1-p)*66*s*.35, string(r), titleCol, p*wrap, 3*s)
		xx += textWidth(tf, string(r)) + 3*s + sp
	}
	// brilho atravessando o título (só nas letras)
	if bp := seg(t, 1750, 800); bp > 0 && bp < 1 {
		mask := image.NewRGBA(image.Rect(0, 0, w, h))
		mc := &introCanvas{img: mask, s: s}
		for i, r := range title {
			mc.glyphW(tf, xs[i], ty, string(r), color.NRGBA{255, 255, 255, 255}, 1, 3*s)
		}
		band := tx - tw*.3 + easeInOut(bp)*tw*1.6
		bw := tw * .12
		top, bot := int(ty-66*s*1.1), int(ty+66*s*.3)
		for y := max(0, top); y < min(h, bot); y++ {
			for x := max(0, int(band-bw*2)); x < min(w, int(band+bw*2)); x++ {
				m := float64(mask.Pix[mask.PixOffset(x, y)+3]) / 255
				if m == 0 {
					continue
				}
				d := math.Abs(float64(x) + float64(y-top)*.35 - band)
				k := clamp01(1 - d/bw)
				blendPx(c.img, x, y, color.NRGBA{255, 251, 232, 255}, m*k*k*.95*wrap)
			}
		}
	}
	// "L O L" se espalhando
	if p := seg(t, 1350, 700); p > 0 {
		e := easeOut(p)
		sf := cinzel(33 * s)
		gap := 33 * s * (.1 + .45*e)
		lol := []string{"L", "O", "L"}
		lw := 0.0
		for i, l := range lol {
			lw += textWidth(sf, l)
			if i < 2 {
				lw += gap
			}
		}
		lx := cx - lw/2
		for _, l := range lol {
			c.glyphW(sf, lx, ty+33*s*1.45, l, gold, e*wrap, 1.2*s)
			lx += textWidth(sf, l) + gap
		}
	}
	// linha dourada
	if p := seg(t, 1400, 700); p > 0 {
		half := 210 * s * easeOut(p)
		yLine := ty + 33*s*2.3
		for x := int(cx - half); x <= int(cx+half); x++ {
			if x < 0 || x >= w {
				continue
			}
			k := 1 - math.Abs(float64(x)-cx)/math.Max(1, half)
			for dy := 0; dy < int(math.Max(2, 2*s)); dy++ {
				blendPx(c.img, x, int(yLine)+dy, gold, k*wrap)
			}
		}
	}
	// texto de baixo ("analisando a partida" no carregamento, "bom jogo" no começo da partida)
	if p := seg(t, 1900, 400); p > 0 {
		size, col := 13.0, color.NRGBA{160, 155, 140, 255}
		var hf font.Face = ovFace(size*s, false)
		if len([]rune(hint)) <= 12 { // saudação curta ("bom jogo"): maior e dourada
			size, col = 24, color.NRGBA{226, 200, 144, 255}
			hf = cinzel(size * s)
		}
		txt := spacedUpper(hint)
		hw := textWidth(hf, txt)
		c.glyphW(hf, cx-hw/2, ty+33*s*2.3+(size+13)*s, txt, col, p*wrap, map[bool]float64{true: 1.2 * s, false: 0}[size > 13])
	}
	return c.img
}

// escurecimento da tela inteira (pintado uma vez; a transparência muda em cada quadro)
func renderVeil(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	cx, cy := float64(w)/2, float64(h)/2
	rmax := math.Hypot(cx, cy)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			d := math.Hypot(float64(x)-cx, float64(y)-cy) / rmax
			a := .80 + .13*clamp01(d/.7)
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(2*a), uint8(5*a), uint8(12*a), uint8(255*a)
		}
	}
	return img
}

// tamanho da região da animação pra uma tela w×h
func introRect(w, h int) image.Rectangle {
	s := float64(h) / 1080
	iw, ih := int(760*s), int(640*s)
	x, y := w/2-iw/2, h/2-ih/2-int(20*s)
	return image.Rect(x, y, x+iw, y+ih)
}

// "bom jogo" → "B O M   J O G O"
func spacedUpper(s string) string {
	var out []string
	for _, word := range strings.Fields(strings.ToUpper(s)) {
		out = append(out, strings.Join(strings.Split(word, ""), " "))
	}
	return strings.Join(out, "   ")
}
