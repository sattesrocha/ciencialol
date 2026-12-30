package main

import (
	"image"
	"image/png"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func testItems() map[int]ovItemInfo {
	return map[int]ovItemInfo{
		1036: {Name: "Espada Longa", Total: 350, To: []int{3133, 6692}},
		1037: {Name: "Picareta", Total: 875, To: []int{3071, 6692}},
		3133: {Name: "Martelo de Guerra", Total: 1100, From: []int{1036, 1036}, To: []int{3071}},
		3071: {Name: "Cutelo Negro", Total: 3000, From: []int{3133, 1037}, Final: true},
		6692: {Name: "Eclipse", Total: 2800, From: []int{1036, 1037}, Final: true},
		3006: {Name: "Grevas", Total: 1100, From: []int{1001}, Boots: true},
		1001: {Name: "Botas", Total: 300, To: []int{3006, 3047}},
		1029: {Name: "Armadura de Pano", Total: 300, To: []int{3047, 3050}},
		3047: {Name: "Botas Galvanizadas", Total: 1200, From: []int{1001, 1029}, Boots: true},
		3050: {Name: "Convergência de Zeke", Total: 2200, From: []int{1029, 1037}, Final: true},
	}
}

func TestCoreBoots(t *testing.T) {
	items := testItems()
	var d ldAll
	d.ActivePlayer.RiotID = "Eu#BR1"
	d.AllPlayers = []ldPlayer{{RiotID: "Eu#BR1", ChampionName: "Ezreal", Items: []ldItem{{ItemID: 1029}, {ItemID: 1001}}}}
	t0 := time.Now()
	cr := calcCore(&d, items, map[int]time.Time{1029: t0.Add(-time.Minute), 1001: t0})
	if cr == nil || cr.ID != 3047 || cr.Remain != 600 {
		t.Fatalf("devia ser a bota: %+v", cr)
	}
	// comprou a armadura depois: ainda é a bota (usa mais do que você tem)
	cr = calcCore(&d, items, map[int]time.Time{1001: t0.Add(-time.Minute), 1029: t0})
	if cr == nil || cr.ID != 3047 {
		t.Fatalf("%+v", cr)
	}
}

func TestCoreItem(t *testing.T) {
	items := testItems()
	var d ldAll
	d.ActivePlayer.RiotID = "Eu#BR1"
	d.ActivePlayer.CurrentGold = 900
	d.AllPlayers = []ldPlayer{{RiotID: "Eu#BR1", ChampionName: "Darius", Team: "ORDER", Items: []ldItem{{ItemID: 3133, Count: 1}, {ItemID: 3006, Count: 1}}}}
	cr := calcCore(&d, items)
	if cr == nil || cr.ID != 3071 || cr.Remain != 1900 {
		t.Fatalf("%+v", cr)
	}
	if l, _ := coreLine(cr); l != "Faltam 1.000 de ouro" {
		t.Fatal(l)
	}
	// com build importada: segue a ordem, mas só o item que já tem alguma parte
	lastBuild.Lock()
	lastBuild.champ, lastBuild.items, lastBuild.at = "Darius", []int{3006, 6692, 3071}, time.Now()
	lastBuild.Unlock()
	cr = calcCore(&d, items)
	if cr == nil || cr.ID != 3071 {
		t.Fatalf("build: %+v", cr)
	}
	// sem nenhuma parte comprada: não mostra nada
	d.AllPlayers[0].Items = []ldItem{{ItemID: 3006, Count: 1}}
	if cr = calcCore(&d, items); cr != nil {
		t.Fatalf("sem parte: %+v", cr)
	}
	lastBuild.Lock()
	lastBuild.items = nil
	lastBuild.Unlock()
}

func TestCoreLastBought(t *testing.T) {
	items := testItems()
	items[3070] = ovItemInfo{Name: "Lágrima", Total: 400}
	items[3121] = ovItemInfo{Name: "Aproximação", Total: 2400, From: []int{3070, 1037}, Final: true}
	var d ldAll
	d.ActivePlayer.RiotID = "Eu#BR1"
	d.AllPlayers = []ldPlayer{{RiotID: "Eu#BR1", ChampionName: "Ezreal", Items: []ldItem{{ItemID: 3070}, {ItemID: 1036}}}}
	t0 := time.Now()
	at := map[int]time.Time{3070: t0.Add(-10 * time.Minute), 1036: t0}
	cr := calcCore(&d, items, at)
	// a Espada serve igual pro Cutelo e pro Eclipse: não chuta, pede pra escolher
	if cr == nil || cr.ID != 0 || len(cr.Options) != 2 {
		t.Fatalf("devia pedir escolha: %+v", cr)
	}
	setCorePin(3071) // clicou no Cutelo
	if cr = calcCore(&d, items, at); cr == nil || cr.ID != 3071 || !cr.Pinned {
		t.Fatalf("travado: %+v", cr)
	}
	setCorePin(0)
	// a Lágrima (antiga) não puxa a Aproximação
	d.AllPlayers[0].Items = append(d.AllPlayers[0].Items, ldItem{ItemID: 1037})
	at[1037] = t0.Add(time.Second)
	if cr = calcCore(&d, items, at); cr != nil && cr.ID == 3121 {
		t.Fatalf("a Lágrima antiga puxou a Aproximação: %+v", cr)
	}
}

func TestTimersAlerts(t *testing.T) {
	var d ldAll
	d.ActivePlayer.RiotID = "Eu#BR1"
	d.GameData.GameTime = 21 * 60
	d.Events.Events = []ldEvent{{EventName: "DragonKill", EventTime: 18 * 60}}
	tm := calcTimers(&d)
	if tm.Dragon != 120 || tm.Baron != 0 || tm.Herald != -1 || tm.Grubs != -1 { // 21:00: só o Barão
		t.Fatalf("%+v", tm)
	}
	for _, c := range []struct {
		at                   float64
		grubs, herald, baron float64
	}{{5 * 60, 180, -1, -1}, {10 * 60, 0, -1, -1}, {15 * 60, -1, 0, -1}, {17 * 60, -1, 0, -1}, {19*60 + 50, -1, -1, 10}} {
		d.GameData.GameTime = c.at
		if x := calcTimers(&d); x.Grubs != c.grubs || x.Herald != c.herald || x.Baron != c.baron {
			t.Fatalf("aos %v: %+v", c.at, x)
		}
	}

}

func TestSpike(t *testing.T) {
	items := testItems()
	var s ovSpike
	var d ldAll
	d.ActivePlayer.RiotID = "Eu#BR1"
	d.AllPlayers = []ldPlayer{{RiotID: "Eu#BR1", Team: "ORDER", Position: "MIDDLE", Level: 5}, {ChampionName: "Zed", Team: "CHAOS", Position: "MIDDLE", Level: 5}}
	if a := s.step(&d, items); len(a) != 0 {
		t.Fatal(a)
	}
	d.AllPlayers[1].Level = 6
	d.AllPlayers[1].Items = []ldItem{{ItemID: 3071}}
	a := s.step(&d, items)
	if len(a) != 2 {
		t.Fatalf("%+v", a)
	}
	if a2 := s.step(&d, items); len(a2) != 2 { // continuam por 8 s, sem repetir
		t.Fatalf("%+v", a2)
	}
}

func TestRenderExtras(t *testing.T) {
	cr := &ovCore{ID: 3071, Name: "Cutelo Negro", Remain: 1900, Gold: 900}
	tm := &ovTimers{Dragon: 125, Herald: 0, Baron: 0}
	f := ovFrame{W: 1920, H: 1080, Core: cr, Timers: tm,
		Alerts: []ovAlert{{"3 inimigos mortos por 28s: dá Barão", "good"}},
		Foe:    []ovAlert{{"Zed chegou no 6 antes de você", "bad"}, {"Zed fechou Cutelo Negro", "bad"}}}
	img, hits, _ := renderOverlayHits(f)
	if img == nil || len(hits) < 4 {
		t.Fatal("sem painéis")
	}
	fo, _ := os.Create(os.TempDir() + "/ov_extra.png")
	png.Encode(fo, img)
	fo.Close()
	f.Dead, f.Respawn, f.DeathCore = true, 23.4, cr
	img, _, _ = renderOverlayHits(f)
	fo, _ = os.Create(os.TempDir() + "/ov_death.png")
	png.Encode(fo, img)
	fo.Close()
	f.Dead, f.DeathCore = false, nil
	f.Core = &ovCore{Options: []ovCoreOpt{{3071, "Cutelo Negro", ""}, {6692, "Eclipse", ""}, {6673, "Fome Eterna", ""}}}
	img, hits, _ = renderOverlayHits(f)
	np := 0
	for _, h := range hits {
		if strings.HasPrefix(h.Action, "pin:") {
			np++
		}
	}
	if np != 3 {
		t.Fatal("sem ícones pra escolher", np)
	}
	fo, _ = os.Create(os.TempDir() + "/ov_choice.png")
	png.Encode(fo, img)
	fo.Close()
	f.Min = map[string]bool{"timers": true, "death": true}
	if img, _, _ = renderOverlayHits(f); img == nil {
		t.Fatal("min")
	}
}

func TestBuffTimers(t *testing.T) {
	var d ldAll
	d.ActivePlayer.RiotID = "Eu#BR1"
	d.AllPlayers = []ldPlayer{{RiotID: "Eu#BR1", RiotGameName: "Eu", Team: "ORDER"}, {RiotID: "Ze#BR1", RiotGameName: "Ze", Team: "CHAOS"}}
	ev := []ldEvent{}
	for i := 0; i < 4; i++ { // inimigo pega a alma
		ev = append(ev, ldEvent{EventName: "DragonKill", EventTime: float64(5+i*6) * 60, KillerName: "Ze", DragonType: "Fire"})
	}
	ev = append(ev, ldEvent{EventName: "BaronKill", EventTime: 30 * 60, KillerName: "Eu"})
	d.Events.Events = ev
	d.GameData.GameTime = 31 * 60
	tm := calcTimers(&d)
	if !tm.Elder || tm.Dragon != 6*60-(31*60-23*60) && tm.Dragon != 0 || tm.BaronBuff != 120 || !tm.BaronUs || tm.ElderBuff != 0 {
		t.Fatalf("%+v", tm)
	}
	d.Events.Events = append(d.Events.Events, ldEvent{EventName: "DragonKill", EventTime: 31 * 60, KillerName: "Ze", DragonType: "Elder"})
	d.GameData.GameTime = 32 * 60
	tm = calcTimers(&d)
	if tm.ElderBuff != 90 || tm.ElderUs || tm.Dragon != 5*60 || tm.BaronBuff != 60 {
		t.Fatalf("%+v", tm)
	}
	d.GameData.GameTime = 34 * 60
	if tm = calcTimers(&d); tm.ElderBuff != 0 || tm.BaronBuff != 0 {
		t.Fatalf("%+v", tm)
	}
	// desenho com os dois buffs
	d.GameData.GameTime = 32 * 60
	tm = calcTimers(&d)
	img, _, panels := renderOverlayHits(ovFrame{W: 1920, H: 1080, Timers: &tm})
	r, ok := panels["timers"]
	b, ok2 := panels["buffs"]
	if !ok || !ok2 || b.Dy() < 150 {
		t.Fatal("sem timers/buffs", panels)
	}
	f, _ := os.Create("/tmp/timers.png")
	png.Encode(f, img.SubImage(r.Union(b)))
	f.Close()
}

func TestTimersLook(t *testing.T) {
	if os.Getenv("OVPNG") == "" {
		t.Skip()
	}
	tm := ovTimers{Dragon: 95, Grubs: 0, Herald: -1, Baron: 312}
	img, _, panels := renderOverlayHits(ovFrame{W: 1920, H: 1080, Timers: &tm})
	f, _ := os.Create(os.Getenv("OVPNG") + "/timers.png")
	png.Encode(f, img.SubImage(panels["timers"]))
	f.Close()
	tm = ovTimers{Dragon: 0, Elder: true, Grubs: -1, Herald: -1, Baron: 0}
	img, _, panels = renderOverlayHits(ovFrame{W: 1920, H: 1080, Timers: &tm})
	f, _ = os.Create(os.Getenv("OVPNG") + "/timers2.png")
	png.Encode(f, img.SubImage(panels["timers"]))
	f.Close()
}

func TestItemDiffMyLane(t *testing.T) {
	var d ldAll
	d.ActivePlayer.RiotID = "Eu#BR1"
	pos := []string{"TOP", "JUNGLE", "MIDDLE", "BOTTOM", ""} // eu (suporte) sem rota, como em partida com bots
	for i := 0; i < 5; i++ {
		p := ldPlayer{Team: "ORDER", ChampionName: "A" + strconv.Itoa(i), Position: pos[i]}
		if i == 4 {
			p.RiotID, p.ChampionName = "Eu#BR1", "Alistar"
		}
		d.AllPlayers = append(d.AllPlayers, p)
	}
	epos := []string{"TOP", "JUNGLE", "MIDDLE", "BOTTOM", "BOTTOM"} // bot com rota repetida
	for i := 0; i < 5; i++ {
		d.AllPlayers = append(d.AllPlayers, ldPlayer{Team: "CHAOS", ChampionName: "B" + strconv.Itoa(i), Position: epos[i]})
	}
	lanes, _, ok := calcItemDiff(&d, map[int]int{})
	if !ok || len(lanes) != 5 {
		t.Fatalf("%+v", lanes)
	}
	found := false
	for _, l := range lanes {
		if l.Me && l.Mine == "Alistar" && l.Them != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("sem a minha rota: %+v", lanes)
	}
}

func TestPanelsNoOverlap(t *testing.T) {
	m := ovMetrics{Min: 10, CSMin: 6, GoldMin: 400, KP: 50, VisMin: 0.5}
	lanes := []ovLane{{"Topo", "A", "B", 100, false}, {"Meio", "C", "D", -50, true}}
	// "Valor em itens" arrastado pra cima do "Desempenho"
	f := ovFrame{W: 1920, H: 1080, Metrics: &m, Lanes: lanes, HasItems: true, Pos: map[string]image.Point{"items": {X: 1700, Y: 80}}}
	_, _, panels := renderOverlayHits(f)
	a, b := panels["metrics"], panels["items"]
	if a.Empty() || b.Empty() || a.Overlaps(b) {
		t.Fatalf("sobreposto: %v %v", a, b)
	}
}

func TestPanelsSideBySide(t *testing.T) {
	m := ovMetrics{Min: 10, CSMin: 6, GoldMin: 400, KP: 50, VisMin: 0.5}
	lanes := []ovLane{{"Topo", "A", "B", 100, false}}
	// as duas abas estavam lado a lado no alto; ao abrir, continuam lado a lado
	f := ovFrame{W: 1920, H: 1080, Metrics: &m, Lanes: lanes, HasItems: true,
		Pos: map[string]image.Point{"metrics": {X: 180, Y: 40}, "items": {X: 300, Y: 40}}}
	_, _, panels := renderOverlayHits(f)
	a, b := panels["metrics"], panels["items"]
	if a.Overlaps(b) || b.Min.Y != a.Min.Y {
		t.Fatalf("não ficaram lado a lado: %v %v", a, b)
	}
}

func TestBuffsMin(t *testing.T) {
	tm := ovTimers{Dragon: 60, Grubs: -1, Herald: -1, Baron: 300, BaronBuff: 120, BaronUs: true, ElderBuff: 80}
	img, hits, panels := renderOverlayHits(ovFrame{W: 1920, H: 1080, Timers: &tm})
	ok := false
	for _, h := range hits {
		if h.Action == "min:buffs" {
			ok = true
		}
	}
	if !ok {
		t.Fatal("sem botão de minimizar")
	}
	if p := os.Getenv("OVPNG"); p != "" {
		f, _ := os.Create(p + "/buffs.png")
		png.Encode(f, img.SubImage(panels["buffs"]))
		f.Close()
	}
	_, hits, panels = renderOverlayHits(ovFrame{W: 1920, H: 1080, Timers: &tm, Min: map[string]bool{"buffs": true}})
	ok = false
	for _, h := range hits {
		if h.Action == "max:buffs" {
			ok = true
		}
	}
	if !ok || panels["buffs"].Dy() > 200 {
		t.Fatal("aba minimizada errada", panels["buffs"])
	}
}
