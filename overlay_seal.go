package main

// Selo da rota no alto de cada card da tela de carregamento (cobre o losango do card do LoL).

import (
	"image"
	"image/color"
	"math"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/vector"
)

// polígonos em coordenadas de -1 a 1; cada um com a sua opacidade (o lado apagado do ícone)
type sealPoly struct {
	a   float64
	pts [][2]float64
}

func bracket(flip bool, a float64) []sealPoly {
	// cantoneira grossa (como a do ícone do topo); flip = canto de baixo à direita
	p := [][2]float64{{-1, -1}, {.55, -1}, {.2, -.62}, {-.62, -.62}, {-.62, .2}, {-1, .55}}
	sq := [][2]float64{{-.35, -.35}, {.15, -.35}, {.15, .15}, {-.35, .15}}
	if flip {
		for i := range p {
			p[i] = [2]float64{-p[i][0], -p[i][1]}
		}
		for i := range sq {
			sq[i] = [2]float64{-sq[i][0], -sq[i][1]}
		}
	}
	return []sealPoly{{a, p}, {a, sq}}
}

func sealIcon(pos string) []sealPoly {
	switch pos {
	case "Topo":
		out := bracket(false, 1)
		return append(out, sealPoly{.35, bracket(true, 1)[0].pts})
	case "Atirador":
		out := bracket(true, 1)
		return append(out, sealPoly{.35, bracket(false, 1)[0].pts})
	case "Meio":
		return []sealPoly{
			{1, [][2]float64{{.5, -1}, {1, -1}, {1, -.5}, {-.5, 1}, {-1, 1}, {-1, .5}}},
			{.35, [][2]float64{{-1, -1}, {-.15, -1}, {-1, -.15}}},
			{.35, [][2]float64{{1, 1}, {.15, 1}, {1, .15}}},
		}
	case "Selva":
		var out []sealPoly
		for _, c := range [][3]float64{{-.5, .75, -1}, {0, 1, 0}, {.5, .75, 1}} {
			x, h, lean := c[0], c[1], c[2]
			out = append(out, sealPoly{1, [][2]float64{{x - .17, .85}, {x + .17, .85}, {x + .08*lean, .85 - 1.8*h}}})
		}
		return out
	case "Suporte":
		return []sealPoly{
			{1, [][2]float64{{-.3, -.55}, {.3, -.55}, {.42, -.25}, {0, .95}, {-.42, -.25}}},
			{1, [][2]float64{{-1, -.55}, {-.5, -.55}, {-.62, -.15}, {-.35, .1}, {-.75, .1}}},
			{1, [][2]float64{{1, -.55}, {.5, -.55}, {.62, -.15}, {.35, .1}, {.75, .1}}},
		}
	}
	// rota desconhecida: só uma pedrinha
	return []sealPoly{{1, [][2]float64{{0, -.55}, {.45, 0}, {0, .55}, {-.45, 0}}}}
}

// pinta polígonos com borda suave
func (c *ovCanvas) fillPolys(cx, cy, r float64, polys []sealPoly, col color.NRGBA) {
	x0, y0 := int(math.Floor(cx-r))-1, int(math.Floor(cy-r))-1
	sz := int(math.Ceil(2*r)) + 3
	for _, p := range polys {
		if len(p.pts) < 3 {
			continue
		}
		rz := vector.NewRasterizer(sz, sz)
		for i, q := range p.pts {
			px, py := float32(cx+q[0]*r-float64(x0)), float32(cy+q[1]*r-float64(y0))
			if i == 0 {
				rz.MoveTo(px, py)
			} else {
				rz.LineTo(px, py)
			}
		}
		rz.ClosePath()
		cc := col
		cc.A = uint8(float64(col.A) * p.a)
		// o rasterizador desenha na origem; passa por uma camada do tamanho do ícone
		layer := image.NewRGBA(image.Rect(0, 0, sz, sz))
		rz.Draw(layer, layer.Bounds(), image.NewUniform(cc), image.Point{})
		xdraw.Draw(c.img, image.Rect(x0, y0, x0+sz, y0+sz), layer, image.Point{}, xdraw.Over)
	}
}

// selo redondo no meio do topo do card, meio pra fora da borda
func (c *ovCanvas) drawSeal(cx, cy int, pos string, edge color.NRGBA, strong bool) {
	r := c.px(15)
	ring := color.NRGBA{200, 160, 80, 255}
	if strong {
		ring = edge
	}
	// sombra, fundo escuro e aro
	c.box(cx-r-c.px(2), cy-r-c.px(2), 2*r+c.px(4), 2*r+c.px(4), float64(r+c.px(2)), 0, color.NRGBA{0, 0, 0, 110}, color.NRGBA{0, 0, 0, 110})
	c.box(cx-r, cy-r, 2*r, 2*r, float64(r), math.Max(1.5, 2*c.s), color.NRGBA{14, 20, 28, 255}, ring)
	c.fillPolys(float64(cx), float64(cy), float64(r)*.58, sealIcon(pos), color.NRGBA{232, 208, 150, 255})
}
