package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"testing"
)

// imagem de teste no lugar da arte da skin (gradiente com um "personagem")
func fakeArt(seed int) image.Image {
	im := image.NewRGBA(image.Rect(0, 0, 308, 560))
	c1 := []color.RGBA{{120, 60, 160, 255}, {40, 110, 170, 255}, {170, 80, 50, 255}, {40, 140, 110, 255}, {150, 130, 60, 255}}[seed%5]
	for y := 0; y < 560; y++ {
		for x := 0; x < 308; x++ {
			k := float64(y) / 560
			r := float64(c1.R)*(1-k) + 20*k
			g := float64(c1.G)*(1-k) + 20*k
			b := float64(c1.B)*(1-k) + 40*k
			dx, dy := float64(x-154), float64(y-230)
			if dx*dx/(70*70)+dy*dy/(150*150) < 1 { // silhueta
				r, g, b = r*1.5+30, g*1.5+30, b*1.5+30
			}
			if math.Hypot(dx, float64(y-110)) < 45 {
				r, g, b = 235, 210, 180
			}
			im.Set(x, y, color.RGBA{uint8(math.Min(255, r)), uint8(math.Min(255, g)), uint8(math.Min(255, b)), 255})
		}
	}
	return im
}

func fakeRound(col color.RGBA) image.Image {
	im := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			k := 1 - math.Hypot(float64(x-32), float64(y-32))/46
			im.Set(x, y, color.RGBA{uint8(float64(col.R) * (0.5 + k)), uint8(float64(col.G) * (0.5 + k)), uint8(float64(col.B) * (0.5 + k)), 255})
		}
	}
	return im
}

func TestLoadingLook(t *testing.T) {
	ps := demoPlayers()
	for i := range ps {
		ps[i].art = fakeArt(i)
		ps[i].spells = [2]image.Image{fakeRound(color.RGBA{230, 180, 40, 255}), fakeRound(color.RGBA{60, 150, 230, 255})}
		if i%3 != 2 { // alguns sem runa (jogo ainda não respondeu)
			ps[i].runes = [2]image.Image{fakeRound(color.RGBA{200, 90, 200, 255}), fakeRound(color.RGBA{80, 200, 120, 255})}
		}
	}
	img := renderOverlay(ovFrame{W: 1920, H: 1080, Players: ps, Loading: true})
	if p := os.Getenv("OVPNG"); p != "" {
		f, _ := os.Create(p + "/carregamento2.png")
		png.Encode(f, img)
		f.Close()
	}
}

func BenchmarkLoadingFrame(b *testing.B) {
	ps := demoPlayers()
	for i := range ps {
		ps[i].art = fakeArt(i)
	}
	f := ovFrame{W: 1920, H: 1080, Players: ps, Loading: true}
	renderOverlay(f)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		renderOverlay(f)
	}
}
