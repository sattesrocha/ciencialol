package main

import (
	"encoding/json"
	"image/png"
	"os"
	"testing"
)

func TestCountersFromOpgg(t *testing.T) {
	read := func(name string) any {
		raw, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		var r struct {
			Content []struct{ Text string } `json:"content"`
		}
		json.Unmarshal(raw, &r)
		v, err := parseOpggText(r.Content[0].Text)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	v := read("opgg_counters.json") // Hecarim na selva
	ct := parseCounters(v, "jungle")
	if ct == nil || len(ct.Weak) == 0 || len(ct.Strong) == 0 {
		t.Fatalf("sem counters: %+v", ct)
	}
	t.Logf("role %.2f weak %+v strong %+v", ct.RoleRate, ct.Weak, ct.Strong)
	if ct.RoleRate < 0.5 {
		t.Fatalf("Hecarim é da selva: %v", ct.RoleRate)
	}
	for _, x := range append(ct.Weak, ct.Strong...) {
		if x.ID <= 0 || x.Name == "" || x.WR < 30 || x.WR > 70 {
			t.Fatalf("counter estranho %+v", x)
		}
	}
	if ct.Weak[0].Name != "Sylas" || ct.Weak[0].WR != 55 || ct.Strong[0].Name != "Qiyana" || ct.Strong[0].WR != 57 {
		t.Fatalf("ordem/valores: %+v %+v", ct.Weak, ct.Strong)
	}
	// resposta sobre outra rota: as listas grandes não valem; usa só os counters da rota no resumo
	if ct2 := parseCounters(v, "sup"); ct2 != nil && ct2.RoleRate >= ct.RoleRate {
		t.Fatalf("no suporte ele quase não é jogado: %+v", ct2)
	}
	v2 := read("opgg_champ.json") // listas vazias: vem do resumo da selva
	ct3 := parseCounters(v2, "jungle")
	if ct3 == nil || len(ct3.Weak) != 3 || ct3.Weak[0].WR < 50 || ct3.RoleRate < 0.5 {
		t.Fatalf("resumo: %+v", ct3)
	}
}

func TestRenderSel(t *testing.T) {
	v := selView{Active: true, ImportOnLock: true, MyPos: "Meio",
		Ciencia: &rmCiencia{Key: 99, Champ: "Lux", Nome: "Lux Tanque", Payload: "{}", ID: "lux-tanque"},
		EnemyID: 103, EnemyName: "Ahri",
		Beat:  []selCounter{{ID: 1, Name: "Annie", WR: 54, Play: 1200, Pickable: true}, {ID: 2, Name: "Kassadin", WR: 53, Play: 900}, {ID: 3, Name: "Galio", WR: 52, Play: 2100, Pickable: true}},
		Avoid: []selCounter{{ID: 4, Name: "Zed", WR: 55}, {ID: 5, Name: "Yasuo", WR: 54}}}
	for i, s := range []float64{1, 1.5} {
		img, hits := renderSel(v, s, false)
		if img == nil || len(hits) < 3 {
			t.Fatal("sem botões")
		}
		if i == 0 {
			f, _ := os.Create(os.TempDir() + "/sel.png")
			png.Encode(f, img)
			f.Close()
		}
	}
	v.MyChamp, v.MyName = 1, "Annie"
	if m, wr, good := matchup(v); m == "" || wr != 54 || !good {
		t.Fatal("matchup", m, wr, good)
	}
	v.Remind, v.TimeLeft = true, 18
	img, _ := renderSel(v, 1, false)
	f, _ := os.Create(os.TempDir() + "/sel_remind.png")
	png.Encode(f, img)
	f.Close()
	v.Imported, v.Remind = true, false
	img, _ = renderSel(v, 1, false)
	f, _ = os.Create(os.TempDir() + "/sel_ok.png")
	png.Encode(f, img)
	f.Close()
	img, hits := renderSel(selView{Active: true, MyPos: "Topo"}, 1, false)
	if img == nil || len(hits) < 2 {
		t.Fatal("sem ciência")
	}
	f, _ = os.Create(os.TempDir() + "/sel_none.png")
	png.Encode(f, img)
	f.Close()
	if img, _ := renderSel(v, 1, true); img == nil {
		t.Fatal("minimizada")
	}
}

func TestBestMoment(t *testing.T) {
	var d ldAll
	d.ActivePlayer.RiotID = "Fulano#BR1"
	d.Events.Events = []ldEvent{
		{EventName: "FirstBlood", EventTime: 100, Recipient: "Fulano"},
		{EventName: "Multikill", EventTime: 300, KillerName: "Fulano", KillStreak: 2},
		{EventName: "Multikill", EventTime: 1102, KillerName: "Fulano", KillStreak: 3},
		{EventName: "Multikill", EventTime: 1200, KillerName: "Outro", KillStreak: 5},
		{EventName: "DragonKill", EventTime: 900, KillerName: "Fulano", Stolen: "False"},
	}
	b := bestMoment(&d)
	if b == nil || b.Text != "Triple kill" || b.T != 1102 {
		t.Fatalf("%+v", b)
	}
	d.Events.Events = append(d.Events.Events, ldEvent{EventName: "BaronKill", EventTime: 1500, KillerName: "Fulano#BR1", Stolen: "True"})
	if b := bestMoment(&d); b.Text != "Roubou o Barão" {
		t.Fatalf("%+v", b)
	}
}

func TestRenderSelSugg(t *testing.T) {
	v := selView{Active: true, MyPos: "Atirador", MyChamp: 18, ImportOnLock: true,
		Sugg:     []selSug{{ID: "a", Nome: "Tristana Bombardeira", Champ: "Tristana", Build: true}, {ID: "b", Nome: "Tristana Suporte Explosiva", Champ: "Tristana", Build: true}, {ID: "c", Nome: "Tristana Tanque", Champ: "Tristana"}},
		SuggName: "Tristana", SuggDone: "Tristana Bombardeira", MyName: "Tristana",
		MyThreat: []selCounter{{ID: 1, Name: "Draven", WR: 54, Play: 900}, {ID: 2, Name: "Lucian", WR: 53, Play: 1200}, {ID: 3, Name: "Varus", WR: 52, Play: 800}},
		MyPrey:   []selCounter{{ID: 4, Name: "Jinx", WR: 55}, {ID: 5, Name: "Aphelios", WR: 54}, {ID: 6, Name: "Zeri", WR: 53}}}
	img, hits := renderSel(v, 1, false)
	if img == nil || len(hits) < 3 {
		t.Fatal("sem botões", len(hits))
	}
	f, _ := os.Create(os.TempDir() + "/sel_sugg.png")
	png.Encode(f, img)
	f.Close()
}
