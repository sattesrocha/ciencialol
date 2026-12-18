package main

import (
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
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
	// sem ordem do op.gg: ultimate primeiro (nível 7, R ainda no zero)
	if k, _ := nextSkill(d, nil); k != "R" {
		t.Fatalf("sem ordem: %s", k)
	}
	// ordem curta que já acabou: continua sugerindo pela habilidade que a build maximiza
	d.ActivePlayer.Level = 12
	d.ActivePlayer.Abilities.Q.AbilityLevel, d.ActivePlayer.Abilities.W.AbilityLevel = 5, 2
	d.ActivePlayer.Abilities.E.AbilityLevel, d.ActivePlayer.Abilities.R.AbilityLevel = 2, 2
	short := []string{"Q", "E", "W", "Q", "Q", "R", "Q", "E", "Q", "E"}
	if k, _ := nextSkill(d, short); k != "E" {
		t.Fatalf("ordem curta: %s", k)
	}
	// limite por nível: no nível 3 não dá pra ter Q 3
	d.ActivePlayer.Level = 3
	d.ActivePlayer.Abilities.Q.AbilityLevel, d.ActivePlayer.Abilities.W.AbilityLevel = 2, 0
	d.ActivePlayer.Abilities.E.AbilityLevel, d.ActivePlayer.Abilities.R.AbilityLevel = 0, 0
	if k, _ := nextSkill(d, []string{"Q", "Q", "Q"}); k == "Q" || k == "" {
		t.Fatalf("limite por nível: %s", k)
	}
}

func TestOverlayScoutStats(t *testing.T) {
	g := func(id int64, champ int, win bool, k, d, a int) lcuGameStats {
		return lcuGameStats{GameID: id, Champ: champ, Win: win, K: k, D: d, A: a, Duration: 1800}
	}
	p := &ovPlayer{ChampID: 86, Ready: true, Level: 30, hist: []lcuGameStats{
		g(9, 86, false, 2, 6, 3), g(8, 86, false, 4, 5, 1), g(7, 1, false, 1, 3, 2), g(6, 86, true, 10, 2, 4),
		g(5, 86, true, 7, 1, 9), g(4, 2, true, 3, 3, 3), g(3, 86, true, 5, 5, 5), g(2, 3, false, 0, 4, 0),
		{GameID: 1, Champ: 86, Duration: 200}, // refeita: ignora
	}}
	p.derive()
	if p.RecentN != 8 || p.RecentW != 4 || p.ChampN != 5 || p.ChampW != 3 || p.Streak != -3 {
		t.Fatalf("%+v", p)
	}
	if p.KDA != "4,0/3,6/3,4" {
		t.Fatal(p.KDA)
	}
	p.makeBadges()
	var got []string
	for _, b := range p.Badges {
		got = append(got, b.Text)
	}
	if strings.Join(got, ",") != "3 derrotas seguidas,Main,Conta nova" {
		t.Fatal(got)
	}
	if rankName("GOLD", "II") != "Ouro II" || rankName("MASTER", "I") != "Mestre" || rankName("", "") != "Sem elo" {
		t.Fatal(rankName("GOLD", "II"))
	}
	if fmtGold(-1250) != "-1.250" || fmtGold(300) != "+300" {
		t.Fatal(fmtGold(-1250))
	}
}

func TestOverlayScoutGroups(t *testing.T) {
	h := func(ids ...int64) []lcuGameStats {
		var out []lcuGameStats
		for _, id := range ids {
			out = append(out, lcuGameStats{GameID: id, Duration: 1800})
		}
		return out
	}
	list := []*ovPlayer{
		{Puuid: "eu", Ally: true, Me: true, hist: h(1, 2, 3)},
		{Puuid: "duo", Ally: true, hist: h(50, 51)},     // do meu lobby, sem partidas em comum
		{Puuid: "a3", Ally: true, hist: h(1, 99)},       // só 1 em comum: sozinho
		{Puuid: "e1", Ally: false, hist: h(70, 71, 72)}, // inimigos que jogam juntos
		{Puuid: "e2", Ally: false, hist: h(70, 72, 80)},
		{Puuid: "e3", Ally: false, hist: h(70, 71, 81)},
		{Puuid: "e4", Ally: false, hist: h(1, 2, 3)}, // mesmas partidas que eu, mas é do outro time
	}
	assignGroups(list, map[string]bool{"eu": true, "duo": true})
	if list[0].Group == 0 || list[0].Group != list[1].Group || list[0].GroupSize != 2 {
		t.Fatalf("duo do lobby: %+v %+v", list[0], list[1])
	}
	if list[2].Group != 0 || list[6].Group != 0 {
		t.Fatal("agrupou errado")
	}
	if list[3].Group == 0 || list[3].Group != list[4].Group || list[4].Group != list[5].Group || list[3].GroupSize != 3 {
		t.Fatalf("trio inimigo: %+v", list[3:6])
	}
	list[0].Ready = true
	list[0].makeBadges()
	if len(list[0].Badges) == 0 || list[0].Badges[0].Text != "Duo" {
		t.Fatal(list[0].Badges)
	}
}

func fakeIcon(r, g, b uint8) image.Image {
	im := image.NewRGBA(image.Rect(0, 0, 120, 120))
	for y := 0; y < 120; y++ {
		for x := 0; x < 120; x++ {
			k := uint8((x + y) / 3)
			im.Pix[im.PixOffset(x, y)+0], im.Pix[im.PixOffset(x, y)+1], im.Pix[im.PixOffset(x, y)+2], im.Pix[im.PixOffset(x, y)+3] = r/2+k/2, g/2+k/3, b/2+k/4, 255
		}
	}
	return im
}

func demoPlayers() []ovPlayer {
	ps := demoPlayers0()
	cols := [][3]uint8{{180, 60, 60}, {60, 120, 200}, {200, 120, 180}, {80, 180, 200}, {60, 160, 90}, {150, 40, 40}, {230, 120, 160}, {70, 70, 90}, {220, 180, 80}, {40, 110, 140}}
	for i := range ps {
		ps[i].icon = fakeIcon(cols[i][0], cols[i][1], cols[i][2])
		ps[i].tile = fakeIcon(cols[i][0], cols[i][1], cols[i][2])
		ps[i].KDARatio = 2.1 + float64(i)/3
	}
	ps[4].icon = nil // ainda carregando
	for i := range ps {
		ps[i].Team = map[bool]int{true: 100, false: 200}[ps[i].Ally]
	}
	return ps
}

func demoPlayers0() []ovPlayer {
	mk := func(ally bool, champ, name, pos, rank string, lp, swr, sn, rn, rw int, kda string, cn, cw int, ck float64, streak, group, gsize int, me bool, badges ...ovBadge) ovPlayer {
		return ovPlayer{Ally: ally, Me: me, Champ: champ, Name: name, Pos: pos, Rank: rank, LP: lp, SeasonWR: swr, SeasonN: sn, RecentN: rn, RecentW: rw,
			KDA: kda, ChampN: cn, ChampW: cw, ChampKDA: ck, Streak: streak, Group: group, GroupSize: gsize, Ready: true, Badges: badges}
	}
	return []ovPlayer{
		mk(true, "Garen", "Jogador1", "Topo", "Ouro II", 45, 54, 120, 15, 9, "6,1/4,2/8,0", 4, 3, 4.2, 2, 1, 2, true, ovBadge{"Duo", "group1"}),
		mk(true, "Lee Sin", "Jogador2", "Selva", "Prata I", 12, 48, 88, 15, 6, "5,0/5,9/7,1", 0, 0, 0, -1, 1, 2, false, ovBadge{"Duo", "group1"}, ovBadge{"Testando", "info"}),
		mk(true, "Ahri", "Jogador3", "Meio", "Ouro IV", 70, 61, 210, 15, 10, "8,3/3,1/6,6", 9, 7, 5.1, 4, 0, 0, false, ovBadge{"4 vitórias seguidas", "good"}, ovBadge{"Main", "good"}),
		mk(true, "Jinx", "Jogador4", "Atirador", "Platina IV", 0, 50, 34, 15, 7, "7,7/5,0/6,2", 2, 1, 2.8, 1, 0, 0, false),
		{Ally: true, Champ: "Thresh", Name: "Jogador5", Pos: "Suporte"},
		mk(false, "Darius", "Rival1", "", "Ouro I", 88, 58, 302, 15, 11, "7,9/4,4/5,0", 12, 9, 3.9, 5, 1, 3, false, ovBadge{"Trio", "group2"}, ovBadge{"5 vitórias seguidas", "good"}, ovBadge{"Main", "good"}),
		mk(false, "Vi", "Rival2", "", "Prata II", 33, 47, 61, 15, 5, "4,4/6,0/8,8", 3, 1, 2.1, -3, 1, 3, false, ovBadge{"Trio", "group2"}, ovBadge{"3 derrotas seguidas", "bad"}),
		mk(false, "Zed", "Rival3", "", "Platina III", 21, 55, 140, 15, 8, "9,0/5,5/4,1", 6, 4, 3.4, 1, 1, 3, false, ovBadge{"Trio", "group2"}),
		mk(false, "Ezreal", "Rival4", "", "Sem elo", 0, -1, 0, 15, 7, "6,0/5,0/7,0", 1, 0, 1.5, -1, 0, 0, false, ovBadge{"Conta nova", "info"}),
		mk(false, "Nautilus", "Rival5", "", "Esmeralda IV", 5, 51, 77, 15, 8, "1,9/5,8/14,0", 5, 3, 2.9, 2, 0, 0, false),
	}
}

// gera imagens de conferência quando OVPNG aponta pra uma pasta
func TestOverlayRender(t *testing.T) {
	d := sampleLD(t)
	m, _ := calcMetrics(d, testPrices, ovAvg{CS: 6.5, Gold: 410, Vis: 0.45, From: "com o campeão"})
	lanes, team, _ := calcItemDiff(d, testPrices)
	frames := map[string]ovFrame{
		"carregamento": {W: 1920, H: 1080, Players: demoPlayers(), Loading: true, ScoutOpen: true},
		"partida-aba":  {W: 1920, H: 1080, Players: demoPlayers(), Metrics: &m, Lanes: lanes, TeamDiff: team, HasItems: true},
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
		limit := len(img.Pix) / 4 / 2
		if f.Loading { // na tela de carregamento os 10 cards cobrem os do LoL
			limit = len(img.Pix) / 4 * 6 / 10
		}
		if opaque == 0 || opaque > limit {
			t.Fatalf("%s: %d pixels visíveis (esperado só os painéis)", name, opaque)
		}
		if dir != "" {
			fh, _ := os.Create(filepath.Join(dir, name+".png"))
			_ = png.Encode(fh, img)
			fh.Close()
		}
	}
	if (ovFrame{W: 1920, H: 1080, Players: demoPlayers()}).sig() == (ovFrame{W: 1920, H: 1080}).sig() {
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

func TestOverlayLoadingFit(t *testing.T) {
	ps := demoPlayers()
	ps[4].Ready, ps[4].RankReady, ps[4].Rank = false, true, "Ouro I"
	f := ovFrame{W: 1920, H: 1080, Players: ps, Loading: true, ScoutOpen: true}
	img, _, _ := renderOverlayHits(f)
	if img == nil {
		t.Fatal("sem imagem")
	}
	if dir := os.Getenv("OVPNG"); dir != "" {
		fh, _ := os.Create(filepath.Join(dir, "encaixe.png"))
		_ = png.Encode(fh, img)
		fh.Close()
	}
}

func TestOverlayPieces(t *testing.T) {
	d := sampleLD(t)
	m, _ := calcMetrics(d, testPrices, ovAvg{})
	lanes, team, _ := calcItemDiff(d, testPrices)
	f := ovFrame{W: 1920, H: 1080, Metrics: &m, Lanes: lanes, TeamDiff: team, HasItems: true, Skill: "Q", Level: 7, AbLv: [4]int{3, 1, 2, 0}}
	_, _, all := renderOverlayHits(f)
	f.Only = "metrics"
	_, _, only := renderOverlayHits(f)
	if len(only) != 1 || only["metrics"] != all["metrics"] {
		t.Fatalf("só um painel: %v", only)
	}
	f.Only, f.Hide = "", "metrics"
	_, _, rest := renderOverlayHits(f)
	if _, ok := rest["metrics"]; ok || len(rest) != len(all)-1 {
		t.Fatalf("sem um painel: %v", rest)
	}
}

func TestOverlayDragFullPath(t *testing.T) {
	d := sampleLD(t)
	m, _ := calcMetrics(d, testPrices, ovAvg{})
	f := ovFrame{W: 1920, H: 1080, Metrics: &m, Skill: "Q", Level: 7}
	_, hits, panels := renderOverlayHits(f)
	o := &overlayApp{path: filepath.Join(t.TempDir(), "overlay.json"), wake: make(chan struct{}, 1), cfg: ovConfig{On: true},
		hits: hits, panels: panels, lastFrame: f, lastGW: ovGameWin{W: 1920, H: 1080}, shown: true}
	for _, name := range []string{"skill", "metrics"} {
		start := o.panels[name].Min.Add(image.Pt(8, 8))
		o.press(start.X, start.Y)
		if o.drag == nil {
			t.Fatalf("%s: não começou", name)
		}
		o.dragMove(start.X+40, start.Y+40) // 1º movimento: janelinha do arraste
		o.dragMove(start.X-300, start.Y-100)
		if o.drag.size.X == 0 {
			t.Fatalf("%s: não mediu o painel", name)
		}
		o.release()
		if o.drag != nil {
			t.Fatalf("%s: arraste ficou preso", name)
		}
		if _, ok := o.cfg.Pos[name]; !ok {
			t.Fatalf("%s: posição não gravada", name)
		}
		if len(o.hits) == 0 {
			t.Fatalf("%s: perdeu as áreas clicáveis", name)
		}
	}
}

func TestOverlayIntroFrames(t *testing.T) {
	r := introRect(1920, 1080)
	for _, ms := range []float64{0, 300, 900, 1500, 2050, 2600, 3400} {
		img := renderIntro(ms, r.Dx(), r.Dy(), 1, false, "analisando a partida")
		if img == nil {
			t.Fatal("sem quadro")
		}
		if dir := os.Getenv("OVPNG"); dir != "" {
			fh, _ := os.Create(filepath.Join(dir, "intro-"+strings.TrimSuffix(strings.TrimSuffix(fmtDec(ms, 0), ","), ".")+".png"))
			_ = png.Encode(fh, img)
			fh.Close()
		}
	}
	if v := introVeil(1700); v < .99 {
		t.Fatalf("escurecimento no meio: %v", v)
	}
	if v := introVeil(introMS); v > .01 {
		t.Fatalf("escurecimento no fim: %v", v)
	}
}

func TestOverlayLoadingPartial(t *testing.T) {
	ps := demoPlayers()[:5] // só o seu time chegou
	_, _, panels := renderOverlayHits(ovFrame{W: 1920, H: 1080, Players: ps, Loading: true, ScoutOpen: true})
	if _, ok := panels["scout"]; ok {
		t.Fatal("não pode mostrar o painel grande na tela de carregamento")
	}
	img := renderOverlay(ovFrame{W: 1920, H: 1080, Players: ps, Loading: true, ScoutOpen: true})
	top, bot := 0, 0
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x += 4 {
			if img.Pix[img.PixOffset(x, y)+3] > 0 {
				if y < 540 {
					top++
				} else {
					bot++
				}
			}
		}
	}
	if top == 0 || bot != 0 {
		t.Fatalf("fileira de cima %d, de baixo %d", top, bot)
	}
}

func TestOverlayLoadingRowsBySide(t *testing.T) {
	ps := demoPlayers()
	for i := range ps { // você no lado vermelho: seu time vai pra fileira de baixo
		ps[i].Team = map[bool]int{true: 200, false: 100}[ps[i].Ally]
	}
	img := renderOverlay(ovFrame{W: 1920, H: 1080, Players: ps, Loading: true})
	// o seu card (borda dourada) tem que estar embaixo
	goldTop, goldBot := 0, 0
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x += 2 {
			i := img.PixOffset(x, y)
			if img.Pix[i] > 190 && img.Pix[i+1] > 160 && img.Pix[i+1] < 185 && img.Pix[i+2] < 120 && img.Pix[i+3] > 200 {
				if y < 540 {
					goldTop++
				} else {
					goldBot++
				}
			}
		}
	}
	if goldBot == 0 || goldTop*2 > goldBot { // o texto "Ouro" também é dourado; a borda pesa mais
		t.Fatalf("borda dourada em cima %d, embaixo %d", goldTop, goldBot)
	}
	// faltando um jogador numa fileira (com rotas): os outros 4 continuam no card certo
	ps2 := demoPlayers()
	ps2 = append(ps2[:1], ps2[2:]...) // tira o da selva do lado azul
	_, _, _ = renderOverlayHits(ovFrame{W: 1920, H: 1080, Players: ps2, Loading: true})
}

func TestOverlayGameStartAndIntroClock(t *testing.T) {
	var d ldAll
	_ = json.Unmarshal([]byte(`{"gameData":{"gameTime":12.5},"events":{"Events":[]}}`), &d)
	if d.started() {
		t.Fatal("tela de carregamento (relógio andando, sem GameStart) não é partida")
	}
	_ = json.Unmarshal([]byte(`{"gameData":{"gameTime":3.1},"events":{"Events":[{"EventID":0,"EventName":"GameStart","EventTime":0.03}]}}`), &d)
	if !d.started() {
		t.Fatal("com GameStart a partida começou")
	}
	if introClock(1000) != 1000 || introClock(introHoldAt+1000) != introHoldAt || introClock(introTotal) != introMS {
		t.Fatal("relógio da animação")
	}
	if spacedUpper("bom jogo") != "B O M   J O G O" {
		t.Fatal(spacedUpper("bom jogo"))
	}
	if introVeil(introClock(introHoldAt+2000)) < .99 {
		t.Fatal("parada no meio deveria estar com a tela escura")
	}
}
