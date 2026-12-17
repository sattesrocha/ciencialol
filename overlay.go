package main

// Overlay no jogo: uma janela transparente por cima do LoL (só no Windows) que mostra
//   - na tela de carregamento: elo, taxa de vitória e um selo (Main, Testando, sequência) dos 10 jogadores;
//   - durante a partida: desempenho (farm, ouro, participação, visão), diferença de valor em itens
//     por rota e qual habilidade evoluir quando sobra ponto.
// Os dados da partida vêm do serviço local do próprio jogo (127.0.0.1:2999, o mesmo que o placar TAB
// mostra); elo e histórico vêm do cliente do LoL; a ordem de habilidades vem do op.gg.
// Começa LIGADO; cada parte liga e desliga na aba Celular.

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type ovConfig struct {
	On      bool `json:"on"`
	Loading bool `json:"loading"`
	Metrics bool `json:"metrics"`
	Items   bool `json:"items"`
	Skills  bool `json:"skills"`
	// painéis minimizados (clicando no "–" do próprio painel)
	MinMetrics bool `json:"minMetrics"`
	MinItems   bool `json:"minItems"`
	// posição escolhida arrastando (canto de cima à esquerda, em fração da tela); vazio = padrão
	Pos map[string][2]float64 `json:"pos,omitempty"`
}

// ---- dados ao vivo do jogo ----

type ldAbility struct {
	AbilityLevel int `json:"abilityLevel"`
}

type ldItem struct {
	ItemID int `json:"itemID"`
	Count  int `json:"count"`
	Price  int `json:"price"`
}

type ldPlayer struct {
	ChampionName    string   `json:"championName"`
	RawChampionName string   `json:"rawChampionName"`
	RiotID          string   `json:"riotId"`
	SummonerName    string   `json:"summonerName"`
	Team            string   `json:"team"` // ORDER (azul) ou CHAOS (vermelho)
	Position        string   `json:"position"`
	Level           int      `json:"level"`
	Items           []ldItem `json:"items"`
	Scores          struct {
		Kills      int     `json:"kills"`
		Deaths     int     `json:"deaths"`
		Assists    int     `json:"assists"`
		CreepScore int     `json:"creepScore"`
		WardScore  float64 `json:"wardScore"`
	} `json:"scores"`
}

type ldAll struct {
	ActivePlayer struct {
		RiotID       string  `json:"riotId"`
		SummonerName string  `json:"summonerName"`
		Level        int     `json:"level"`
		CurrentGold  float64 `json:"currentGold"`
		Abilities    struct {
			Q ldAbility `json:"Q"`
			W ldAbility `json:"W"`
			E ldAbility `json:"E"`
			R ldAbility `json:"R"`
		} `json:"abilities"`
	} `json:"activePlayer"`
	AllPlayers []ldPlayer `json:"allPlayers"`
	GameData   struct {
		GameTime float64 `json:"gameTime"`
		GameMode string  `json:"gameMode"`
	} `json:"gameData"`
}

var ldClient = &http.Client{Timeout: 900 * time.Millisecond, Transport: &http.Transport{
	// o jogo usa um certificado próprio da Riot; a conexão é só com o próprio PC
	TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, Proxy: nil}}

func liveData() (*ldAll, error) {
	resp, err := ldClient.Get("https://127.0.0.1:2999/liveclientdata/allgamedata")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("jogo respondeu %d", resp.StatusCode)
	}
	var d ldAll
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil {
		return nil, err
	}
	return &d, nil
}

func (d *ldAll) me() *ldPlayer {
	id, sn := d.ActivePlayer.RiotID, d.ActivePlayer.SummonerName
	for i := range d.AllPlayers {
		p := &d.AllPlayers[i]
		if (id != "" && p.RiotID == id) || (sn != "" && p.SummonerName == sn) {
			return p
		}
	}
	return nil
}

// chave do campeão no estilo do Data Dragon ("MissFortune"), usada pelo op.gg
func champKeyOf(p *ldPlayer) string {
	if i := strings.LastIndex(p.RawChampionName, "_"); i >= 0 && i+1 < len(p.RawChampionName) {
		return p.RawChampionName[i+1:]
	}
	return strings.NewReplacer(" ", "", "'", "", ".", "").Replace(p.ChampionName)
}

func itemValue(p *ldPlayer, prices map[int]int) int {
	t := 0
	for _, it := range p.Items {
		n := it.Count
		if n < 1 {
			n = 1
		}
		v, ok := prices[it.ItemID]
		if !ok {
			v = it.Price
		}
		t += v * n
	}
	return t
}

// ---- desempenho ----

type ovMetrics struct {
	Min            float64
	CSMin, GoldMin float64
	KP             float64 // %; -1 sem abates no time
	VisMin         float64
	AvgCS, AvgGold float64 // médias das suas últimas partidas (0 = sem dados)
	AvgVis         float64
	AvgFrom        string // "com o campeão" ou "geral"
}

func calcMetrics(d *ldAll, prices map[int]int, avg ovAvg) (ovMetrics, bool) {
	me := d.me()
	if me == nil || d.GameData.GameTime < 60 {
		return ovMetrics{}, false
	}
	m := ovMetrics{Min: d.GameData.GameTime / 60}
	m.CSMin = float64(me.Scores.CreepScore) / m.Min
	m.GoldMin = (d.ActivePlayer.CurrentGold + float64(itemValue(me, prices))) / m.Min
	m.VisMin = me.Scores.WardScore / m.Min
	tk := 0
	for _, p := range d.AllPlayers {
		if p.Team == me.Team {
			tk += p.Scores.Kills
		}
	}
	m.KP = -1
	if tk > 0 {
		m.KP = math.Min(100, float64(me.Scores.Kills+me.Scores.Assists)*100/float64(tk))
	}
	m.AvgCS, m.AvgGold, m.AvgVis, m.AvgFrom = avg.CS, avg.Gold, avg.Vis, avg.From
	return m, true
}

type ovAvg struct {
	CS, Gold, Vis float64
	From          string
}

// médias por minuto das partidas do histórico: as do mesmo campeão se tiver 3+, senão todas do modo
func historyAvg(games []lcuGameStats, champ int, mode string) ovAvg {
	pick := func(f func(g lcuGameStats) bool) []lcuGameStats {
		var out []lcuGameStats
		for _, g := range games {
			if g.Duration >= 600 && (mode == "" || g.Mode == "" || g.Mode == mode) && f(g) {
				out = append(out, g)
			}
		}
		return out
	}
	sel, from := pick(func(g lcuGameStats) bool { return g.Champ == champ }), "com o campeão"
	if len(sel) < 3 {
		sel, from = pick(func(g lcuGameStats) bool { return true }), "geral"
	}
	if len(sel) < 3 {
		return ovAvg{}
	}
	var a ovAvg
	for _, g := range sel {
		mins := float64(g.Duration) / 60
		a.CS += float64(g.CS) / mins
		a.Gold += float64(g.Gold) / mins
		a.Vis += float64(g.Vision) / mins
	}
	n := float64(len(sel))
	a.CS, a.Gold, a.Vis, a.From = a.CS/n, a.Gold/n, a.Vis/n, from
	return a
}

// ---- diferença de valor em itens ----

type ovLane struct {
	Lane       string
	Mine, Them string
	Diff       int
}

var laneOrder = []string{"TOP", "JUNGLE", "MIDDLE", "BOTTOM", "UTILITY"}
var laneName = map[string]string{"TOP": "Topo", "JUNGLE": "Selva", "MIDDLE": "Meio", "BOTTOM": "Atirador", "UTILITY": "Suporte"}

func calcItemDiff(d *ldAll, prices map[int]int) (lanes []ovLane, team int, ok bool) {
	me := d.me()
	if me == nil {
		return nil, 0, false
	}
	var mine, them []*ldPlayer
	for i := range d.AllPlayers {
		p := &d.AllPlayers[i]
		if p.Team == me.Team {
			mine = append(mine, p)
			team += itemValue(p, prices)
		} else {
			them = append(them, p)
			team -= itemValue(p, prices)
		}
	}
	if len(mine) == 0 || len(them) == 0 {
		return nil, 0, false
	}
	byPos := func(l []*ldPlayer) map[string]*ldPlayer {
		m := map[string]*ldPlayer{}
		for _, p := range l {
			if p.Position != "" {
				m[p.Position] = p
			}
		}
		return m
	}
	a, b := byPos(mine), byPos(them)
	if len(a) == len(mine) && len(b) == len(them) && len(a) == 5 {
		for _, pos := range laneOrder {
			x, y := a[pos], b[pos]
			if x == nil || y == nil {
				continue
			}
			lanes = append(lanes, ovLane{laneName[pos], x.ChampionName, y.ChampionName, itemValue(x, prices) - itemValue(y, prices)})
		}
	} else { // sem rotas (ARAM, partida personalizada): na ordem da lista
		for i := 0; i < len(mine) && i < len(them); i++ {
			lanes = append(lanes, ovLane{"", mine[i].ChampionName, them[i].ChampionName, itemValue(mine[i], prices) - itemValue(them[i], prices)})
		}
	}
	return lanes, team, true
}

// ---- ordem de habilidades ----

// qual habilidade evoluir agora (vazio se não sobra ponto ou não há ordem)
func nextSkill(d *ldAll, order []string) (string, int) {
	ab := d.ActivePlayer.Abilities
	lv := map[string]int{"Q": ab.Q.AbilityLevel, "W": ab.W.AbilityLevel, "E": ab.E.AbilityLevel, "R": ab.R.AbilityLevel}
	spent := lv["Q"] + lv["W"] + lv["E"] + lv["R"]
	level := d.ActivePlayer.Level
	if len(order) == 0 || level <= spent {
		return "", level
	}
	max := map[string]int{"Q": 5, "W": 5, "E": 5, "R": 3}
	// segue a ordem: a primeira habilidade que ainda está abaixo do que a ordem pede neste ponto
	want := map[string]int{}
	for i, k := range order {
		want[k]++
		if i < spent {
			continue
		}
		if lv[k] < want[k] && lv[k] < max[k] && (k != "R" || level >= 6+5*lv["R"]) {
			return k, level
		}
	}
	return "", level
}

// ---- tela de carregamento ----

type ovSlot struct {
	Team     int // 100 (azul, fileira de cima) ou 200
	ChampID  int
	Champ    string
	Puuid    string
	Me, Ally bool
	Rank     string // "Ouro II", "Sem elo"
	WR       int    // % na ranqueada solo/duo da temporada; -1 sem dados
	Games    int    // partidas no histórico consultado
	OnChamp  int    // dessas, com o campeão atual
	Streak   int    // >0 vitórias seguidas, <0 derrotas seguidas
	Ready    bool   // já buscou
}

var tierPT = map[string]string{"IRON": "Ferro", "BRONZE": "Bronze", "SILVER": "Prata", "GOLD": "Ouro", "PLATINUM": "Platina",
	"EMERALD": "Esmeralda", "DIAMOND": "Diamante", "MASTER": "Mestre", "GRANDMASTER": "Grão-Mestre", "CHALLENGER": "Desafiante"}

func rankName(tier, div string) string {
	t, ok := tierPT[strings.ToUpper(tier)]
	if !ok {
		return "Sem elo"
	}
	if div == "" || div == "NA" || strings.HasPrefix(strings.ToUpper(tier), "MASTER") || strings.ToUpper(tier) == "GRANDMASTER" || strings.ToUpper(tier) == "CHALLENGER" {
		return t
	}
	return t + " " + div
}

// selo curto de um jogador (texto, tipo): tipo "good" (ouro), "bad" (vermelho), "info" (azul), "" (cinza)
func slotBadge(s ovSlot) (string, string) {
	switch {
	case !s.Ready:
		return "", ""
	case s.Streak <= -3:
		return fmt.Sprintf("%d derrotas seguidas", -s.Streak), "bad"
	case s.Streak >= 3:
		return fmt.Sprintf("%d vitórias seguidas", s.Streak), "good"
	case s.Games >= 10 && s.OnChamp*100 >= s.Games*40:
		return "Main", "good"
	case s.Games >= 10 && s.OnChamp == 0:
		return "Testando", "info"
	case s.Games > 0:
		return fmt.Sprintf("%d de %d com ele", s.OnChamp, s.Games), ""
	}
	return "", ""
}

func fillSlotHistory(s *ovSlot, games []lcuGameStats) {
	s.Games, s.OnChamp, s.Streak = len(games), 0, 0
	for _, g := range games {
		if g.Champ == s.ChampID {
			s.OnChamp++
		}
	}
	if len(games) == 0 {
		return
	}
	w, n := games[0].Win, 0 // mais recente primeiro
	for _, g := range games {
		if g.Win != w {
			break
		}
		n++
	}
	if w {
		s.Streak = n
	} else {
		s.Streak = -n
	}
}

// histórico de qualquer jogador pelo cliente do LoL (mais recente primeiro)
func lcuHistoryOf(c *lcuConn, puuid string, n int) ([]lcuGameStats, error) {
	var mh struct {
		Games struct {
			Games []lcuMHGame `json:"games"`
		} `json:"games"`
	}
	if _, err := c.do("GET", fmt.Sprintf("/lol-match-history/v1/products/lol/%s/matches?begIndex=0&endIndex=%d", puuid, n-1), nil, &mh); err != nil {
		return nil, err
	}
	var out []lcuGameStats
	for _, g := range mh.Games.Games {
		pid := 0
		for _, id := range g.ParticipantIdentities {
			if id.Player.Puuid == puuid {
				pid = id.ParticipantID
			}
		}
		for _, p := range g.Participants {
			if pid != 0 && p.ParticipantID != pid {
				continue
			}
			s := p.Stats
			out = append(out, lcuGameStats{GameID: g.GameID, Creation: g.GameCreation, Duration: g.GameDuration, Queue: g.QueueID, Mode: g.GameMode,
				Champ: p.ChampionID, Win: s.Win, K: s.Kills, D: s.Deaths, A: s.Assists, Gold: s.GoldEarned,
				CS: s.TotalMinionsKilled + s.NeutralMinionsKilled, Vision: s.VisionScore, Level: s.ChampLevel})
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Creation > out[j].Creation })
	return out, nil
}

func lcuRankOf(c *lcuConn, puuid string) (string, int) {
	var r struct {
		QueueMap map[string]struct {
			Tier     string `json:"tier"`
			Division string `json:"division"`
			Wins     int    `json:"wins"`
			Losses   int    `json:"losses"`
		} `json:"queueMap"`
	}
	if _, err := c.do("GET", "/lol-ranked/v1/ranked-stats/"+puuid, nil, &r); err != nil {
		return "", -1
	}
	q, ok := r.QueueMap["RANKED_SOLO_5x5"]
	if !ok || q.Tier == "" || strings.EqualFold(q.Tier, "NONE") {
		if f, ok := r.QueueMap["RANKED_FLEX_SR"]; ok && f.Tier != "" && !strings.EqualFold(f.Tier, "NONE") {
			q = f
		}
	}
	wr := -1
	if q.Wins+q.Losses > 0 {
		wr = int(math.Round(float64(q.Wins) * 100 / float64(q.Wins+q.Losses)))
	}
	return rankName(q.Tier, q.Division), wr
}

// jogadores da partida (pelo cliente do LoL)
func lcuGameSlots(c *lcuConn, champName func(int) string) ([]ovSlot, error) {
	var me struct {
		Puuid string `json:"puuid"`
	}
	_, _ = c.do("GET", "/lol-summoner/v1/current-summoner", nil, &me)
	var ss struct {
		GameData struct {
			TeamOne []map[string]any `json:"teamOne"`
			TeamTwo []map[string]any `json:"teamTwo"`
		} `json:"gameData"`
	}
	if _, err := c.do("GET", "/lol-gameflow/v1/session", nil, &ss); err != nil {
		return nil, err
	}
	var out []ovSlot
	myTeam := 0
	add := func(team int, list []map[string]any) {
		for _, p := range list {
			s := ovSlot{Team: team, WR: -1}
			if v, ok := num(p["championId"]); ok {
				s.ChampID = v
			}
			s.Puuid, _ = p["puuid"].(string)
			s.Champ = champName(s.ChampID)
			if me.Puuid != "" && s.Puuid == me.Puuid {
				s.Me, myTeam = true, team
			}
			out = append(out, s)
		}
	}
	add(100, ss.GameData.TeamOne)
	add(200, ss.GameData.TeamTwo)
	if len(out) == 0 {
		return nil, errors.New("partida sem jogadores")
	}
	for i := range out {
		out[i].Ally = myTeam != 0 && out[i].Team == myTeam
	}
	return out, nil
}

// ---- estado e laço ----

type overlayApp struct {
	mu   sync.Mutex
	path string
	cfg  ovConfig

	gameKey   string // muda a cada partida
	slots     []ovSlot
	slotsOn   bool
	prices    map[int]int
	avg       ovAvg
	avgDone   bool
	skills    []string
	skillsOn  bool
	lastSig   string
	lastFast  string
	lastAt    time.Time
	shown     bool
	lastNote  string
	hits      []ovHit
	panels    map[string]image.Rectangle
	lastFrame ovFrame
	lastGW    ovGameWin
	drag      *ovDrag
	livePos   map[string]image.Point
	dragAt    time.Time
	paintMu   sync.Mutex
	wake      chan struct{}
}

type ovDrag struct {
	name          string
	tab           bool
	start, origin image.Point
	moved         bool
}

// posições dos painéis em pixels: as gravadas (frações da tela) e a do arraste em andamento
func (o *overlayApp) framePos(cfg ovConfig, w, h int) map[string]image.Point {
	m := map[string]image.Point{}
	for k, v := range cfg.Pos {
		m[k] = image.Pt(int(v[0]*float64(w)), int(v[1]*float64(h)))
	}
	o.mu.Lock()
	for k, v := range o.livePos {
		m[k] = v
	}
	o.mu.Unlock()
	return m
}

// botão do mouse apertado em x,y (coordenadas do jogo)
func (o *overlayApp) press(x, y int) {
	o.mu.Lock()
	act := ""
	for _, h := range o.hits {
		if image.Pt(x, y).In(h.R) {
			act = h.Action
			break
		}
	}
	c := o.cfg
	kind, name, _ := strings.Cut(act, ":")
	if kind == "drag" || kind == "tab" {
		o.drag = &ovDrag{name: name, tab: kind == "tab", start: image.Pt(x, y), origin: o.panels[name].Min}
		o.mu.Unlock()
		return
	}
	o.mu.Unlock()
	switch act {
	case "min:metrics", "max:metrics":
		c.MinMetrics = act == "min:metrics"
	case "min:items", "max:items":
		c.MinItems = act == "min:items"
	default:
		return
	}
	diag("overlay: clique em %d,%d: %s", x, y, act)
	o.setConfig(c)
	o.poke()
}

// mouse andou com o botão apertado: arrasta o painel
func (o *overlayApp) dragMove(x, y int) {
	o.mu.Lock()
	d := o.drag
	if d == nil {
		o.mu.Unlock()
		return
	}
	delta := image.Pt(x, y).Sub(d.start)
	if !d.moved && delta.X*delta.X+delta.Y*delta.Y < 25 {
		o.mu.Unlock()
		return
	}
	d.moved = true
	if o.livePos == nil {
		o.livePos = map[string]image.Point{}
	}
	o.livePos[d.name] = d.origin.Add(delta)
	f, gw, ok := o.lastFrame, o.lastGW, o.shown
	o.mu.Unlock()
	if ok {
		o.redraw(f, gw)
	}
}

// soltou o botão: grava a posição (ou, se foi só um clique na aba, abre o painel)
func (o *overlayApp) release() {
	o.mu.Lock()
	d := o.drag
	o.drag = nil
	if d == nil {
		o.mu.Unlock()
		return
	}
	c := o.cfg
	p, moved := o.livePos[d.name]
	delete(o.livePos, d.name)
	gw := o.lastGW
	o.mu.Unlock()
	if d.moved && moved && gw.W > 0 && gw.H > 0 {
		np := map[string][2]float64{}
		for k, v := range c.Pos {
			np[k] = v
		}
		np[d.name] = [2]float64{float64(p.X) / float64(gw.W), float64(p.Y) / float64(gw.H)}
		c.Pos = np
		diag("overlay: painel %s movido para %d,%d", d.name, p.X, p.Y)
	} else if d.tab {
		switch d.name {
		case "metrics":
			c.MinMetrics = false
		case "items":
			c.MinItems = false
		}
		diag("overlay: aba %s aberta", d.name)
	} else {
		return
	}
	o.setConfig(c)
	o.poke()
}

// clique simples (apertou e soltou no mesmo lugar)
func (o *overlayApp) click(x, y int) {
	o.press(x, y)
	o.release()
}

func (o *overlayApp) poke() {
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

// redesenha o último quadro com a posição nova (durante o arraste, sem esperar o laço)
func (o *overlayApp) redraw(f ovFrame, gw ovGameWin) {
	o.paintMu.Lock()
	defer o.paintMu.Unlock()
	if time.Since(o.dragAt) < 35*time.Millisecond {
		return
	}
	o.dragAt = time.Now()
	f.Pos = o.framePos(o.config(), f.W, f.H)
	img, hits, panels := renderOverlayHits(f)
	if img == nil {
		return
	}
	o.mu.Lock()
	o.hits, o.panels = hits, panels
	o.mu.Unlock()
	ovShow(gw, img, hits)
}

// anota no registro só quando o estado muda (pra não encher o arquivo)
func (o *overlayApp) note(format string, a ...any) {
	m := fmt.Sprintf(format, a...)
	if m != o.lastNote {
		o.lastNote = m
		diag("overlay: %s", m)
	}
}

var overlay = &overlayApp{wake: make(chan struct{}, 1)}

func overlayInit(dir string) {
	o := overlay
	o.path = filepath.Join(dir, "overlay.json")
	o.cfg = ovConfig{On: true, Loading: true, Metrics: true, Items: true, Skills: true}
	if b, err := os.ReadFile(o.path); err == nil {
		_ = json.Unmarshal(b, &o.cfg)
	}
	go o.loop()
}

func (o *overlayApp) config() ovConfig {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.cfg
}

func (o *overlayApp) setConfig(c ovConfig) ovConfig {
	o.mu.Lock()
	o.cfg = c
	b, _ := json.MarshalIndent(c, "", "  ")
	_ = os.WriteFile(o.path, b, 0o644)
	o.lastSig = "" // redesenha
	o.mu.Unlock()
	return c
}

func (o *overlayApp) reset() {
	o.mu.Lock()
	o.gameKey, o.slots, o.slotsOn, o.avg, o.avgDone, o.skills, o.skillsOn = "", nil, false, ovAvg{}, false, nil, false
	o.mu.Unlock()
}

func (o *overlayApp) hide() {
	if o.shown {
		ovHide()
		o.shown, o.lastSig = false, ""
	}
}

func (o *overlayApp) loop() {
	defer func() {
		if r := recover(); r != nil {
			diag("overlay parou por erro: %v", r)
			ovHide()
		}
	}()
	for {
		wait := o.step()
		select {
		case <-time.After(wait):
		case <-o.wake:
		}
	}
}

func (o *overlayApp) step() time.Duration {
	cfg := o.config()
	if !cfg.On || !(cfg.Loading || cfg.Metrics || cfg.Items || cfg.Skills) {
		o.hide()
		return 2 * time.Second
	}
	ph, err := lcuPhase()
	if err != nil || (ph != "InProgress" && ph != "GameStart") {
		if o.lastNote != "" {
			o.note("fora de partida")
		}
		o.hide()
		if o.gameKey != "" {
			o.reset()
		}
		return 2 * time.Second
	}
	gw, ok := ovGameWindow()
	if !ok {
		o.note("fase %s, janela do jogo não encontrada", ph)
		o.hide()
		return time.Second
	}
	if o.gameKey == "" {
		o.mu.Lock()
		o.gameKey = time.Now().Format(time.RFC3339Nano)
		o.mu.Unlock()
	}
	d, err := liveData()
	loading := err != nil || d.GameData.GameTime < 1
	var f ovFrame
	f.W, f.H = gw.W, gw.H
	f.MinMetrics, f.MinItems = cfg.MinMetrics, cfg.MinItems
	f.Pos = o.framePos(cfg, gw.W, gw.H)
	if loading {
		if !cfg.Loading {
			o.hide()
			return time.Second
		}
		o.ensureSlots()
		o.mu.Lock()
		f.Slots = append([]ovSlot(nil), o.slots...)
		o.mu.Unlock()
		if len(f.Slots) == 0 {
			o.note("carregamento: sem jogadores ainda")
			o.hide()
			return time.Second
		}
	} else {
		o.ensureGameData(d)
		o.mu.Lock()
		prices, avg, skills := o.prices, o.avg, o.skills
		o.mu.Unlock()
		if cfg.Metrics {
			if m, ok := calcMetrics(d, prices, avg); ok {
				f.Metrics = &m
			}
		}
		if cfg.Items && len(prices) > 0 {
			if l, t, ok := calcItemDiff(d, prices); ok {
				f.Lanes, f.TeamDiff, f.HasItems = l, t, true
			}
		}
		if cfg.Skills {
			f.Skill, f.Level = nextSkill(d, skills)
		}
	}
	mode := "partida"
	if loading {
		mode = fmt.Sprintf("carregamento (%d jogadores)", len(f.Slots))
	}
	if !gw.Front {
		o.note("%s, jogo %dx%d fora de foco", mode, gw.W, gw.H)
		o.hide()
		return 700 * time.Millisecond
	}
	o.note("%s, jogo %dx%d em %d,%d, desenhando", mode, gw.W, gw.H, gw.X, gw.Y)
	pos := fmt.Sprintf("@%d,%d", gw.X, gw.Y)
	sig, fast := f.sig()+pos, fmt.Sprintf("%dx%d%s|%s%d|%v|%v%v|%v", f.W, f.H, pos, f.Skill, f.Level, len(f.Slots), f.MinMetrics, f.MinItems, f.Pos)
	// métricas mudam todo segundo: redesenha no máximo a cada 4 s, a não ser que a habilidade mude
	due := loading || fast != o.lastFast || time.Since(o.lastAt) >= 4*time.Second
	if !o.shown || (sig != o.lastSig && due) {
		o.paintMu.Lock()
		img, hits, panels := renderOverlayHits(f)
		if img != nil {
			o.mu.Lock()
			o.hits, o.panels, o.lastFrame, o.lastGW = hits, panels, f, gw
			o.mu.Unlock()
			ovShow(gw, img, hits)
			o.shown, o.lastSig, o.lastFast, o.lastAt = true, sig, fast, time.Now()
		}
		o.paintMu.Unlock()
	}
	if loading {
		return 700 * time.Millisecond
	}
	return time.Second
}

// busca (uma vez por partida, em segundo plano) elo e histórico dos 10 jogadores
func (o *overlayApp) ensureSlots() {
	o.mu.Lock()
	if o.slotsOn {
		o.mu.Unlock()
		return
	}
	o.slotsOn = true
	key := o.gameKey
	o.mu.Unlock()
	go func() {
		c, err := lcuConnect()
		if err != nil {
			diag("overlay: sem cliente do LoL: %v", err)
			return
		}
		c.cl.Timeout = 12 * time.Second
		names := map[int]string{}
		var cs []rmChamp
		if _, err := c.do("GET", "/lol-game-data/assets/v1/champion-summary.json", nil, &cs); err == nil {
			for _, ch := range cs {
				names[ch.ID] = ch.Name
			}
		}
		slots, err := lcuGameSlots(c, func(id int) string {
			if n, ok := names[id]; ok {
				return n
			}
			return remote.champName(id)
		})
		if err != nil {
			diag("overlay: jogadores: %v", err)
			o.mu.Lock()
			o.slotsOn = false // tenta de novo no próximo passo
			o.mu.Unlock()
			return
		}
		publish := func() {
			o.mu.Lock()
			if o.gameKey == key {
				o.slots = append([]ovSlot(nil), slots...)
			}
			o.mu.Unlock()
		}
		n100 := 0
		for _, x := range slots {
			if x.Team == 100 {
				n100++
			}
		}
		diag("overlay: jogadores da partida: %d no azul, %d no vermelho", n100, len(slots)-n100)
		publish()
		var wg sync.WaitGroup
		var smu sync.Mutex
		sem := make(chan struct{}, 3)
		for i := range slots {
			if slots[i].Puuid == "" {
				smu.Lock()
				slots[i].Ready = true
				smu.Unlock()
				continue
			}
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				rank, wr := lcuRankOf(c, slots[i].Puuid)
				games, _ := lcuHistoryOf(c, slots[i].Puuid, 20)
				smu.Lock()
				slots[i].Rank, slots[i].WR = rank, wr
				fillSlotHistory(&slots[i], games)
				slots[i].Ready = true
				smu.Unlock()
				smu.Lock()
				publish()
				smu.Unlock()
			}(i)
		}
		wg.Wait()
		publish()
		ok := 0
		for _, x := range slots {
			if x.Rank != "" {
				ok++
			}
		}
		diag("overlay: elo e histórico prontos (%d de %d com elo)", ok, len(slots))
	}()
}

// preços dos itens, médias do histórico e ordem de habilidades (uma vez por partida)
func (o *overlayApp) ensureGameData(d *ldAll) {
	o.mu.Lock()
	needPrices := len(o.prices) == 0
	needAvg := !o.avgDone
	needSkills := !o.skillsOn
	o.avgDone, o.skillsOn = true, true
	if needPrices {
		o.prices = map[int]int{} // não pede de novo enquanto busca
	}
	o.mu.Unlock()
	me := d.me()
	if needPrices || needAvg {
		go func() {
			c, err := lcuConnect()
			if err != nil {
				return
			}
			c.cl.Timeout = 15 * time.Second
			if needPrices {
				var items []struct {
					ID         int `json:"id"`
					PriceTotal int `json:"priceTotal"`
				}
				if _, err := c.do("GET", "/lol-game-data/assets/v1/items.json", nil, &items); err == nil {
					p := map[int]int{}
					for _, it := range items {
						p[it.ID] = it.PriceTotal
					}
					o.mu.Lock()
					o.prices = p
					o.mu.Unlock()
				} else {
					o.mu.Lock()
					o.prices = nil
					o.mu.Unlock()
				}
			}
			if needAvg && me != nil {
				var cur struct {
					Puuid string `json:"puuid"`
				}
				if _, err := c.do("GET", "/lol-summoner/v1/current-summoner", nil, &cur); err == nil && cur.Puuid != "" {
					games, _ := lcuHistoryOf(c, cur.Puuid, 20)
					champ := 0
					var cs []rmChamp
					_, _ = c.do("GET", "/lol-game-data/assets/v1/champion-summary.json", nil, &cs)
					for _, ch := range append(cs, remote.champList()...) {
						if strings.EqualFold(ch.Alias, champKeyOf(me)) || ch.Name == me.ChampionName {
							champ = ch.ID
						}
					}
					a := historyAvg(games, champ, d.GameData.GameMode)
					o.mu.Lock()
					o.avg = a
					o.mu.Unlock()
				}
			}
		}()
	}
	if needSkills && me != nil {
		go func() {
			pos := map[string]string{"TOP": "top", "JUNGLE": "jungle", "MIDDLE": "mid", "BOTTOM": "adc", "UTILITY": "sup"}[me.Position]
			if pos == "" {
				pos = "mid"
			}
			b, err := opggChampBuild(me.ChampionName, champKeyOf(me), pos)
			if err != nil {
				diag("overlay: ordem de habilidades: %v", err)
				return
			}
			o.mu.Lock()
			o.skills = b.Skills
			o.mu.Unlock()
		}()
	}
}

// ---- quadro a desenhar ----

type ovFrame struct {
	W, H                 int
	Slots                []ovSlot
	Metrics              *ovMetrics
	Lanes                []ovLane
	TeamDiff             int
	HasItems             bool
	Skill                string
	Level                int
	MinMetrics, MinItems bool
	Pos                  map[string]image.Point
}

// assinatura do que aparece na tela (só redesenha quando muda)
func (f ovFrame) sig() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%dx%d|", f.W, f.H)
	for _, s := range f.Slots {
		t, _ := slotBadge(s)
		fmt.Fprintf(&b, "%s%d%s%d%s;", s.Champ, s.Team, s.Rank, s.WR, t)
	}
	if m := f.Metrics; m != nil {
		fmt.Fprintf(&b, "m%.1f/%.0f/%.0f/%.1f|", m.CSMin, m.GoldMin, m.KP, m.VisMin)
	}
	for _, l := range f.Lanes {
		fmt.Fprintf(&b, "%s%d;", l.Lane, l.Diff/50)
	}
	fmt.Fprintf(&b, "t%d|s%s%d|%v%v|%v", f.TeamDiff/50, f.Skill, f.Level, f.MinMetrics, f.MinItems, f.Pos)
	return b.String()
}
