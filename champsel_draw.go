package main

// Desenho da janelinha da seleção de campeões (Go puro, como o resto do overlay).

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
)

const selBaseW = 340 // largura da janelinha (em pixels a 720p de cliente)

func renderSel(v selView, scale float64, minimized bool) (*image.RGBA, []ovHit) {
	px := func(f float64) int { return int(math.Round(f * scale)) }
	w := px(selBaseW)
	if minimized {
		h := px(34)
		c := &ovCanvas{img: image.NewRGBA(image.Rect(0, 0, w/2+px(20), h)), s: scale, panels: map[string]image.Rectangle{}}
		cw := c.img.Bounds().Dx()
		c.box(0, 0, cw, h, 6*scale, math.Max(1, scale), color.NRGBA{4, 12, 22, 240}, color.NRGBA{120, 90, 40, 220})
		col := ovGold
		label := "Ciência LOL"
		if v.Remind {
			col, label = ovRed, fmt.Sprintf("Importe! %d s", v.TimeLeft)
		}
		c.text(px(10), h/2+px(5), label, 12.5, col, true)
		c.button(cw-px(26), (h-px(18))/2, px(18), "+", "sel:min")
		return c.img, c.hits
	}
	// altura: cabeçalho + ciência + opção + counters
	sug := len(v.Sugg) > 0
	cienH := px(86)
	if sug {
		cienH = px(28) + px(34)*len(v.Sugg) + px(4)
		if v.Ciencia != nil && v.Ciencia.Key > 0 {
			cienH += px(16)
		}
	}
	h := px(36) + cienH + px(26)
	mu, muWR, muGood := matchup(v)
	if v.EnemyID > 0 {
		h += px(30) + px(30)*len(v.Beat) + px(52)
		if mu != "" {
			h += px(28)
		}
	} else if len(v.MyThreat) > 0 {
		h += px(30) + px(30)*len(v.MyThreat) + px(22)
		if len(v.MyPrey) > 0 {
			h += px(30)
		}
	} else if v.MyPos != "" {
		h += px(46)
	}
	h += px(10)
	c := &ovCanvas{img: image.NewRGBA(image.Rect(0, 0, w, h)), s: scale, panels: map[string]image.Rectangle{}}
	edge := color.NRGBA{120, 90, 40, 220}
	if v.Remind {
		edge = ovRed
	}
	c.box(0, 0, w, h, 8*scale, math.Max(1.5, 2*scale), color.NRGBA{4, 12, 22, 244}, edge)
	pad := px(12)
	// cabeçalho
	introAssets()
	if introLogo != nil {
		c.picture(introLogo, pad, px(8), px(20), px(20), 4*scale, edge, 0, 0)
	}
	c.text(pad+px(26), px(24), "Ciência LOL", 13.5, ovGold, true)
	if v.MyPos != "" {
		c.textRight(w-pad-px(26), px(24), v.MyPos, 11.5, ovDim, false)
	}
	c.button(w-pad-px(18), px(9), px(18), "–", "sel:min")
	line := color.NRGBA{120, 90, 40, 110}
	c.box(pad, px(34), w-2*pad, int(math.Max(1, scale)), 0, 0, line, line)
	// ciência
	y := px(44)
	cien := v.Ciencia
	if sug {
		// você escolheu no LoL um campeão sem ciência sorteada: as ciências dele, prontas pra importar
		c.icon(scout.iconOf(v.MyChamp), pad, y, px(20), edge)
		title := "Ciências de " + v.SuggName
		if len(v.Sugg) == 1 && strings.HasPrefix(v.Sugg[0].ID, "opgg:") {
			title = "Sem ciência de " + v.SuggName + ": op.gg"
		}
		c.text(pad+px(26), y+px(15), c.fit(title, 12.5, true, w-2*pad-px(26)), 12.5, ovGold, true)
		y += px(28)
		if cien != nil && cien.Key > 0 {
			c.text(pad, y+px(8), c.fit("A sorteada ("+cien.Nome+") é de outro campeão", 10.5, false, w-2*pad), 10.5, ovDim, false)
			y += px(16)
		}
		for _, x := range v.Sugg {
			bw := px(86) + px(56) + px(6) // Importar + Ver
			nm := c.fit(x.Nome, 12.5, true, w-2*pad-bw-px(8))
			nw := c.textW(nm, 12.5, true)
			c.text(pad, y+px(18), nm, 12.5, ovTitle, true)
			// clicar no nome abre a build no app
			c.box(pad, y+px(22), nw, int(math.Max(1, scale)), 0, 0, color.NRGBA{200, 170, 110, 90}, color.NRGBA{})
			c.hits = append(c.hits, ovHit{image.Rect(pad, y, pad+nw, y+px(28)), "sel:ver:" + x.ID})
			ib, iw := w-pad-bw, px(86)
			c.selGhost(w-pad-px(56), y+px(2), px(56), px(26), "Ver", "sel:ver:"+x.ID)
			switch {
			case v.SuggDone == x.Nome:
				c.selButton(ib, y+px(2), iw, px(26), "No LoL", "", true)
			case !x.Build:
				c.textRight(ib+iw, y+px(18), "sem build", 10.5, ovDim, false)
			case v.Importing:
				c.selButton(ib, y+px(2), iw, px(26), "…", "", false)
			default:
				c.selButton(ib, y+px(2), iw, px(26), "Importar", "sel:sug:"+x.ID, false)
			}
			y += px(34)
		}
	} else if cien == nil || cien.Key == 0 {
		c.text(pad, y+px(18), "Nenhuma ciência sorteada", 13, ovBody, true)
		c.text(pad, y+px(36), "Sorteie no app pra ter a build aqui.", 11.5, ovDim, false)
		c.selButton(pad, y+px(46), w-2*pad, px(30), "Abrir o sorteio no app", "sel:app", false)
	} else {
		isz := px(46)
		c.icon(scout.iconOf(cien.Key), pad, y, isz, edge)
		tx := pad + isz + px(10)
		c.text(tx, y+px(17), c.fit(cien.Nome, 13.5, true, w-tx-pad), 13.5, ovTitle, true)
		c.text(tx, y+px(35), c.fit(cien.Champ, 11.5, false, w-tx-pad), 11.5, ovDim, false)
		by := y + isz + px(8)
		bw := w - 2*pad
		if cien.ID != "" { // botão "Ver build" ao lado: abre a build no app
			vw := px(84)
			bw -= vw + px(6)
			c.selGhost(pad+bw+px(6), by, vw, px(30), "Ver build", "sel:ver:"+cien.ID)
		}
		switch {
		case cien.Payload == "":
			msg := "Essa ciência não tem build pra importar."
			if strings.Contains(cien.Nome, "escolha livre") {
				msg = "Buscando a build do op.gg…"
				if v.MyPos == "" {
					msg = "Sem rota definida: importe pelo app."
				}
			}
			c.text(pad, by+px(18), c.fit(msg, 11.5, false, bw), 11.5, ovDim, false)
		case v.Imported:
			c.selButton(pad, by, bw, px(30), "Build no LoL", "", true)
		case v.Importing:
			c.selButton(pad, by, bw, px(30), "Importando…", "", false)
		case v.Remind:
			c.selButton(pad, by, bw, px(30), c.fit(fmt.Sprintf("Importar! Faltam %d s", v.TimeLeft), 13, true, bw-px(10)), "sel:import", false)
		default:
			c.selButton(pad, by, bw, px(30), "Importar build", "sel:import", false)
		}
	}
	// opção: importar sozinho ao travar
	y = px(44) + cienH
	box := px(14)
	chk := color.NRGBA{30, 35, 40, 255}
	if v.ImportOnLock {
		chk = ovGold
	}
	c.box(pad, y+px(2), box, box, 3*scale, math.Max(1, scale), chk, color.NRGBA{120, 90, 40, 255})
	if v.ImportOnLock {
		c.check(pad+box/2, y+px(2)+box/2, box*7/10, color.NRGBA{20, 16, 6, 255})
	}
	c.text(pad+box+px(8), y+px(14), "Importar sozinho ao travar", 11.5, ovBody, false)
	c.hits = append(c.hits, ovHit{image.Rect(pad, y, w-pad, y+px(20)), "sel:auto"})
	if v.Status != "" && !v.Importing {
		c.textRight(w-pad, y+px(14), c.fit(v.Status, 10.5, false, px(90)), 10.5, ovRed, false)
	}
	y += px(26)
	// counters
	switch {
	case v.EnemyID > 0:
		c.box(pad, y, w-2*pad, int(math.Max(1, scale)), 0, 0, line, line)
		y += px(8)
		c.icon(scout.iconOf(v.EnemyID), pad, y, px(20), color.NRGBA{150, 50, 50, 255})
		c.text(pad+px(26), y+px(15), c.fit("Counters contra "+v.EnemyName, 12.5, true, w-2*pad-px(26)), 12.5, ovGold, true)
		y += px(30)
		if mu != "" {
			col := ovGreen
			if !muGood {
				col = ovRed
			}
			c.box(pad, y-px(2), w-2*pad, px(24), 4*scale, 0, color.NRGBA{255, 255, 255, 12}, color.NRGBA{})
			c.text(pad+px(8), y+px(15), c.fit(mu, 12, true, w-2*pad-px(56)), 12, ovBody, true)
			c.textRight(w-pad-px(8), y+px(15), fmt.Sprintf("%d%%", muWR), 12.5, col, true)
			y += px(28)
		}
		for _, x := range v.Beat {
			c.icon(scout.iconOf(x.ID), pad, y, px(24), color.NRGBA{70, 70, 75, 255})
			ncol := ovTitle
			if !x.Pickable {
				ncol = ovDim
			}
			c.text(pad+px(32), y+px(16), c.fit(x.Name, 12.5, true, px(130)), 12.5, ncol, true)
			c.textRight(w-pad, y+px(16), fmt.Sprintf("%d%%", x.WR), 13, wrCol(x.WR), true)
			if !x.Pickable {
				c.textRight(w-pad-px(40), y+px(16), "você não tem", 10.5, ovDim, false)
			} else if x.Play > 0 {
				c.textRight(w-pad-px(40), y+px(16), fmt.Sprintf("%d jogos", x.Play), 10.5, ovDim, false)
			}
			y += px(30)
		}
		if len(v.Avoid) > 0 {
			c.text(pad, y+px(14), "Ele vence:", 11, ovDim, false)
			xx := pad + px(64)
			for _, x := range v.Avoid {
				c.icon(scout.iconOf(x.ID), xx, y, px(22), color.NRGBA{150, 50, 50, 255})
				c.text(xx+px(26), y+px(15), fmt.Sprintf("%d%%", x.WR), 11.5, ovRed, true)
				xx += px(70)
			}
			y += px(30)
		}
		c.text(pad, y+px(12), "op.gg · taxa de vitória no confronto", 9.5, ovDim, false)
	case len(v.MyThreat) > 0:
		// o inimigo da rota ainda não escolheu: quem ganha do SEU campeão nessa rota
		c.box(pad, y, w-2*pad, int(math.Max(1, scale)), 0, 0, line, line)
		y += px(8)
		c.icon(scout.iconOf(v.MyChamp), pad, y, px(20), color.NRGBA{70, 120, 80, 255})
		c.text(pad+px(26), y+px(15), c.fit("Quem ganha de "+v.MyName, 12.5, true, w-2*pad-px(26)), 12.5, ovGold, true)
		y += px(30)
		for _, x := range v.MyThreat {
			c.icon(scout.iconOf(x.ID), pad, y, px(24), color.NRGBA{150, 50, 50, 255})
			c.text(pad+px(32), y+px(16), c.fit(x.Name, 12.5, true, px(130)), 12.5, ovTitle, true)
			c.textRight(w-pad, y+px(16), fmt.Sprintf("%d%%", x.WR), 13, ovRed, true)
			if x.Play > 0 {
				c.textRight(w-pad-px(40), y+px(16), fmt.Sprintf("%d jogos", x.Play), 10.5, ovDim, false)
			}
			y += px(30)
		}
		if len(v.MyPrey) > 0 {
			c.text(pad, y+px(14), "Você vence:", 11, ovDim, false)
			xx := pad + px(70)
			for _, x := range v.MyPrey {
				c.icon(scout.iconOf(x.ID), xx, y, px(22), color.NRGBA{70, 120, 80, 255})
				c.text(xx+px(26), y+px(15), fmt.Sprintf("%d%%", x.WR), 11.5, ovGreen, true)
				xx += px(68)
			}
			y += px(30)
		}
		c.text(pad, y+px(12), "op.gg · antes do inimigo da rota escolher", 9.5, ovDim, false)
	case v.MyLoading:
		c.box(pad, y, w-2*pad, int(math.Max(1, scale)), 0, 0, line, line)
		c.text(pad, y+px(22), c.fit("Buscando quem ganha de "+v.MyName+"…", 11.5, false, w-2*pad), 11.5, ovDim, false)
	case v.MyPos != "":
		c.box(pad, y, w-2*pad, int(math.Max(1, scale)), 0, 0, line, line)
		c.text(pad, y+px(22), "Counters: esperando o inimigo da sua rota", 11.5, ovDim, false)
	}
	return c.img, c.hits
}

// botão largo da janelinha (dourado; verde quando já feito)
func (c *ovCanvas) selButton(x, y, w, h int, label, action string, done bool) {
	fill, edge, tc := color.NRGBA{58, 45, 14, 250}, color.NRGBA{240, 192, 64, 255}, color.NRGBA{255, 236, 180, 255}
	if done {
		fill, edge, tc = color.NRGBA{16, 50, 30, 250}, color.NRGBA{70, 180, 105, 255}, ovGreen
	}
	if action == "" && !done {
		fill, edge, tc = color.NRGBA{28, 32, 38, 250}, color.NRGBA{70, 70, 75, 255}, ovDim
	}
	c.box(x, y, w, h, 5*c.s, math.Max(1, 1.5*c.s), fill, edge)
	tw := c.textW(label, 13, true)
	tx := x + (w-tw)/2
	if done {
		cs := c.px(12)
		tx += cs / 2
		c.check(tx-cs, y+h/2, cs, tc)
	}
	c.text(tx, y+h/2+c.px(5), label, 13, tc, true)
	if action != "" {
		c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+h), action})
	}
}

// visto (✓) desenhado à mão: a fonte não tem esse símbolo
func (c *ovCanvas) check(cx, cy, size int, col color.NRGBA) {
	t := math.Max(1.6, float64(size)/5)
	seg := func(x0, y0, x1, y1 float64) {
		n := int(math.Hypot(x1-x0, y1-y0)*2) + 1
		for i := 0; i <= n; i++ {
			f := float64(i) / float64(n)
			px, py := x0+(x1-x0)*f, y0+(y1-y0)*f
			r := t / 2
			for yy := int(py - r - 1); yy <= int(py+r+1); yy++ {
				for xx := int(px - r - 1); xx <= int(px+r+1); xx++ {
					d := math.Hypot(float64(xx)+0.5-px, float64(yy)+0.5-py)
					if a := math.Min(1, math.Max(0, r+0.5-d)); a > 0 && image.Pt(xx, yy).In(c.img.Bounds()) {
						o := c.img.RGBAAt(xx, yy)
						k := a * float64(col.A) / 255
						blend := func(dst uint8, src uint8) uint8 { return uint8(float64(dst)*(1-k) + float64(src)*k + 0.5) }
						c.img.SetRGBA(xx, yy, color.RGBA{blend(o.R, col.R), blend(o.G, col.G), blend(o.B, col.B), blend(o.A, 255)})
					}
				}
			}
		}
	}
	s := float64(size) / 2
	x, y := float64(cx), float64(cy)
	seg(x-s, y, x-s*0.25, y+s*0.7)
	seg(x-s*0.25, y+s*0.7, x+s, y-s*0.7)
}

// seu campeão (já escolhido) contra o inimigo da rota, se ele está numa das listas
func matchup(v selView) (string, int, bool) {
	if v.MyChamp <= 0 || v.EnemyID <= 0 || v.MyChamp == v.EnemyID {
		return "", 0, false
	}
	for _, x := range v.Beat {
		if x.ID == v.MyChamp {
			return v.MyName + " vence " + v.EnemyName, x.WR, true
		}
	}
	for _, x := range v.Avoid {
		if x.ID == v.MyChamp {
			return v.EnemyName + " vence " + v.MyName, x.WR, false
		}
	}
	return "", 0, false
}

// botão secundário (contorno dourado, fundo escuro)
func (c *ovCanvas) selGhost(x, y, w, h int, label, action string) {
	c.box(x, y, w, h, 5*c.s, math.Max(1, 1.5*c.s), color.NRGBA{12, 20, 32, 250}, color.NRGBA{200, 170, 110, 200})
	tw := c.textW(label, 12, true)
	c.text(x+(w-tw)/2, y+h/2+c.px(5), label, 12, color.NRGBA{240, 230, 210, 255}, true)
	c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+h), action})
}
