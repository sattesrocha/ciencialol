package main

// Desenho do overlay em Go puro (sem depender do Windows): gera uma imagem transparente do tamanho
// da janela do jogo, com os painéis no lugar. A janela do Windows só copia essa imagem pra tela.

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var (
	ovTitle = color.NRGBA{240, 230, 210, 255} // #f0e6d2
	ovBody  = color.NRGBA{205, 190, 145, 255} // #cdbe91
	ovDim   = color.NRGBA{160, 155, 140, 255} // #a09b8c
	ovGold  = color.NRGBA{200, 170, 110, 255} // #c8aa6e
	ovGreen = color.NRGBA{111, 207, 115, 255}
	ovRed   = color.NRGBA{235, 110, 110, 255}
	ovBlue  = color.NRGBA{100, 190, 240, 255}
	ovBg    = color.NRGBA{1, 10, 19, 222}
	ovEdge  = color.NRGBA{120, 90, 40, 255} // #785a28
	ovAllyE = color.NRGBA{46, 110, 150, 255}
	ovEnemE = color.NRGBA{150, 50, 50, 255}
)

var (
	fontOnce        sync.Once
	fontReg, fontMd *opentype.Font
	faceMu          sync.Mutex
	faces           = map[string]font.Face{}
)

func ovFace(px float64, bold bool) font.Face {
	fontOnce.Do(func() {
		fontReg, _ = opentype.Parse(goregular.TTF)
		fontMd, _ = opentype.Parse(gomedium.TTF)
	})
	px = math.Round(px*2) / 2
	key := fmt.Sprintf("%v/%v", px, bold)
	faceMu.Lock()
	defer faceMu.Unlock()
	if f, ok := faces[key]; ok {
		return f
	}
	src := fontReg
	if bold {
		src = fontMd
	}
	f, err := opentype.NewFace(src, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil
	}
	faces[key] = f
	return f
}

type ovCanvas struct {
	img    *image.RGBA
	s      float64 // escala (altura/1080)
	hits   []ovHit
	panels map[string]image.Rectangle // onde cada painel foi desenhado (pra arrastar)
}

// posição do painel: a que o jogador escolheu (arrastando) ou a padrão, sempre dentro da tela
func (c *ovCanvas) place(f ovFrame, name string, x, y, w, h int) (int, int) {
	if p, ok := f.Pos[name]; ok {
		x, y = p.X, p.Y
	}
	x = max(0, min(x, f.W-w))
	y = max(0, min(y, f.H-h))
	c.panels[name] = image.Rect(x, y, x+w, y+h)
	return x, y
}

// área clicável do overlay e o que ela faz
type ovHit struct {
	R      image.Rectangle
	Action string // "min:metrics", "max:items", ...
}

// botão quadrado com "–" (minimizar) ou "+" (abrir)
func (c *ovCanvas) button(x, y, size int, sym, action string) {
	c.box(x, y, size, size, 3*c.s, math.Max(1, c.s), color.NRGBA{30, 35, 40, 240}, ovEdge)
	w := c.textW(sym, 15, true)
	c.text(x+(size-w)/2, y+size/2+c.px(5.5), sym, 15, ovTitle, true)
	c.hits = append(c.hits, ovHit{image.Rect(x, y, x+size, y+size).Inset(-c.px(6)), action}) // margem pra acertar fácil
}

// painel minimizado: aba pequena com o nome e "+"; clicar abre, segurar e arrastar move
func (c *ovCanvas) tab(f ovFrame, name string, xLeft, xRight, y int, title string) {
	b := c.px(22)
	pad := c.px(8)
	w := pad + c.textW(title, 13.5, true) + pad + b + c.px(6)
	h := b + 2*c.px(6)
	x := xLeft
	if xLeft < 0 {
		x = xRight - w
	}
	x, y = c.place(f, name, x, y, w, h)
	c.box(x, y, w, h, 5*c.s, math.Max(1, c.s), ovBg, ovEdge)
	c.text(x+pad, y+h/2+c.px(5), title, 13.5, ovTitle, true)
	c.button(x+w-b-c.px(6), y+c.px(6), b, "+", "max:"+name)
	c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+h), "tab:" + name})
}

func (c *ovCanvas) px(v float64) int { return int(math.Round(v * c.s)) }

func (c *ovCanvas) textW(str string, size float64, bold bool) int {
	f := ovFace(size*c.s, bold)
	if f == nil {
		return 0
	}
	return font.MeasureString(f, str).Ceil()
}

// escreve com a linha de base em y; devolve a largura
func (c *ovCanvas) text(x, y int, str string, size float64, col color.NRGBA, bold bool) int {
	f := ovFace(size*c.s, bold)
	if f == nil {
		return 0
	}
	d := &font.Drawer{Dst: c.img, Src: image.NewUniform(col), Face: f, Dot: fixed.P(x, y)}
	d.DrawString(str)
	return d.Dot.X.Ceil() - x
}

func (c *ovCanvas) textRight(xr, y int, str string, size float64, col color.NRGBA, bold bool) {
	c.text(xr-c.textW(str, size, bold), y, str, size, col, bold)
}

// retângulo arredondado com borda, com antisserrilhado
func (c *ovCanvas) box(x, y, w, h int, r, bw float64, fill, edge color.NRGBA) {
	b := c.img.Bounds()
	cx, cy := float64(x)+float64(w)/2, float64(y)+float64(h)/2
	hx, hy := float64(w)/2, float64(h)/2
	for py := y; py < y+h; py++ {
		if py < b.Min.Y || py >= b.Max.Y {
			continue
		}
		for px := x; px < x+w; px++ {
			if px < b.Min.X || px >= b.Max.X {
				continue
			}
			qx := math.Abs(float64(px)+0.5-cx) - (hx - r)
			qy := math.Abs(float64(py)+0.5-cy) - (hy - r)
			d := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
			cov := clamp01(0.5 - d)
			if cov <= 0 {
				continue
			}
			t := 0.0
			if bw > 0 {
				t = clamp01(d + bw + 0.5)
			}
			col := lerpC(fill, edge, t)
			blendPx(c.img, px, py, col, cov)
		}
	}
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func lerpC(a, b color.NRGBA, t float64) color.NRGBA {
	l := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.NRGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), l(a.A, b.A)}
}

func blendPx(img *image.RGBA, x, y int, col color.NRGBA, cov float64) {
	i := img.PixOffset(x, y)
	a := float64(col.A) / 255 * cov
	p := img.Pix[i : i+4 : i+4]
	p[0] = uint8(math.Round(float64(col.R)*a + float64(p[0])*(1-a)))
	p[1] = uint8(math.Round(float64(col.G)*a + float64(p[1])*(1-a)))
	p[2] = uint8(math.Round(float64(col.B)*a + float64(p[2])*(1-a)))
	p[3] = uint8(math.Round(255*a + float64(p[3])*(1-a)))
}

// etiqueta pequena com fundo; devolve a largura
func (c *ovCanvas) pill(x, y int, str string, size float64, fg color.NRGBA, centerW int) int {
	padX, h := c.px(7), c.px(size+7)
	w := c.textW(str, size, true) + 2*padX
	if centerW > 0 {
		x += (centerW - w) / 2
	}
	bg := color.NRGBA{fg.R / 4, fg.G / 4, fg.B / 4, 235}
	c.box(x, y, w, h, 3*c.s, 0, bg, bg)
	c.text(x+padX, y+h-c.px(5.5), str, size, fg, true)
	return w
}

func fmtDec(v float64, dec int) string {
	return strings.Replace(fmt.Sprintf("%.*f", dec, v), ".", ",", 1)
}

func fmtGold(n int) string {
	sign := "+"
	if n < 0 {
		sign, n = "-", -n
	}
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return sign + s
}

func diffCol(n int) color.NRGBA {
	switch {
	case n >= 150:
		return ovGreen
	case n <= -150:
		return ovRed
	}
	return ovDim
}

// ---- quadro completo ----

func renderOverlay(f ovFrame) *image.RGBA {
	img, _, _ := renderOverlayHits(f)
	return img
}

func renderOverlayHits(f ovFrame) (*image.RGBA, []ovHit, map[string]image.Rectangle) {
	if f.W < 320 || f.H < 240 || f.W > 8192 || f.H > 8192 {
		return nil, nil, nil
	}
	c := &ovCanvas{img: image.NewRGBA(image.Rect(0, 0, f.W, f.H)), s: float64(f.H) / 1080, panels: map[string]image.Rectangle{}}
	if len(f.Slots) > 0 {
		c.drawLoading(f)
		return c.img, c.hits, c.panels
	}
	top := int(0.065 * float64(f.H))
	if f.Metrics != nil {
		if f.MinMetrics {
			c.tab(f, "metrics", -1, f.W-c.px(18), top, "Desempenho")
		} else {
			c.drawMetrics(f)
		}
	}
	if f.HasItems && len(f.Lanes) > 0 {
		if f.MinItems {
			c.tab(f, "items", c.px(18), 0, top, "Valor em itens")
		} else {
			c.drawItems(f)
		}
	}
	if f.Skill != "" {
		c.drawSkill(f)
	}
	return c.img, c.hits, c.panels
}

// Tela de carregamento: o LoL mostra o time azul (100) em cima e o vermelho (200) embaixo, 5 cards
// centralizados em cada fileira. As etiquetas ficam na faixa entre as duas fileiras: as de cima
// encostadas embaixo dos cards de cima, as de baixo encostadas em cima dos cards de baixo.
const (
	ldPitch = 0.2315 // distância entre os centros dos cards (× altura)
	ldTagW  = 0.205
	ldTagH  = 0.056
	ldTopY  = 0.442 // topo das etiquetas da fileira de cima
	ldBotY  = 0.502 // topo das etiquetas da fileira de baixo
)

func (c *ovCanvas) drawLoading(f ovFrame) {
	H := float64(f.H)
	rows := map[int][]ovSlot{}
	for _, s := range f.Slots {
		rows[s.Team] = append(rows[s.Team], s)
	}
	for ri, team := range []int{100, 200} {
		list := rows[team]
		n := len(list)
		y := int(ldTopY * H)
		if ri == 1 {
			y = int(ldBotY * H)
		}
		w, h := int(ldTagW*H), int(ldTagH*H)
		for i, s := range list {
			cx := float64(f.W)/2 + (float64(i)-float64(n-1)/2)*ldPitch*H
			x := int(cx) - w/2
			edge := ovEnemE
			if s.Ally {
				edge = ovAllyE
			}
			if s.Me {
				edge = ovGold
			}
			c.box(x, y, w, h, 5*c.s, math.Max(1, 1.5*c.s), ovBg, edge)
			pad := c.px(9)
			rank := s.Rank
			if !s.Ready {
				rank = "…"
			} else if rank == "" {
				rank = "Sem elo"
			}
			c.text(x+pad, y+c.px(22), rank, 15, ovTitle, true)
			if s.WR >= 0 {
				col := ovDim
				if s.WR >= 53 {
					col = ovGreen
				} else if s.WR <= 47 {
					col = ovRed
				}
				c.textRight(x+w-pad, y+c.px(22), fmt.Sprintf("%d%%", s.WR), 15, col, true)
			}
			txt, kind := slotBadge(s)
			yy := y + c.px(30)
			switch kind {
			case "good":
				if s.Ally || s.Me {
					c.pill(x+pad, yy, txt, 12, ovGold, 0)
				} else {
					c.pill(x+pad, yy, txt, 12, ovRed, 0)
				}
			case "bad":
				if s.Ally || s.Me {
					c.pill(x+pad, yy, txt, 12, ovRed, 0)
				} else {
					c.pill(x+pad, yy, txt, 12, ovGreen, 0)
				}
			case "info":
				c.pill(x+pad, yy, txt, 12, ovBlue, 0)
			default:
				if txt != "" {
					c.text(x+pad, yy+c.px(14), txt, 12.5, ovDim, false)
				}
			}
		}
	}
}

func (c *ovCanvas) drawMetrics(f ovFrame) {
	m := f.Metrics
	w := c.px(250)
	x, y := f.W-w-c.px(18), int(0.065*float64(f.H))
	type row struct {
		label, val string
		cur, avg   float64
		avgTxt     string
	}
	rows := []row{
		{"Farm/min", fmtDec(m.CSMin, 1), m.CSMin, m.AvgCS, fmtDec(m.AvgCS, 1)},
		{"Ouro/min", fmtDec(m.GoldMin, 0), m.GoldMin, m.AvgGold, fmtDec(m.AvgGold, 0)},
		{"Visão/min", fmtDec(m.VisMin, 1), m.VisMin, m.AvgVis, fmtDec(m.AvgVis, 1)},
	}
	kp := "—"
	if m.KP >= 0 {
		kp = fmt.Sprintf("%.0f%%", m.KP)
	}
	lh := c.px(24)
	h := c.px(40) + lh*(len(rows)+1)
	note := ""
	switch m.AvgFrom {
	case "com o campeão":
		note = "média: suas partidas com ele"
	case "geral":
		note = "média: suas últimas partidas"
	}
	if note != "" {
		h += c.px(18)
	}
	x, y = c.place(f, "metrics", x, y, w, h)
	c.box(x, y, w, h, 6*c.s, math.Max(1, c.s), ovBg, ovEdge)
	pad := c.px(12)
	mm := int(m.Min)
	defer func() { c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+c.px(40)), "drag:metrics"}) }()
	c.text(x+pad, y+c.px(25), "Desempenho", 15, ovTitle, true)
	bs := c.px(22)
	c.button(x+w-pad-bs, y+c.px(9), bs, "–", "min:metrics")
	c.textRight(x+w-pad-bs-c.px(8), y+c.px(25), fmt.Sprintf("%d:%02d", mm, int((m.Min-float64(mm))*60)), 13, ovDim, false)
	yy := y + c.px(40) + lh - c.px(6)
	valX := x + c.px(118)
	for _, r := range rows {
		c.text(x+pad, yy, r.label, 13.5, ovBody, false)
		col := ovTitle
		if r.avg > 0 {
			if r.cur >= r.avg {
				col = ovGreen
			} else {
				col = ovRed
			}
			c.textRight(x+w-pad, yy, "média "+r.avgTxt, 12, ovDim, false)
		}
		c.text(valX, yy, r.val, 14.5, col, true)
		yy += lh
	}
	c.text(x+pad, yy, "Part. abates", 13.5, ovBody, false)
	c.text(valX, yy, kp, 14.5, ovTitle, true)
	if note != "" {
		c.text(x+pad, yy+c.px(20), note, 11.5, ovDim, false)
	}
}

func (c *ovCanvas) drawItems(f ovFrame) {
	w := c.px(300)
	x, y := c.px(18), int(0.065*float64(f.H))
	lh := c.px(23)
	h := c.px(40) + lh*(len(f.Lanes)+1) + c.px(4)
	x, y = c.place(f, "items", x, y, w, h)
	c.box(x, y, w, h, 6*c.s, math.Max(1, c.s), ovBg, ovEdge)
	defer func() { c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+c.px(40)), "drag:items"}) }()
	pad := c.px(12)
	c.text(x+pad, y+c.px(25), "Valor em itens", 15, ovTitle, true)
	bs := c.px(22)
	c.button(x+w-pad-bs, y+c.px(9), bs, "–", "min:items")
	c.textRight(x+w-pad-bs-c.px(8), y+c.px(25), "você x rival", 12, ovDim, false)
	yy := y + c.px(40) + lh - c.px(6)
	for _, l := range f.Lanes {
		xx := x + pad
		if l.Lane != "" {
			c.text(xx, yy, l.Lane, 12.5, ovDim, false)
			xx += c.px(66)
		}
		names := l.Mine + " x " + l.Them
		for c.textW(names, 13.5, false) > x+w-pad-c.px(64)-xx && len([]rune(names)) > 6 {
			r := []rune(names)
			names = string(r[:len(r)-2]) + "…"
			names = strings.Replace(names, "……", "…", 1)
		}
		c.text(xx, yy, names, 13.5, ovBody, false)
		c.textRight(x+w-pad, yy, fmtGold(l.Diff), 14, diffCol(l.Diff), true)
		yy += lh
	}
	sep := yy - lh + c.px(9)
	c.box(x+pad, sep, w-2*pad, int(math.Max(1, c.s)), 0, 0, color.NRGBA{60, 60, 65, 255}, color.NRGBA{60, 60, 65, 255})
	yy += c.px(4)
	c.text(x+pad, yy, "Time", 14, ovTitle, true)
	c.textRight(x+w-pad, yy, fmtGold(f.TeamDiff), 15, diffCol(f.TeamDiff), true)
}

func (c *ovCanvas) drawSkill(f ovFrame) {
	label := fmt.Sprintf("Nível %d · evolua", f.Level)
	key := c.px(34)
	pad := c.px(12)
	tw := c.textW(label, 15, true)
	w := pad + tw + c.px(10) + key + pad
	h := key + 2*c.px(7)
	x := f.W/2 - w/2
	y := int(0.775*float64(f.H)) - h/2
	x, y = c.place(f, "skill", x, y, w, h)
	c.box(x, y, w, h, 6*c.s, math.Max(1, c.s), ovBg, ovEdge)
	c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+h), "drag:skill"})
	c.text(x+pad, y+h/2+c.px(5.5), label, 15, ovTitle, true)
	kx, ky := x+pad+tw+c.px(10), y+c.px(7)
	c.box(kx, ky, key, key, 4*c.s, math.Max(2, 2*c.s), color.NRGBA{42, 36, 16, 255}, color.NRGBA{240, 192, 64, 255})
	kw := c.textW(f.Skill, 19, true)
	c.text(kx+(key-kw)/2, ky+key/2+c.px(7), f.Skill, 19, ovTitle, true)
}
