package main

import (
	"encoding/json"
	"image"
	"strings"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

const ldSample = `{"activePlayer":{"riotId":"Eu#BR1","level":7,"currentGold":350.5,
 "abilities":{"Passive":{},"Q":{"abilityLevel":3},"W":{"abilityLevel":1},"E":{"abilityLevel":2},"R":{"abilityLevel":0}}},
 "allPlayers":[
  {"championName":"Garen","rawChampionName":"game_character_displayname_Garen","riotId":"Eu#BR1","team":"ORDER","position":"TOP","items":[{"itemID":1001,"count":1,"price":300},{"itemID":3071,"count":1,"price":0}],"scores":{"kills":3,"deaths":1,"assists":2,"creepScore":98,"wardScore":7.5}},
  {"championName":"Lee Sin","rawChampionName":"game_character_displayname_LeeSin","riotId":"A#1","team":"ORDER","position":"JUNGLE","items":[{"itemID":3071,"count":1}],"scores":{"kills":2,"deaths":2,"assists":4}},
  {"championName":"Ahri","rawChampionName":"game_character_displayname_Ahri","riotId":"B#1","team":"ORDER","position":"MIDDLE","items":[],"scores":{"kills":1}},
  {"championName":"Jinx","rawChampionName":"game_character_displayname_Jinx","riotId":"C#1","team":"ORDER","position":"BOTTOM","items":[],"scores":{}},
  {"championName":"Thresh","rawChampionName":"game_character_displayname_Thresh","riotId":"D#1","team":"ORDER","position":"UTILITY","items":[],"scores":{}},
  {"championName":"Darius","rawChampionName":"game_character_displayname_Darius","riotId":"E#1","team":"CHAOS","position":"TOP","items":[{"itemID":3071,"count":1},{"itemID":1001,"count":1}],"scores":{"kills":4}},
  {"championName":"Vi","rawChampionName":"game_character_displayname_Vi","riotId":"F#1","team":"CHAOS","position":"JUNGLE","items":[],"scores":{}},
  {"championName":"Zed","rawChampionName":"game_character_displayname_Zed","riotId":"G#1","team":"CHAOS","position":"MIDDLE","items":[{"itemID":1001,"count":2}],"scores":{}},
  {"championName":"Ezreal","rawChampionName":"game_character_displayname_Ezreal","riotId":"H#1","team":"CHAOS","position":"BOTTOM","items":[],"scores":{}},
  {"championName":"Nautilus","rawChampionName":"game_character_displayname_Nautilus","riotId":"I#1","team":"CHAOS","position":"UTILITY","items":[],"scores":{}}],
 "gameData":{"gameTime":870,"gameMode":"CLASSIC"}}`

func sampleLD(t *testing.T) *ldAll {
	var d ldAll
	if err := json.Unmarshal([]byte(ldSample), &d); err != nil {
		t.Fatal(err)
	}
	return &d
}

var testPrices = map[int]int{1001: 300, 3071: 3000}

func TestOverlayItemDiff(t *testing.T) {
	d := sampleLD(t)
	lanes, team, ok := calcItemDiff(d, testPrices)
	if !ok || len(lanes) != 5 {
		t.Fatalf("lanes=%v ok=%v", lanes, ok)
	}
	if lanes[0].Lane != "Topo" || lanes[0].Diff != 0 || lanes[2].Diff != -600 {
		t.Fatalf("diferenças erradas: %+v", lanes)
	}
	if team != (3300+3000)-(3300+600) {
		t.Fatalf("time=%d", team)
	}
	if champKeyOf(&d.AllPlayers[1]) != "LeeSin" {
		t.Fatal(champKeyOf(&d.AllPlayers[1]))
	}
}

func TestOverlayMetrics(t *testing.T) {
	d := sampleLD(t)
	m, ok := calcMetrics(d, testPrices, ovAvg{CS: 7, Gold: 400, Vis: 0.4, From: "geral"})
	if !ok {
		t.Fatal("sem métricas")
	}
	if m.Min != 14.5 || int(m.CSMin*10) != 67 || int(m.KP) != 83 {
		t.Fatalf("%+v", m)
	}
}

func TestOverlayNextSkill(t *testing.T) {
	d := sampleLD(t)
	order := []string{"Q", "E", "W", "Q", "Q", "R", "Q", "E", "Q", "E", "R", "E", "E", "W", "W", "R", "W", "W"}
	// nível 7 com 6 pontos gastos (Q3 W1 E2): a ordem pede Q no 7º
	if k, lv := nextSkill(d, order); k != "Q" || lv != 7 {
		t.Fatalf("got %s %d", k, lv)
	}
	d.ActivePlayer.Level = 6
	if k, _ := nextSkill(d, order); k != "" {
		t.Fatalf("sem ponto sobrando deveria ser vazio, veio %s", k)
	}
	d.ActivePlayer.Level = 7
	d.ActivePlayer.Abilities.Q.AbilityLevel = 2 // fora da ordem: falta um Q antes
	d.ActivePlayer.Abilities.E.AbilityLevel = 3
	if k, _ := nextSkill(d, order); k != "Q" {
		t.Fatalf("got %s", k)
	}
	if k, _ := nextSkill(d, nil); k != "" {
		t.Fatal("sem ordem deveria ser vazio")
	}
}

func TestOverlaySlots(t *testing.T) {
	s := ovSlot{ChampID: 86, Ready: true}
	games := []lcuGameStats{{Champ: 86, Win: false}, {Champ: 86, Win: false}, {Champ: 1, Win: false}, {Champ: 86, Win: true}}
	fillSlotHistory(&s, games)
	if s.Streak != -3 || s.OnChamp != 3 || s.Games != 4 {
		t.Fatalf("%+v", s)
	}
	if b, k := slotBadge(s); b != "3 derrotas seguidas" || k != "bad" {
		t.Fatal(b, k)
	}
	s = ovSlot{Ready: true, Games: 20, OnChamp: 9, Streak: 1}
	if b, _ := slotBadge(s); b != "Main" {
		t.Fatal(b)
	}
	s = ovSlot{Ready: true, Games: 20, OnChamp: 0, Streak: -1}
	if b, _ := slotBadge(s); b != "Testando" {
		t.Fatal(b)
	}
	if rankName("GOLD", "II") != "Ouro II" || rankName("MASTER", "I") != "Mestre" || rankName("", "") != "Sem elo" {
		t.Fatal(rankName("GOLD", "II"))
	}
	if fmtGold(-1250) != "-1.250" || fmtGold(300) != "+300" {
		t.Fatal(fmtGold(-1250))
	}
}

func demoSlots() []ovSlot {
	mk := func(team int, champ, rank string, wr, games, on, streak int, me, ally bool) ovSlot {
		return ovSlot{Team: team, Champ: champ, Rank: rank, WR: wr, Games: games, OnChamp: on, Streak: streak, Me: me, Ally: ally, Ready: true}
	}
	return []ovSlot{
		mk(100, "Garen", "Ouro II", 54, 20, 5, 1, true, true),
		mk(100, "Lee Sin", "Prata I", 48, 20, 2, -1, false, true),
		mk(100, "Ahri", "Ouro IV", 61, 20, 11, 2, false, true),
		mk(100, "Jinx", "Platina IV", 50, 20, 0, 1, false, true),
		mk(100, "Thresh", "Sem elo", -1, 0, 0, 0, false, true),
		mk(200, "Darius", "Ouro I", 58, 20, 12, 1, false, false),
		mk(200, "Vi", "Prata II", 47, 20, 3, -1, false, false),
		mk(200, "Zed", "Platina III", 55, 20, 4, 4, false, false),
		mk(200, "Ezreal", "Esmeralda IV", 51, 20, 6, 1, false, false),
		{Team: 200, Champ: "Nautilus", WR: -1},
	}
}

// gera imagens de conferência quando OVPNG aponta pra uma pasta
func TestOverlayRender(t *testing.T) {
	d := sampleLD(t)
	m, _ := calcMetrics(d, testPrices, ovAvg{CS: 6.5, Gold: 410, Vis: 0.45, From: "com o campeão"})
	lanes, team, _ := calcItemDiff(d, testPrices)
	frames := map[string]ovFrame{
		"carregamento": {W: 1920, H: 1080, Slots: demoSlots()},
		"partida":      {W: 1920, H: 1080, Metrics: &m, Lanes: lanes, TeamDiff: team, HasItems: true, Skill: "Q", Level: 7},
		"partida-720p": {W: 1280, H: 720, Metrics: &m, Lanes: lanes, TeamDiff: team, HasItems: true, Skill: "R", Level: 6},
	}
	dir := os.Getenv("OVPNG")
	for name, f := range frames {
		img := renderOverlay(f)
		if img == nil {
			t.Fatalf("%s: sem imagem", name)
		}
		opaque := 0
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] > 0 {
				opaque++
			}
		}
		if opaque == 0 || opaque > len(img.Pix)/4/2 {
			t.Fatalf("%s: %d pixels visíveis (esperado só os painéis)", name, opaque)
		}
		if dir != "" {
			fh, _ := os.Create(filepath.Join(dir, name+".png"))
			_ = png.Encode(fh, img)
			fh.Close()
		}
	}
	if (ovFrame{W: 1920, H: 1080, Slots: demoSlots()}).sig() == (ovFrame{W: 1920, H: 1080}).sig() {
		t.Fatal("assinatura não muda")
	}
}

func TestOverlayMinimize(t *testing.T) {
	d := sampleLD(t)
	m, _ := calcMetrics(d, testPrices, ovAvg{})
	lanes, team, _ := calcItemDiff(d, testPrices)
	f := ovFrame{W: 1920, H: 1080, Metrics: &m, Lanes: lanes, TeamDiff: team, HasItems: true, Skill: "Q", Level: 7}
	_, hits, _ := renderOverlayHits(f)
	acts := map[string]bool{}
	for _, h := range hits {
		acts[h.Action] = true
		if (strings.HasPrefix(h.Action, "min:") || strings.HasPrefix(h.Action, "max:")) && h.R.Dx() > 60 { // botões são pequenos
			t.Fatalf("área clicável grande demais: %v", h)
		}
	}
	if !acts["min:metrics"] || !acts["min:items"] {
		t.Fatalf("faltam botões: %v", acts)
	}
	f.MinMetrics, f.MinItems = true, true
	img, hits, _ := renderOverlayHits(f)
	acts = map[string]bool{}
	for _, h := range hits {
		acts[h.Action] = true
	}
	if !acts["max:metrics"] || !acts["max:items"] {
		t.Fatalf("faltam abas: %v", acts)
	}
	if dir := os.Getenv("OVPNG"); dir != "" {
		fh, _ := os.Create(filepath.Join(dir, "minimizado.png"))
		_ = png.Encode(fh, img)
		fh.Close()
	}
	// clique na aba abre de novo e grava
	o := &overlayApp{path: filepath.Join(t.TempDir(), "overlay.json"), wake: make(chan struct{}, 1), cfg: ovConfig{On: true, MinMetrics: true}, hits: hits}
	for _, h := range hits {
		if h.Action == "max:metrics" {
			o.click(h.R.Min.X+2, h.R.Min.Y+2)
		}
	}
	if o.cfg.MinMetrics {
		t.Fatal("clique não abriu o painel")
	}
	if b, _ := os.ReadFile(o.path); len(b) == 0 {
		t.Fatal("não gravou")
	}
}

func TestOverlayDrag(t *testing.T) {
	d := sampleLD(t)
	m, _ := calcMetrics(d, testPrices, ovAvg{})
	f := ovFrame{W: 1920, H: 1080, Metrics: &m}
	_, hits, panels := renderOverlayHits(f)
	o := &overlayApp{path: filepath.Join(t.TempDir(), "overlay.json"), wake: make(chan struct{}, 1), cfg: ovConfig{On: true},
		hits: hits, panels: panels, lastGW: ovGameWin{W: 1920, H: 1080}}
	start := panels["metrics"].Min.Add(image.Pt(30, 15)) // no título
	o.press(start.X, start.Y)
	if o.drag == nil {
		t.Fatal("não começou a arrastar")
	}
	o.dragMove(start.X-600, start.Y+300)
	o.release()
	p, ok := o.cfg.Pos["metrics"]
	if !ok {
		t.Fatal("posição não gravada")
	}
	want := panels["metrics"].Min.Add(image.Pt(-600, 300))
	if int(p[0]*1920+0.5) != want.X || int(p[1]*1080+0.5) != want.Y {
		t.Fatalf("posição %v, queria %v", p, want)
	}
	// desenha no lugar novo
	f.Pos = o.framePos(o.cfg, 1920, 1080)
	_, _, panels2 := renderOverlayHits(f)
	if panels2["metrics"].Min != want {
		t.Fatalf("desenhou em %v", panels2["metrics"].Min)
	}
	// arrastar pra fora da tela fica preso na borda
	f.Pos = map[string]image.Point{"metrics": {5000, -50}}
	_, _, panels3 := renderOverlayHits(f)
	if r := panels3["metrics"]; r.Max.X != 1920 || r.Min.Y != 0 {
		t.Fatalf("saiu da tela: %v", r)
	}
}
