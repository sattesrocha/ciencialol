package main

// Desenho do overlay em Go puro (sem depender do Windows): gera uma imagem transparente do tamanho
// da janela do jogo, com os painéis no lugar. A janela do Windows só copia essa imagem pra tela.

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"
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
	switch {
	case xLeft == -2: // centralizada
		x = f.W/2 - w/2
	case xLeft < 0:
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
	if f.Loading {
		if c.drawLoadingCards(f) {
			return c.img, c.hits, c.panels
		}
		if len(f.Players) > 0 {
			if f.ScoutOpen {
				c.drawScout(f)
			} else {
				c.tab(f, "scout", -2, 0, int(0.06*float64(f.H)), "Partida")
			}
		}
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
	if len(f.Players) > 0 {
		if f.ScoutOpen {
			c.drawScout(f)
		} else {
			c.tab(f, "scout", -2, 0, int(0.065*float64(f.H)), "Partida")
		}
	}
	return c.img, c.hits, c.panels
}

var (
	iconMu    sync.Mutex
	iconCache = map[string]*image.RGBA{} // ícone já reduzido, por imagem e tamanho
)

// ícone do campeão reduzido com boa qualidade e cantos arredondados
func scaledIcon(src image.Image, size int) *image.RGBA {
	key := fmt.Sprintf("%p/%d", src, size)
	iconMu.Lock()
	defer iconMu.Unlock()
	if im, ok := iconCache[key]; ok {
		return im
	}
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	if len(iconCache) > 200 {
		iconCache = map[string]*image.RGBA{}
	}
	iconCache[key] = dst
	return dst
}

func (c *ovCanvas) icon(src image.Image, x, y, size int, edge color.NRGBA) {
	if src == nil {
		bg := color.NRGBA{30, 35, 40, 255}
		c.box(x, y, size, size, 5*c.s, math.Max(1, c.s), bg, edge)
		return
	}
	c.picture(src, x, y, size, size, 5*c.s, edge, 1.5*c.s, 0)
}

// imagem recortada pra cobrir w×h (sem distorcer), cantos arredondados, borda opcional e, se fade>0,
// escurecendo nos últimos "fade" pixels de baixo (pro texto por cima ficar legível)
func (c *ovCanvas) picture(src image.Image, x, y, w, h int, r float64, edge color.NRGBA, bw float64, fade int) {
	sb := src.Bounds()
	// recorte central com a proporção do destino (puxado pra cima: o rosto costuma ficar no alto)
	sw, sh := sb.Dx(), sb.Dy()
	cw, ch := sw, sw*h/w
	if ch > sh {
		ch, cw = sh, sh*w/h
	}
	ox := sb.Min.X + (sw-cw)/2
	oy := sb.Min.Y + (sh-ch)/4
	crop := image.Rect(ox, oy, ox+cw, oy+ch)
	key := fmt.Sprintf("%p/%dx%d", src, w, h)
	iconMu.Lock()
	im, ok := iconCache[key]
	if !ok {
		im = image.NewRGBA(image.Rect(0, 0, w, h))
		xdraw.CatmullRom.Scale(im, im.Bounds(), src, crop, xdraw.Src, nil)
		if len(iconCache) > 200 {
			iconCache = map[string]*image.RGBA{}
		}
		iconCache[key] = im
	}
	iconMu.Unlock()
	b := c.img.Bounds()
	hx, hy := float64(w)/2, float64(h)/2
	for py := 0; py < h; py++ {
		dark := 0.0
		if fade > 0 && py > h-fade {
			dark = float64(py-(h-fade)) / float64(fade)
			dark = dark * dark * 0.92
		}
		for px := 0; px < w; px++ {
			X, Y := x+px, y+py
			if X < b.Min.X || Y < b.Min.Y || X >= b.Max.X || Y >= b.Max.Y {
				continue
			}
			qx := math.Abs(float64(px)+0.5-hx) - (hx - r)
			qy := math.Abs(float64(py)+0.5-hy) - (hy - r)
			d := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
			cov := clamp01(0.5 - d)
			if cov <= 0 {
				continue
			}
			i := im.PixOffset(px, py)
			a := im.Pix[i+3]
			if a == 0 {
				continue
			}
			col := color.NRGBA{uint8(int(im.Pix[i]) * 255 / int(a)), uint8(int(im.Pix[i+1]) * 255 / int(a)), uint8(int(im.Pix[i+2]) * 255 / int(a)), a}
			if dark > 0 {
				col = lerpC(col, color.NRGBA{ovBg.R, ovBg.G, ovBg.B, 255}, dark)
			}
			if bw > 0 {
				if t := clamp01(d + bw + 0.5); t > 0 {
					col = lerpC(col, edge, t)
				}
			}
			blendPx(c.img, X, Y, col, cov)
		}
	}
}

var ovGroupCol = []color.NRGBA{{192, 132, 252, 255}, {45, 212, 191, 255}, {251, 146, 60, 255}, {244, 114, 182, 255}}

func badgeCol(kind string) color.NRGBA {
	switch kind {
	case "good":
		return ovGold
	case "bad":
		return ovRed
	case "info":
		return ovBlue
	}
	if strings.HasPrefix(kind, "group") {
		i := int(kind[len(kind)-1]-'1') % len(ovGroupCol)
		return ovGroupCol[i]
	}
	return ovDim
}

func wrCol(wr int) color.NRGBA {
	switch {
	case wr < 0:
		return ovDim
	case wr >= 53:
		return ovGreen
	case wr <= 47:
		return ovRed
	}
	return ovBody
}

// corta o texto até caber na largura
func (c *ovCanvas) fit(str string, size float64, bold bool, w int) string {
	if c.textW(str, size, bold) <= w {
		return str
	}
	r := []rune(str)
	for len(r) > 1 && c.textW(string(r)+"…", size, bold) > w {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

// Tela de carregamento do LoL (medida num print 1920×1080; a tela escala pela altura e fica
// centralizada): seu time na fileira de cima, inimigos embaixo, 5 cards em cada uma, na ordem das
// rotas. As informações ficam numa caixa por cima da parte de baixo da arte de cada card,
// acima do nome da skin.
const (
	lsPitch = 296.0 / 1080 // distância entre os centros dos cards
	lsOffX  = -5.0 / 1080  // o card do meio fica 5 px à esquerda do centro
	lsBoxW  = 232.0 / 1080
	lsTop1  = 208.0 / 1080 // caixa da fileira de cima: de 208 a 388
	lsTop2  = 731.0 / 1080 // fileira de baixo: de 731 a 911
	lsBoxH  = 180.0 / 1080
)

var posOrder = map[string]int{"Topo": 0, "Selva": 1, "Meio": 2, "Atirador": 3, "Suporte": 4}

func sortByPos(l []ovPlayer) {
	for _, p := range l {
		if _, ok := posOrder[p.Pos]; !ok {
			return // sem rota (ARAM etc.): fica na ordem do LoL
		}
	}
	sort.SliceStable(l, func(i, j int) bool { return posOrder[l[i].Pos] < posOrder[l[j].Pos] })
}

func (c *ovCanvas) drawLoadingCards(f ovFrame) bool {
	var mine, them []ovPlayer
	for _, p := range f.Players {
		if p.Ally {
			mine = append(mine, p)
		} else {
			them = append(them, p)
		}
	}
	if len(mine) != 5 || len(them) != 5 {
		return false
	}
	sortByPos(mine)
	sortByPos(them)
	H := float64(f.H)
	w, h := int(lsBoxW*H), int(lsBoxH*H)
	for row, list := range [][]ovPlayer{mine, them} {
		top := int(lsTop1 * H)
		if row == 1 {
			top = int(lsTop2 * H)
		}
		for i, p := range list {
			cx := float64(f.W)/2 + lsOffX*H + float64(i-2)*lsPitch*H
			x := int(cx) - w/2
			edge := color.NRGBA{90, 80, 55, 255}
			bw := math.Max(1, 1.5*c.s)
			if p.Group > 0 {
				edge, bw = ovGroupCol[(p.Group-1)%len(ovGroupCol)], math.Max(2, 2*c.s)
			}
			if p.Me {
				edge, bw = ovGold, math.Max(2, 2*c.s)
			}
			c.box(x, top, w, h, 6*c.s, bw, color.NRGBA{1, 10, 19, 228}, edge)
			c.drawStats(x, top+c.px(24), w, top+h, p)
		}
	}
	return true
}

func (c *ovCanvas) pillW(str string, size float64) int { return c.textW(str, size, true) + 2*c.px(7) }

func (c *ovCanvas) textCenter(cx, y int, str string, size float64, col color.NRGBA, bold bool) {
	c.text(cx-c.textW(str, size, bold)/2, y, str, size, col, bold)
}

// Painel da partida no estilo da Blitz: um card vertical por jogador (arte do campeão, nick,
// elo, etiquetas e estatísticas), seu time numa fileira e os inimigos na outra.
const (
	scCardW = 186
	scCardH = 340
	scImgH  = 150
	scGap   = 10
)

func (c *ovCanvas) drawScout(f ovFrame) {
	var mine, them []ovPlayer
	for _, p := range f.Players {
		if p.Ally {
			mine = append(mine, p)
		} else {
			them = append(them, p)
		}
	}
	cols := max(len(mine), len(them), 5)
	pad := c.px(12)
	cw, ch, gap := c.px(scCardW), c.px(scCardH), c.px(scGap)
	label := c.px(30)
	w := 2*pad + cols*cw + (cols-1)*gap
	rowsH := label + ch
	h := c.px(8) + rowsH
	if len(them) > 0 {
		h += c.px(8) + rowsH
	} else {
		h += c.px(8) + label + c.px(10)
	}
	h += pad
	x, y := f.W/2-w/2, int(0.06*float64(f.H))
	x, y = c.place(f, "scout", x, y, w, h)
	c.box(x, y, w, h, 8*c.s, math.Max(1, c.s), color.NRGBA{1, 10, 19, 232}, ovEdge)
	defer func() { c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+label+c.px(8)), "drag:scout"}) }()
	bs := c.px(22)
	c.button(x+w-pad-bs, y+c.px(9), bs, "–", "min:scout")
	yy := y + c.px(8)
	c.text(x+pad, yy+c.px(19), "Seu time", 15, ovBlue, true)
	for i, p := range mine {
		c.drawScoutCard(x+pad+i*(cw+gap), yy+label, cw, ch, p)
	}
	yy += rowsH + c.px(8)
	if len(them) == 0 {
		c.text(x+pad, yy+c.px(19), "Inimigos", 15, ovRed, true)
		c.text(x+pad+c.px(84), yy+c.px(19), "aparecem quando a partida carregar", 13, ovDim, false)
		return
	}
	c.text(x+pad, yy+c.px(19), "Inimigos", 15, ovRed, true)
	for i, p := range them {
		c.drawScoutCard(x+pad+i*(cw+gap), yy+label, cw, ch, p)
	}
}

func (c *ovCanvas) drawScoutCard(x, y, w, h int, p ovPlayer) {
	edge := color.NRGBA{55, 58, 64, 255}
	if p.Group > 0 {
		edge = ovGroupCol[(p.Group-1)%len(ovGroupCol)]
	}
	if p.Me {
		edge = ovGold
	}
	bw := math.Max(1, 1.5*c.s)
	if p.Group > 0 || p.Me {
		bw = math.Max(2, 2*c.s)
	}
	c.box(x, y, w, h, 7*c.s, bw, color.NRGBA{10, 18, 28, 255}, edge)
	in := int(math.Ceil(bw))
	imgH := c.px(scImgH)
	art := p.tile
	if art == nil {
		art = p.icon
	}
	if art != nil {
		c.picture(art, x+in, y+in, w-2*in, imgH, 6*c.s, edge, 0, c.px(70))
	}
	cx := x + w/2
	// nick por cima da arte, campeão e rota embaixo
	name := p.Name
	if name == "" {
		name = p.Champ
	}
	ncol := ovTitle
	if p.Me {
		ncol = ovGold
	}
	c.textCenter(cx, y+imgH-c.px(8), c.fit(name, 15.5, true, w-c.px(16)), 15.5, ncol, true)
	sub := p.Champ
	if p.Pos != "" {
		sub = strings.TrimPrefix(sub+" · "+p.Pos, " · ")
	}
	if sub == "" {
		sub = "Escolhendo…"
	}
	c.textCenter(cx, y+imgH+c.px(13), c.fit(sub, 12, false, w-c.px(16)), 12, ovDim, false)
	c.drawStats(x, y+imgH+c.px(38), w, y+h, p)
}

// elo, temporada, etiquetas e rodapé (com o campeão, KDA, últimas partidas) de um jogador;
// top = linha de base do elo, bottom = fim da área
func (c *ovCanvas) drawStats(x, top, w, bottom int, p ovPlayer) {
	cx := x + w/2
	yy := top
	rank := p.Rank
	switch {
	case !p.Ready && !p.RankReady:
		rank = "…"
	case rank == "":
		rank = "Sem elo"
	case rank != "Sem elo":
		rank += fmt.Sprintf(" · %d PDL", p.LP)
	}
	c.textCenter(cx, yy, c.fit(rank, 14, true, w-c.px(12)), 14, ovTitle, true)
	if !p.Ready && !p.RankReady {
		c.textCenter(cx, yy+c.px(22), "buscando estatísticas…", 12, ovDim, false)
		return
	}
	yy += c.px(19)
	if p.SeasonWR >= 0 {
		t1, t2, t3 := "Temporada ", fmt.Sprintf("%d%%", p.SeasonWR), fmt.Sprintf(" · %d jogos", p.SeasonN)
		if p.Flex {
			t1 = "Flex "
		}
		tw := c.textW(t1, 12, false) + c.textW(t2, 12.5, true) + c.textW(t3, 12, false)
		xx := cx - tw/2
		xx += c.text(xx, yy, t1, 12, ovDim, false)
		xx += c.text(xx, yy, t2, 12.5, wrCol(p.SeasonWR), true)
		c.text(xx, yy, t3, 12, ovDim, false)
	} else {
		c.textCenter(cx, yy, "Sem ranqueada", 12, ovDim, false)
	}
	// etiquetas, centralizadas, até 2 linhas
	yy += c.px(10)
	var line []ovBadge
	lineW := 0
	rows := 0
	flush := func() {
		if len(line) == 0 || rows >= 2 {
			return
		}
		xx := cx - lineW/2
		for _, b := range line {
			xx += c.pill(xx, yy, b.Text, 11.5, badgeCol(b.Kind), 0) + c.px(5)
		}
		yy += c.px(23)
		rows++
		line, lineW = nil, 0
	}
	for _, b := range p.Badges {
		bwid := c.pillW(b.Text, 11.5)
		if lineW > 0 && lineW+c.px(5)+bwid > w-c.px(12) {
			flush()
		}
		if lineW > 0 {
			lineW += c.px(5)
		}
		line = append(line, b)
		lineW += bwid
	}
	flush()
	if !p.Ready {
		c.textCenter(cx, yy+c.px(14), "buscando histórico…", 12, ovDim, false)
		return
	}
	// rodapé: com o campeão e KDA; últimas partidas com barra de vitórias
	pad := c.px(10)
	by := bottom - c.px(54)
	if p.ChampN > 0 {
		cwr := p.ChampW * 100 / p.ChampN
		xx := x + pad
		xx += c.text(xx, by, fmt.Sprintf("%d%%", cwr), 13, wrCol(cwr), true)
		c.text(xx+c.px(4), by, fmt.Sprintf("com ele (%d)", p.ChampN), 11.5, ovDim, false)
	} else if p.RecentN > 0 {
		c.text(x+pad, by, "1ª vez com ele", 11.5, ovDim, false)
	}
	if p.KDA != "" {
		c.textRight(x+w-pad, by, fmtDec(p.KDARatio, 2)+" KDA", 12.5, ovBody, true)
	}
	if p.RecentN > 0 {
		ly := by + c.px(19)
		c.text(x+pad, ly, fmt.Sprintf("Últimas %d", p.RecentN), 11.5, ovDim, false)
		c.textRight(x+w-pad, ly, fmt.Sprintf("%dV %dD", p.RecentW, p.RecentN-p.RecentW), 12, wrCol(p.RecentW*100/p.RecentN), true)
		bx, bwid, bh := x+pad, w-2*pad, c.px(5)
		bar := ly + c.px(9)
		gw := bwid * p.RecentW / p.RecentN
		red := color.NRGBA{170, 70, 70, 255}
		c.box(bx, bar, bwid, bh, 2*c.s, 0, red, red)
		if gw > 0 {
			gr := color.NRGBA{70, 170, 100, 255}
			c.box(bx, bar, gw, bh, 2*c.s, 0, gr, gr)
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
