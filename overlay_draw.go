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
	if name != "scout" {
		x, y = c.free(f, x, y, w, h)
	}
	c.panels[name] = image.Rect(x, y, x+w, y+h)
	return x, y
}

// painéis nunca ficam um em cima do outro: se o lugar já tem painel, encosta do lado
// (de preferência à direita ou à esquerda, na mesma altura; senão embaixo ou em cima)
func (c *ovCanvas) free(f ovFrame, x, y, w, h int) (int, int) {
	gap := c.px(6)
	hits := func(r image.Rectangle) bool {
		for n, o := range c.panels {
			if n != "scout" && r.Overlaps(o.Inset(-gap+1)) {
				return true
			}
		}
		return false
	}
	want := image.Rect(x, y, x+w, y+h)
	if !hits(want) {
		return x, y
	}
	type pt struct{ x, y int }
	var cand []pt
	for _, o := range c.panels {
		cand = append(cand, pt{x, o.Max.Y + gap}, pt{x, o.Min.Y - gap - h}, pt{o.Min.X - gap - w, y}, pt{o.Max.X + gap, y},
			pt{o.Min.X, o.Max.Y + gap}, pt{o.Max.X - w, o.Max.Y + gap})
	}
	best, bd := pt{x, y}, -1
	for _, p := range cand {
		if p.x < 0 || p.y < 0 || p.x+w > f.W || p.y+h > f.H {
			continue
		}
		if hits(image.Rect(p.x, p.y, p.x+w, p.y+h)) {
			continue
		}
		// prefere ficar do lado (mesma altura), como estavam as abas minimizadas; descer custa mais
		if d := (p.x-x)*(p.x-x) + 9*(p.y-y)*(p.y-y); bd < 0 || d < bd {
			best, bd = p, d
		}
	}
	return best.x, best.y
}

// área clicável do overlay e o que ela faz
type ovHit struct {
	R      image.Rectangle
	Action string // "min:metrics", "max:items", ...
}

// botão quadrado com "–" (minimizar) ou "+" (abrir)
func (c *ovCanvas) button(x, y, size int, sym, action string) {
	c.box(x, y, size, size, 3*c.s, math.Max(1, c.s), color.NRGBA{28, 32, 38, 235}, color.NRGBA{120, 90, 40, 200})
	fs := float64(size) / c.s * 0.72
	w := c.textW(sym, fs, true)
	c.text(x+(size-w)/2, y+size/2+int(fs*c.s*0.36), sym, fs, ovTitle, true)
	c.hits = append(c.hits, ovHit{image.Rect(x, y, x+size, y+size).Inset(-c.px(7)), action}) // margem pra acertar fácil
}

// painel com faixa de título um pouco mais clara
func (c *ovCanvas) panel(x, y, w, h, head int) {
	c.box(x, y, w, h, 6*c.s, math.Max(1, c.s), color.NRGBA{4, 12, 22, 214}, color.NRGBA{120, 90, 40, 190})
	in := int(math.Max(1, c.s))
	hb := color.NRGBA{30, 28, 22, 150}
	c.box(x+in, y+in, w-2*in, head-in, 5*c.s, 0, hb, hb)
	line := color.NRGBA{120, 90, 40, 120}
	c.box(x+in, y+head, w-2*in, in, 0, 0, line, line)
}

// painel minimizado: aba pequena com o nome e "+"; clicar abre, segurar e arrastar move
func (c *ovCanvas) tab(f ovFrame, name string, xLeft, xRight, y int, title string) {
	b := c.px(16)
	pad := c.px(8)
	w := pad + c.textW(title, 11.5, true) + c.px(8) + b + c.px(5)
	h := b + 2*c.px(5)
	x := xLeft
	switch {
	case xLeft == -2: // centralizada
		x = f.W/2 - w/2
	case xLeft < 0:
		x = xRight - w
	}
	x, y = c.place(f, name, x, y, w, h)
	c.box(x, y, w, h, 5*c.s, math.Max(1, c.s), color.NRGBA{4, 12, 22, 214}, color.NRGBA{120, 90, 40, 190})
	c.text(x+pad, y+h/2+c.px(4), title, 11.5, ovGold, true)
	c.button(x+w-b-c.px(5), y+c.px(5), b, "+", "max:"+name)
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
	// miolo: longe dos cantos e da borda, a cor é só o preenchimento (sem conta de distância)
	m := int(math.Ceil(math.Max(r, bw+1))) + 1
	for py := y; py < y+h; py++ {
		if py < b.Min.Y || py >= b.Max.Y {
			continue
		}
		inRow := py >= y+m && py < y+h-m
		for px := x; px < x+w; px++ {
			if px < b.Min.X || px >= b.Max.X {
				continue
			}
			if inRow && px >= x+m && px < x+w-m {
				// trecho inteiro do miolo de uma vez
				end := x + w - m
				if end > b.Max.X {
					end = b.Max.X
				}
				fillSpan(c.img, px, end, py, fill)
				px = end - 1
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

// pinta uma linha horizontal com uma cor (com transparência), em conta inteira
func fillSpan(img *image.RGBA, x0, x1, y int, col color.NRGBA) {
	a := uint32(col.A)
	if a == 0 {
		return
	}
	ia := 255 - a
	r, g, bb := uint32(col.R)*a, uint32(col.G)*a, uint32(col.B)*a
	i := img.PixOffset(x0, y)
	for x := x0; x < x1; x++ {
		p := img.Pix[i : i+4 : i+4]
		p[0] = uint8((r + uint32(p[0])*ia + 127) / 255)
		p[1] = uint8((g + uint32(p[1])*ia + 127) / 255)
		p[2] = uint8((bb + uint32(p[2])*ia + 127) / 255)
		p[3] = uint8((a*255 + uint32(p[3])*ia + 127) / 255)
		i += 4
	}
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func lerpC(a, b color.NRGBA, t float64) color.NRGBA {
	l := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.NRGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), l(a.A, b.A)}
}

func blendPx(img *image.RGBA, x, y int, col color.NRGBA, cov float64) {
	i := img.PixOffset(x, y)
	if !(cov > 0) { // também pega NaN
		return
	}
	if cov > 1 {
		cov = 1
	}
	a := uint32(float64(col.A)*cov + 0.5)
	if a == 0 {
		return
	}
	ia := 255 - a
	p := img.Pix[i : i+4 : i+4]
	p[0] = uint8((uint32(col.R)*a + uint32(p[0])*ia + 127) / 255)
	p[1] = uint8((uint32(col.G)*a + uint32(p[1])*ia + 127) / 255)
	p[2] = uint8((uint32(col.B)*a + uint32(p[2])*ia + 127) / 255)
	p[3] = uint8((a*255 + uint32(p[3])*ia + 127) / 255)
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
		c.drawLoadingCards(f) // só as caixas em cima dos cards do LoL (nunca o painel grande)
		return c.img, c.hits, c.panels
	}
	top := int(0.065 * float64(f.H))
	if f.Metrics != nil && f.shows("metrics") {
		if f.MinMetrics {
			c.tab(f, "metrics", -1, f.W-c.px(18), top, "Desempenho")
		} else {
			c.drawMetrics(f)
		}
	}
	if f.HasItems && len(f.Lanes) > 0 && f.shows("items") {
		if f.MinItems {
			c.tab(f, "items", c.px(18), 0, top, "Valor em itens")
		} else {
			c.drawItems(f)
		}
	}
	if f.Skill != "" && f.shows("skill") {
		c.drawSkill(f)
	}
	// overlays novos (cada um pode ser minimizado numa aba)
	tabY := f.H - c.px(260)
	if f.Timers != nil && f.shows("timers") {
		if f.Min["timers"] {
			c.tab(f, "timers", -2, 0, c.px(8), "Objetivos")
		} else {
			c.drawTimers(f)
		}
	}
	if f.Core != nil && !f.Dead && f.shows("core") {
		if f.Min["core"] {
			c.tab(f, "core", -1, f.W-c.px(18), int(0.30*float64(f.H)), "Fechando item")
		} else {
			c.drawCore(f)
		}
	}
	if f.Dead && f.shows("death") {
		if f.Min["death"] {
			c.tab(f, "death", -1, f.W-c.px(18), tabY, "Renascendo")
		} else {
			c.drawDeath(f)
		}
	}
	if len(f.Alerts) > 0 && f.shows("alerts") {
		c.drawAlerts(f)
	}
	if len(f.Foe) > 0 && f.shows("foe") {
		c.drawFoe(f)
	}
	if f.Timers != nil && (f.Timers.BaronBuff > 0 || f.Timers.ElderBuff > 0) && f.shows("buffs") {
		if f.Min["buffs"] {
			nm := "Buff do Barão"
			if f.Timers.BaronBuff <= 0 {
				nm = "Buff do Ancião"
			} else if f.Timers.ElderBuff > 0 {
				nm = "Buffs"
			}
			c.tab(f, "buffs", -1, f.W-c.px(18), int(0.45*float64(f.H)), nm)
		} else {
			c.drawBuffs(f)
		}
	}
	if len(f.Players) > 0 && f.shows("scout") {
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
	// o resultado final (cantos, escurecido e borda) também fica guardado: nos próximos quadros
	// é só copiar, em vez de refazer pixel a pixel (a tela de carregamento tem 10 artes grandes)
	fkey := fmt.Sprintf("%s/%.1f/%v/%.1f/%d", key, r, edge, bw, fade)
	iconMu.Lock()
	fin, ok := finCache[fkey]
	iconMu.Unlock()
	if !ok {
		fin = image.NewRGBA(image.Rect(0, 0, w, h))
		hx, hy := float64(w)/2, float64(h)/2
		for py := 0; py < h; py++ {
			dark := 0.0
			if fade > 0 && py > h-fade {
				dark = float64(py-(h-fade)) / float64(fade)
				dark = dark * dark * 0.92
			}
			for px := 0; px < w; px++ {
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
				blendPx(fin, px, py, col, cov)
			}
		}
		iconMu.Lock()
		if len(finCache) > 120 {
			finCache = map[string]*image.RGBA{}
		}
		finCache[fkey] = fin
		iconMu.Unlock()
	}
	xdraw.Draw(c.img, image.Rect(x, y, x+w, y+h), fin, image.Point{}, xdraw.Over)
}

var finCache = map[string]*image.RGBA{}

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
	// o card do LoL tem 255×465 (fileira de cima de 65 a 530, de baixo de 588 a 1052): o nosso
	// card cobre exatamente esse espaço, com moldura própria
	lsBoxW = 259.0 / 1080
	lsTop1 = 65.0 / 1080
	lsTop2 = 588.0 / 1080
	lsBoxH = 465.0 / 1080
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

// Fileiras da tela de carregamento: o LoL põe o lado azul (100) em cima e o vermelho (200) embaixo,
// seja qual for o seu time. Dentro da fileira, na ordem das rotas.
func (c *ovCanvas) drawLoadingCards(f ovFrame) bool {
	var blue, red []ovPlayer
	for _, p := range f.Players {
		switch p.Team {
		case 100:
			blue = append(blue, p)
		case 200:
			red = append(red, p)
		}
	}
	drew := false
	H := float64(f.H)
	w, h := int(lsBoxW*H), int(lsBoxH*H)
	for row, list := range [][]ovPlayer{blue, red} {
		// lugar de cada um na fileira: pela rota (dá certo mesmo faltando alguém) ou, sem rotas, pela ordem
		slots := map[int]ovPlayer{}
		byPos := len(list) > 0
		for _, p := range list {
			if _, ok := posOrder[p.Pos]; !ok {
				byPos = false
			}
		}
		if byPos {
			for _, p := range list {
				slots[posOrder[p.Pos]] = p
			}
		} else if len(list) == 5 {
			for i, p := range list {
				slots[i] = p
			}
		}
		if len(slots) == 0 {
			continue
		}
		drew = true
		top := int(lsTop1 * H)
		if row == 1 {
			top = int(lsTop2 * H)
		}
		for i := 0; i < 5; i++ {
			p, ok := slots[i]
			if !ok {
				continue
			}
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
			_ = bw
			c.drawLoadingBox(x, top, w, h, p, edge, p.Group > 0 || p.Me)
		}
	}
	return drew
}

// cor de cada elo
var tierCol = map[string]color.NRGBA{
	"Ferro": {150, 140, 135, 255}, "Bronze": {196, 132, 92, 255}, "Prata": {176, 190, 200, 255}, "Ouro": {232, 190, 90, 255},
	"Platina": {78, 205, 190, 255}, "Esmeralda": {60, 200, 120, 255}, "Diamante": {110, 160, 250, 255}, "Mestre": {200, 110, 240, 255},
	"Grão-Mestre": {240, 90, 90, 255}, "Desafiante": {120, 220, 255, 255},
}

// fundo que começa transparente em cima (a arte do campeão aparece) e escurece pra baixo
func (c *ovCanvas) fadeBox(x, y, w, h int, r float64, fill, edge color.NRGBA, bw float64, fade float64) {
	b := c.img.Bounds()
	cx, cy := float64(x)+float64(w)/2, float64(y)+float64(h)/2
	hx, hy := float64(w)/2, float64(h)/2
	for py := y; py < y+h; py++ {
		if py < b.Min.Y || py >= b.Max.Y {
			continue
		}
		f := clamp01(float64(py-y) / (fade * float64(h)))
		f = f * f * (3 - 2*f)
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
			col := fill
			if bw > 0 {
				if t := clamp01(d + bw + 0.5); t > 0 {
					col = lerpC(fill, edge, t)
				}
			}
			blendPx(c.img, px, py, col, cov*f)
		}
	}
}

// caixa de um jogador na tela de carregamento, no estilo da Blitz
// Card inteiro da tela de carregamento: arte vertical da skin que o jogador escolheu (a mesma do
// LoL, sem esticar), escurecendo pra baixo; em cima as etiquetas; embaixo nome, feitiços e runas,
// elo e estatísticas.
func (c *ovCanvas) drawLoadingBox(x, y, w, h int, p ovPlayer, edge color.NRGBA, strong bool) {
	bw := math.Max(1.5, 1.5*c.s)
	if strong {
		bw = math.Max(2, 2.5*c.s)
	} else {
		edge = color.NRGBA{120, 92, 44, 255} // dourado escuro, como a moldura do LoL
	}
	rad := 8 * c.s
	art := p.art
	if art == nil {
		art = p.tile
	}
	c.box(x, y, w, h, rad, 0, color.NRGBA{7, 12, 22, 255}, color.NRGBA{7, 12, 22, 255})
	if art != nil {
		c.picture(art, x, y, w, h, rad, edge, bw, int(float64(h)*.62))
	} else {
		c.box(x, y, w, h, rad, bw, color.NRGBA{11, 20, 36, 255}, edge)
		if p.icon != nil {
			s := c.px(72)
			c.picture(p.icon, x+w/2-s/2, y+int(float64(h)*.18), s, s, float64(s)/2, edge, math.Max(1, c.s), 0)
		}
	}
	pad := c.px(12)
	cx := x + w/2
	c.drawSeal(cx, y, p.Pos, edge, strong)
	// etiquetas no alto, por cima da arte
	if len(p.Badges) > 0 && p.Ready {
		xx, yy, lim, rows := x+pad, y+pad, x+w-pad, 0
		for _, b := range p.Badges {
			bwid := c.pillW(b.Text, 11)
			if xx+bwid > lim {
				if rows++; rows >= 2 {
					break
				}
				xx, yy = x+pad, yy+c.px(23)
				if xx+bwid > lim {
					continue
				}
			}
			xx += c.pill(xx, yy, b.Text, 11, badgeCol(b.Kind), 0) + c.px(4)
		}
	}
	// de baixo pra cima: quanto espaço o conteúdo ocupa
	yy := y + h - c.px(200)
	name, sub := p.Name, p.Champ
	if name == "" {
		name, sub = p.Champ, ""
	}
	if p.Pos != "" {
		sub = strings.TrimPrefix(sub+" · "+p.Pos, " · ")
	}
	ncol := ovTitle
	if p.Me {
		ncol = ovGold
	}
	c.text(x+pad, yy+c.px(16), c.fit(name, 17, true, w-2*pad), 17, ncol, true)
	if sub != "" {
		c.text(x+pad, yy+c.px(33), c.fit(sub, 11.5, false, w-2*pad), 11.5, ovBody, false)
	}
	// feitiços e runas
	iy := yy + c.px(42)
	is := c.px(26)
	ix := x + pad
	for _, sp := range p.spells {
		if sp != nil {
			c.picture(sp, ix, iy, is, is, 5*c.s, color.NRGBA{120, 92, 44, 255}, math.Max(1, c.s), 0)
			ix += is + c.px(4)
		}
	}
	if p.runes[0] != nil {
		ix += c.px(6)
		ks := c.px(30)
		c.box(ix, iy-c.px(2), ks, ks, float64(ks)/2, math.Max(1, c.s), color.NRGBA{5, 9, 18, 230}, color.NRGBA{120, 92, 44, 255})
		c.picture(p.runes[0], ix+c.px(2), iy, ks-c.px(4), ks-c.px(4), float64(ks)/2, color.NRGBA{}, 0, 0)
		ix += ks + c.px(4)
		if p.runes[1] != nil {
			ss := c.px(18)
			c.picture(p.runes[1], ix, iy+c.px(5), ss, ss, float64(ss)/2, color.NRGBA{}, 0, 0)
		}
	}
	// elo
	ry := iy + c.px(50)
	tier, rest := p.Rank, ""
	if i := strings.IndexByte(p.Rank, ' '); i > 0 {
		tier, rest = p.Rank[:i], p.Rank[i:]
	}
	if tier == "Grão-Mestre" || p.Rank == "Grão-Mestre" {
		tier, rest = "Grão-Mestre", ""
	}
	tc, ok := tierCol[tier]
	switch {
	case !p.Ready && !p.RankReady:
		c.text(x+pad, ry, "buscando…", 13, ovDim, false)
		return
	case !ok:
		c.text(x+pad, ry, "Sem elo", 14.5, ovDim, true)
	default:
		xx := x + pad
		xx += c.text(xx, ry, tier+rest, 15, tc, true)
		c.text(xx, ry, fmt.Sprintf("  %d PDL", p.LP), 11, ovBody, false)
	}
	if p.SeasonWR >= 0 {
		c.textRight(x+w-pad, ry, fmt.Sprintf("%d%% · %dj", p.SeasonWR, p.SeasonN), 11.5, wrCol(p.SeasonWR), true)
	}
	if !p.Ready {
		c.text(x+pad, ry+c.px(26), "buscando histórico…", 11.5, ovDim, false)
		return
	}
	// com o campeão e KDA
	ty := ry + c.px(12)
	gap := c.px(6)
	half := (w - 2*pad - gap) / 2
	lx, rx := x+pad, x+pad+half+gap
	th := c.px(40)
	tileC := color.NRGBA{10, 18, 32, 215}
	for _, tx := range []int{lx, rx} {
		c.box(tx, ty, half, th, 6*c.s, math.Max(1, c.s), tileC, color.NRGBA{43, 69, 105, 200})
	}
	c.textCenter(lx+half/2, ty+c.px(14), "Com o campeão", 9.5, ovDim, false)
	c.textCenter(rx+half/2, ty+c.px(14), "KDA médio", 9.5, ovDim, false)
	vy := ty + c.px(33)
	if p.ChampN > 0 {
		cwr := p.ChampW * 100 / p.ChampN
		t1, t2 := fmt.Sprintf("%d%%", cwr), fmt.Sprintf(" (%d)", p.ChampN)
		tw := c.textW(t1, 15, true) + c.textW(t2, 10.5, false)
		xx := lx + half/2 - tw/2
		xx += c.text(xx, vy, t1, 15, wrCol(cwr), true)
		c.text(xx, vy, t2, 10.5, ovDim, false)
	} else {
		c.textCenter(lx+half/2, vy, "1ª vez", 13.5, ovDim, true)
	}
	if p.KDA != "" {
		kc := ovBody
		switch {
		case p.KDARatio >= 3:
			kc = ovGreen
		case p.KDARatio < 2:
			kc = ovRed
		}
		c.textCenter(rx+half/2, vy, fmtDec(p.KDARatio, 2), 15, kc, true)
	}
	// últimas partidas
	if p.RecentN > 0 {
		ly := ty + th + c.px(18)
		c.text(x+pad, ly, fmt.Sprintf("Últimas %d", p.RecentN), 10.5, ovDim, false)
		c.textRight(x+w-pad, ly, fmt.Sprintf("%dV %dD", p.RecentW, p.RecentN-p.RecentW), 11.5, wrCol(p.RecentW*100/p.RecentN), true)
		bar, bwid, bh := ly+c.px(6), w-2*pad, c.px(6)
		red, gr := color.NRGBA{232, 64, 87, 255}, color.NRGBA{47, 211, 138, 255}
		c.box(x+pad, bar, bwid, bh, 3*c.s, 0, red, red)
		if gw := bwid * p.RecentW / p.RecentN; gw > 0 {
			c.box(x+pad, bar, gw, bh, 3*c.s, 0, gr, gr)
		}
	}
	_ = cx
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

// card no visual do app: fundo azul-escuro, faixa de título com um traço na cor do card
var (
	appBg    = color.NRGBA{11, 20, 36, 236}
	appHead  = color.NRGBA{16, 30, 52, 255}
	appLine  = color.NRGBA{43, 69, 105, 255}
	appTile  = color.NRGBA{19, 34, 58, 255}
	appTitle = color.NRGBA{240, 230, 210, 255}
	appTeal  = color.NRGBA{10, 200, 185, 255}
)

func (c *ovCanvas) appCard(x, y, w, h, head int, title string, accent color.NRGBA) {
	bw := math.Max(1, c.s)
	c.box(x, y, w, h, 10*c.s, bw, appBg, appLine)
	in := int(bw)
	c.box(x+in, y+in, w-2*in, head-in, 9*c.s, 0, appHead, appHead)
	c.box(x+in, y+head, w-2*in, in, 0, 0, appLine, appLine)
	c.box(x+c.px(10), y+c.px(7), c.px(3), head-c.px(14), 1.5*c.s, 0, accent, accent)
	c.text(x+c.px(19), y+head/2+c.px(4.5), title, 12.5, appTitle, true)
}

func (c *ovCanvas) drawMetrics(f ovFrame) {
	m := f.Metrics
	w := c.px(236)
	x, y := f.W-w-c.px(16), int(0.065*float64(f.H))
	type tile struct {
		label, val string
		cur, avg   float64
		avgTxt     string
	}
	kp := "—"
	if m.KP >= 0 {
		kp = fmt.Sprintf("%.0f%%", m.KP)
	}
	tiles := []tile{
		{"Farm/min", fmtDec(m.CSMin, 1), m.CSMin, m.AvgCS, fmtDec(m.AvgCS, 1)},
		{"Ouro/min", fmtDec(m.GoldMin, 0), m.GoldMin, m.AvgGold, fmtDec(m.AvgGold, 0)},
		{"Visão/min", fmtDec(m.VisMin, 1), m.VisMin, m.AvgVis, fmtDec(m.AvgVis, 1)},
		{"Part. abates", kp, 0, 0, ""},
	}
	head, pad, gap := c.px(30), c.px(10), c.px(6)
	th := c.px(52)
	h := head + pad + 2*th + gap + pad
	note := ""
	switch m.AvgFrom {
	case "com o campeão":
		note = "média: suas partidas com ele"
	case "geral":
		note = "média: suas últimas partidas"
	}
	if note != "" {
		h += c.px(14)
	}
	x, y = c.place(f, "metrics", x, y, w, h)
	c.appCard(x, y, w, h, head, "Desempenho", appTeal)
	defer func() { c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+head), "drag:metrics"}) }()
	mm := int(m.Min)
	bs := c.px(16)
	c.button(x+w-pad-bs+c.px(4), y+(head-bs)/2, bs, "–", "min:metrics")
	c.textRight(x+w-pad-bs-c.px(4), y+head/2+c.px(4.5), fmt.Sprintf("%d:%02d", mm, int((m.Min-float64(mm))*60)), 11, ovDim, false)
	tw := (w - 2*pad - gap) / 2
	for i, t := range tiles {
		tx := x + pad + (i%2)*(tw+gap)
		ty := y + head + pad + (i/2)*(th+gap)
		c.box(tx, ty, tw, th, 7*c.s, 0, appTile, appTile)
		c.text(tx+c.px(9), ty+c.px(16), t.label, 10.5, ovDim, false)
		col := ovTitle
		if t.avg > 0 {
			col = ovRed
			if t.cur >= t.avg {
				col = ovGreen
			}
			c.textRight(tx+tw-c.px(9), ty+c.px(41), "méd. "+t.avgTxt, 10, ovDim, false)
		}
		c.text(tx+c.px(9), ty+c.px(42), t.val, 18, col, true)
	}
	if note != "" {
		c.text(x+pad, y+h-c.px(9), note, 10, ovDim, false)
	}
}

func (c *ovCanvas) drawItems(f ovFrame) {
	w := c.px(262)
	x, y := c.px(16), int(0.065*float64(f.H))
	head, lh, pad := c.px(30), c.px(24), c.px(10)
	h := head + pad + lh*len(f.Lanes) + c.px(6) + c.px(34) + pad
	x, y = c.place(f, "items", x, y, w, h)
	c.appCard(x, y, w, h, head, "Valor em itens", ovGold)
	defer func() { c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+head), "drag:items"}) }()
	bs := c.px(16)
	c.button(x+w-pad-bs+c.px(4), y+(head-bs)/2, bs, "–", "min:items")
	c.textRight(x+w-pad-bs-c.px(4), y+head/2+c.px(4), "você x rival", 10.5, ovDim, false)
	yy := y + head + pad
	for i, l := range f.Lanes {
		if i%2 == 0 {
			c.box(x+pad-c.px(4), yy, w-2*pad+c.px(8), lh, 5*c.s, 0, appTile, appTile)
		}
		by := yy + lh/2 + c.px(4)
		xx := x + pad
		if l.Lane != "" {
			c.text(xx, by, l.Lane, 10.5, ovDim, false)
			xx += c.px(54)
		}
		names := c.fit(l.Mine+" x "+l.Them, 11.5, l.Me, x+w-pad-c.px(56)-xx)
		nc := ovBody
		if l.Me { // a sua rota em destaque
			nc = ovGold
		}
		c.text(xx, by, names, 11.5, nc, l.Me)
		c.textRight(x+w-pad, by, fmtGold(l.Diff), 12.5, diffCol(l.Diff), true)
		yy += lh
	}
	// total do time num bloco com a cor do resultado
	yy += c.px(6)
	dc := diffCol(f.TeamDiff)
	tbg := color.NRGBA{dc.R / 6, dc.G / 6, dc.B / 6, 255}
	tedge := color.NRGBA{dc.R / 2, dc.G / 2, dc.B / 2, 255}
	c.box(x+pad, yy, w-2*pad, c.px(34), 7*c.s, math.Max(1, c.s), tbg, tedge)
	c.text(x+pad+c.px(10), yy+c.px(22), "Time", 12.5, appTitle, true)
	c.textRight(x+w-pad-c.px(10), yy+c.px(23), fmtGold(f.TeamDiff), 16, dc, true)
}

// mini barra de habilidades (Q W E R) com a que deve ser evoluída em destaque e os pontos de cada uma
func (c *ovCanvas) drawSkill(f ovFrame) {
	key, gap, pad := c.px(28), c.px(5), c.px(8)
	label := fmt.Sprintf("Nível %d · evolua", f.Level)
	w := 2*pad + 4*key + 3*gap
	lh := c.px(16)
	h := pad + lh + key + c.px(9) + pad
	x := f.W/2 - w/2
	y := int(0.765*float64(f.H)) - h/2
	x, y = c.place(f, "skill", x, y, w, h)
	c.box(x, y, w, h, 6*c.s, math.Max(1, c.s), color.NRGBA{4, 12, 22, 214}, color.NRGBA{120, 90, 40, 190})
	c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+h), "drag:skill"})
	c.textCenter(x+w/2, y+pad+c.px(11), label, 11, ovDim, false)
	ky := y + pad + lh + c.px(2)
	maxLv := [4]int{5, 5, 5, 3}
	for i, k := range []string{"Q", "W", "E", "R"} {
		kx := x + pad + i*(key+gap)
		on := k == f.Skill
		fill, edge, tcol := color.NRGBA{22, 26, 32, 240}, color.NRGBA{70, 70, 75, 255}, ovDim
		bw := math.Max(1, c.s)
		if on {
			fill, edge, tcol = color.NRGBA{58, 45, 14, 250}, color.NRGBA{240, 192, 64, 255}, color.NRGBA{255, 236, 180, 255}
			bw = math.Max(2, 2*c.s)
			c.box(kx-c.px(3), ky-c.px(3), key+c.px(6), key+c.px(6), 6*c.s, 0, color.NRGBA{240, 192, 64, 60}, color.NRGBA{240, 192, 64, 60})
		}
		c.box(kx, ky, key, key, 4*c.s, bw, fill, edge)
		fs := 14.0
		tw := c.textW(k, fs, true)
		c.text(kx+(key-tw)/2, ky+key/2+c.px(5), k, fs, tcol, true)
		// pontos já colocados
		n := maxLv[i]
		dot, dg := c.px(4), c.px(2)
		dx := kx + (key-(n*dot+(n-1)*dg))/2
		for j := 0; j < n; j++ {
			col := color.NRGBA{60, 60, 65, 255}
			if j < f.AbLv[i] {
				col = ovGold
			}
			c.box(dx+j*(dot+dg), ky+key+c.px(4), dot, dot, 1*c.s, 0, col, col)
		}
	}
}
