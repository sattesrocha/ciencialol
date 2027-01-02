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
	"fmt"
	"image"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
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
	// seleção de campeões: janelinha ao lado do cliente, importar ao travar, lembrete de importar
	Sel          bool `json:"sel"`
	ImportOnLock bool `json:"importOnLock"`
	Remind       bool `json:"remind"`
	// overlays novos da partida
	Death     bool `json:"death"`     // painel enquanto você está morto
	Core      bool `json:"core"`      // item principal e ouro que falta
	Objective bool `json:"objective"` // inimigos mortos: dá objetivo
	Spike     bool `json:"spike"`     // pico do inimigo da rota
	Timers    bool `json:"timers"`    // dragão, Arauto, Barão
	// painéis novos minimizados
	Min map[string]bool `json:"min,omitempty"`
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
	RiotGameName    string   `json:"riotIdGameName"`
	Team            string   `json:"team"` // ORDER (azul) ou CHAOS (vermelho)
	Position        string   `json:"position"`
	Level           int      `json:"level"`
	IsDead          bool     `json:"isDead"`
	RespawnTimer    float64  `json:"respawnTimer"`
	Items           []ldItem `json:"items"`
	Runes           struct {
		Keystone struct {
			ID int `json:"id"`
		} `json:"keystone"`
		SecondaryRuneTree struct {
			ID int `json:"id"`
		} `json:"secondaryRuneTree"`
	} `json:"runes"`
	Scores struct {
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
	Events struct {
		Events []ldEvent `json:"Events"`
	} `json:"events"`
}

type ldEvent struct {
	EventName  string   `json:"EventName"`
	EventTime  float64  `json:"EventTime"`
	KillerName string   `json:"KillerName"`
	KillStreak int      `json:"KillStreak"`
	Stolen     any      `json:"Stolen"` // "True"/"False" (texto) no jogo
	Acer       string   `json:"Acer"`
	Recipient  string   `json:"Recipient"`
	DragonType string   `json:"DragonType"`
	Assisters  []string `json:"Assisters"`
}

// a partida começou de verdade (os campeões entraram no mapa): o jogo registra o evento GameStart.
// Na tela de carregamento o jogo já responde e até o relógio anda, mas esse evento ainda não existe.
func (d *ldAll) started() bool {
	for _, e := range d.Events.Events {
		if e.EventName == "GameStart" {
			return true
		}
	}
	return false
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
	Me         bool // a sua rota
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
	used := map[*ldPlayer]bool{}
	row := func(lane string, x, y *ldPlayer) {
		used[x], used[y] = true, true
		lanes = append(lanes, ovLane{lane, x.ChampionName, y.ChampionName, itemValue(x, prices) - itemValue(y, prices), x == me})
	}
	// rota a rota, com quem tiver a mesma rota dos dois lados (partida com bots pode faltar rota em alguém)
	for _, pos := range laneOrder {
		if x, y := a[pos], b[pos]; x != nil && y != nil && !used[x] && !used[y] {
			row(laneName[pos], x, y)
		}
	}
	// quem sobrou (sem rota ou rota repetida): na ordem da lista, você primeiro
	var restA, restB []*ldPlayer
	for _, p := range mine {
		if !used[p] {
			if p == me {
				restA = append([]*ldPlayer{p}, restA...)
			} else {
				restA = append(restA, p)
			}
		}
	}
	for _, p := range them {
		if !used[p] {
			restB = append(restB, p)
		}
	}
	for i := 0; i < len(restA) && i < len(restB); i++ {
		lane := ""
		if restA[i] == me {
			lane = "Você"
		}
		row(lane, restA[i], restB[i])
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
	if level <= spent {
		return "", level
	}
	// limites do jogo: básicas até (nível+1)/2 e no máximo 5; ultimate nos níveis 6, 11 e 16
	can := func(k string) bool {
		if k == "R" {
			rc := 0
			switch {
			case level >= 16:
				rc = 3
			case level >= 11:
				rc = 2
			case level >= 6:
				rc = 1
			}
			return lv["R"] < rc
		}
		return lv[k] < 5 && lv[k] < (level+1)/2
	}
	// 1) segue a ordem do op.gg: a primeira que ainda está abaixo do que a ordem pede neste ponto
	want := map[string]int{}
	for i, k := range order {
		want[k]++
		if i >= spent && lv[k] < want[k] && can(k) {
			return k, level
		}
	}
	// 2) a ordem acabou ou foi seguida diferente: ultimate primeiro, depois quem a build maximiza antes
	prio := []string{"R"}
	seen := map[string]bool{"R": true}
	cnt := map[string]int{}
	for _, k := range order {
		cnt[k]++
		if cnt[k] == 5 && !seen[k] {
			prio, seen[k] = append(prio, k), true
		}
	}
	type kc struct {
		k string
		n int
	}
	var rest []kc
	for _, k := range []string{"Q", "W", "E"} {
		if !seen[k] {
			rest = append(rest, kc{k, cnt[k]})
		}
	}
	sort.SliceStable(rest, func(i, j int) bool { return rest[i].n > rest[j].n })
	for _, r := range rest {
		prio = append(prio, r.k)
	}
	for _, k := range prio {
		if can(k) {
			return k, level
		}
	}
	return "", level
}

// ---- estado e laço ----

type overlayApp struct {
	mu   sync.Mutex
	path string
	cfg  ovConfig

	gameKey    string // muda a cada partida
	scoutUser  int    // painel da partida nesta partida: 0 automático, 1 aberto, 2 minimizado
	prices     map[int]int
	vals       map[int]int // valor de cada item pro "Valor em itens" (0 = item inicial ou consumível)
	items      map[int]ovItemInfo
	invAt      map[int]time.Time // quando cada item entrou no seu inventário nesta partida
	lastCore   string
	choiceAt   time.Time // última compra vista pelo painel "Fechando item"
	choiceSeen time.Time // quando essa compra foi vista
	spike      ovSpike
	avg        ovAvg
	avgDone    bool
	skills     []string
	skillsOn   bool
	lastSig    string
	lastFast   string
	lastAt     time.Time
	shown      bool
	lastNote   string
	hits       []ovHit
	panels     map[string]image.Rectangle
	lastFrame  ovFrame
	lastGW     ovGameWin
	drag       *ovDrag
	livePos    map[string]image.Point
	dragAt     time.Time
	paintMu    sync.Mutex
	wake       chan struct{}
	introDone  bool        // já tocou a animação de entrada nesta partida
	introGG    bool        // já tocou a do começo da partida ("bom jogo")
	seenLive   bool        // a partida já começou (o jogo respondeu com o tempo andando)
	introBusy  bool        // tocando agora
	frontAt    time.Time   // desde quando a janela do jogo está na frente
	isNatal    func() bool // tema de Natal ligado (neve na animação)
}

// animação de entrada: escurece a tela, toca ~3,4 s e libera o overlay
func (o *overlayApp) playIntro(gw ovGameWin, hint string) {
	defer func() {
		if r := recover(); r != nil {
			diag("overlay: animação parou por erro: %v", r)
		}
		ovIntroHide()
		o.mu.Lock()
		o.introBusy, o.lastSig = false, ""
		o.mu.Unlock()
		o.poke()
	}()
	natal := o.isNatal != nil && o.isNatal()
	r := introRect(gw.W, gw.H)
	s := float64(gw.H) / 1080
	ovIntroVeil(gw, renderVeil(gw.W, gw.H))
	t0 := time.Now()
	diag("overlay: animação \"%s\" começou", hint)
	var away time.Time
	for {
		real := float64(time.Since(t0).Milliseconds())
		if real > introTotal {
			return
		}
		t := introClock(real)
		if g, ok := ovGameWindow(); !ok || !g.Front {
			// o jogo perde o foco por instantes enquanto a janela abre: só para se ficar fora mais de 1 s
			if away.IsZero() {
				away = time.Now()
			} else if time.Since(away) > time.Second {
				if real < introHoldAt { // mal apareceu: toca de novo quando o jogo voltar
					o.mu.Lock()
					if hint == "bom jogo" {
						o.introGG = false
					} else {
						o.introDone = false
					}
					o.mu.Unlock()
				}
				diag("overlay: animação parou (jogo fora de foco)")
				return
			}
			time.Sleep(30 * time.Millisecond)
			continue
		}
		away = time.Time{}
		img := renderIntro(t, r.Dx(), r.Dy(), s, natal, hint)
		ovIntroFrame(gw.X+r.Min.X, gw.Y+r.Min.Y, img, uint8(introVeil(t)*255))
		if d := 30*time.Millisecond - time.Since(t0.Add(time.Duration(real)*time.Millisecond)); d > 0 {
			time.Sleep(d)
		}
	}
}

type ovDrag struct {
	name          string
	tab           bool
	start, origin image.Point
	moved         bool
	size          image.Point // tamanho do painel (pra não sair da tela)
	at            time.Time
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
	for _, h := range o.hits { // botões (–, ×, ícones) antes da área de arrastar que fica por baixo deles
		if image.Pt(x, y).In(h.R) && !strings.HasPrefix(h.Action, "drag:") {
			act = h.Action
			break
		}
	}
	if act == "" {
		for _, h := range o.hits {
			if image.Pt(x, y).In(h.R) {
				act = h.Action
				break
			}
		}
	}
	c := o.cfg
	kind, name, _ := strings.Cut(act, ":")
	if kind == "pin" || kind == "unpin" { // "Fechando item": você escolheu (ou soltou) o item
		id, _ := strconv.Atoi(name)
		if kind == "unpin" {
			id = 0
		}
		setCorePin(id)
		o.lastSig = ""
		o.mu.Unlock()
		diag("overlay: fechando item escolhido: %d", id)
		o.poke()
		return
	}
	if kind == "drag" || kind == "tab" {
		o.drag = &ovDrag{name: name, tab: kind == "tab", start: image.Pt(x, y), origin: o.panels[name].Min, at: time.Now()}
		o.mu.Unlock()
		return
	}
	if act == "min:scout" || act == "max:scout" {
		o.scoutUser = map[bool]int{true: 2, false: 1}[act == "min:scout"]
		o.lastSig = ""
		o.mu.Unlock()
		diag("overlay: clique em %d,%d: %s", x, y, act)
		o.poke()
		return
	}
	o.mu.Unlock()
	switch act {
	case "min:metrics", "max:metrics":
		c.MinMetrics = act == "min:metrics"
	case "min:items", "max:items":
		c.MinItems = act == "min:items"
	default:
		if kind != "min" && kind != "max" {
			return
		}
		nm := map[string]bool{}
		for k, v := range c.Min {
			nm[k] = v
		}
		nm[name] = kind == "min"
		c.Min = nm
	}
	diag("overlay: clique em %d,%d: %s", x, y, act)
	o.setConfig(c)
	o.poke()
}

// mouse andou com o botão apertado: arrasta o painel.
// No começo do arraste: redesenha a tela sem esse painel e põe o painel numa janelinha própria;
// depois, cada movimento só muda a janelinha de lugar (nada é redesenhado).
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
	first := !d.moved
	d.moved = true
	if o.livePos == nil {
		o.livePos = map[string]image.Point{}
	}
	f, gw, shown := o.lastFrame, o.lastGW, o.shown
	np := d.origin.Add(delta)
	if d.size.X > 0 {
		np.X = max(0, min(np.X, gw.W-d.size.X))
		np.Y = max(0, min(np.Y, gw.H-d.size.Y))
	}
	o.livePos[d.name] = np
	o.mu.Unlock()
	if !shown {
		return
	}
	if first {
		o.paintMu.Lock()
		f.Pos = o.framePos(o.config(), f.W, f.H)
		piece := f
		piece.Only = d.name
		pimg, _, ppanels := renderOverlayHits(piece)
		r, ok := ppanels[d.name]
		if pimg == nil || !ok || r.Empty() {
			o.paintMu.Unlock()
			return
		}
		small := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		for yy := 0; yy < r.Dy(); yy++ {
			copy(small.Pix[yy*small.Stride:yy*small.Stride+r.Dx()*4], pimg.Pix[pimg.PixOffset(r.Min.X, r.Min.Y+yy):pimg.PixOffset(r.Min.X, r.Min.Y+yy)+r.Dx()*4])
		}
		rest := f
		rest.Hide = d.name
		rimg, _, rpanels := renderOverlayHits(rest)
		o.mu.Lock()
		d.size = r.Size()
		o.mu.Unlock()
		ovDragShow(gw.X+np.X, gw.Y+np.Y, small)
		if rimg != nil {
			ovShow(gw, rimg, rpanels, rest.Loading)
		}
		o.paintMu.Unlock()
		return
	}
	ovDragMove(gw.X+np.X, gw.Y+np.Y)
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
	if d.moved {
		defer func() {
			o.redrawNow()
			ovDragHide()
		}()
	}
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
		case "scout":
			o.mu.Lock()
			o.scoutUser, o.lastSig = 1, ""
			o.mu.Unlock()
			diag("overlay: aba scout aberta")
			o.poke()
			return
		default:
			nm := map[string]bool{}
			for k, v := range c.Min {
				nm[k] = v
			}
			delete(nm, d.name)
			c.Min = nm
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

// redesenha o último quadro já (com as posições gravadas)
func (o *overlayApp) redrawNow() {
	o.mu.Lock()
	f, gw, shown := o.lastFrame, o.lastGW, o.shown
	o.mu.Unlock()
	if !shown {
		return
	}
	o.paintMu.Lock()
	defer o.paintMu.Unlock()
	c := o.config()
	f.Pos = o.framePos(c, f.W, f.H)
	f.MinMetrics, f.MinItems = c.MinMetrics, c.MinItems
	f.Min = c.Min
	img, hits, panels := renderOverlayHits(f)
	if img == nil {
		return
	}
	o.mu.Lock()
	o.hits, o.panels, o.lastFrame = hits, panels, f
	o.mu.Unlock()
	ovShow(gw, img, panels, f.Loading)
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
	loadLastBuild(dir)
	o.cfg = ovConfig{On: true, Loading: true, Metrics: true, Items: true, Skills: true, Sel: true, ImportOnLock: true, Remind: true,
		Death: true, Core: true, Objective: true, Spike: true, Timers: true}
	if b, err := os.ReadFile(o.path); err == nil {
		_ = json.Unmarshal(b, &o.cfg)
	}
	go o.loop()
	go postgame.loop()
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
	o.gameKey, o.scoutUser, o.avg, o.avgDone, o.skills, o.skillsOn = "", 0, ovAvg{}, false, nil, false
	o.introDone, o.introGG, o.seenLive = false, false, false
	o.spike = ovSpike{}
	o.invAt = nil
	setCorePin(0)
	setGameSet(nil)
	setGameOpgg(nil)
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
	ph, err := lcuPhase()
	if err == nil && cfg.On && cfg.Loading {
		scout.step(ph) // seleção de campeões e partida: busca os jogadores (também pro app)
	}
	if err != nil {
		ph = ""
	}
	champsel.step(ph, cfg) // janelinha da seleção (vale mesmo com o overlay do jogo desligado)
	if ph == "ChampSelect" && cfg.Sel {
		o.hide()
		if o.gameKey != "" {
			o.reset()
		}
		return time.Second
	}
	if !cfg.On || !(cfg.Loading || cfg.Metrics || cfg.Items || cfg.Skills || cfg.Death || cfg.Core || cfg.Objective || cfg.Spike || cfg.Timers) {
		o.hide()
		return 2 * time.Second
	}
	if err != nil || (ph != "InProgress" && ph != "GameStart") {
		if o.lastNote != "" {
			o.note("fora de partida")
		}
		o.hide()
		if o.gameKey != "" {
			o.reset()
		}
		if ph == "ChampSelect" {
			return 1500 * time.Millisecond
		}
		return 2 * time.Second
	}
	gw, ok := ovGameWindow()
	if !ok {
		o.note("fase %s, janela do jogo não encontrada", ph)
		o.hide()
		return 300 * time.Millisecond // o card aparece logo que a janela abrir
	}
	if o.gameKey == "" {
		o.mu.Lock()
		o.gameKey = time.Now().Format(time.RFC3339Nano)
		o.mu.Unlock()
	}
	d, err := liveData()
	o.mu.Lock()
	seen := o.seenLive
	o.mu.Unlock()
	justStarted := false
	if err == nil && d.started() && !seen {
		o.mu.Lock()
		o.seenLive = true
		o.mu.Unlock()
		seen = true
		justStarted = d.GameData.GameTime < 25 // começou agora (não é o app aberto no meio da partida)
	}
	if seen && (err != nil || !d.started()) {
		// a partida já começou e o jogo demorou a responder: não é tela de carregamento,
		// só pula este passo (nada de animação nem caixas no meio do jogo)
		return time.Second
	}
	// carregando até o jogo registrar o início da partida
	loading := err != nil || !d.started()
	if err == nil {
		looks.setRunes(d) // runas de todo mundo pros cards da tela de carregamento
	}
	// animação: no começo da tela de carregamento ("analisando a partida") e quando a partida
	// começa ("bom jogo"), uma vez cada por partida
	if gw.Front && o.frontAt.IsZero() {
		o.frontAt = time.Now()
	} else if !gw.Front {
		o.frontAt = time.Time{}
	}
	// a janela do jogo acabou de abrir: espera ela ficar na frente por um instante antes da animação
	if cfg.Loading && gw.Front && time.Since(o.frontAt) > 700*time.Millisecond {
		o.mu.Lock()
		hint := ""
		switch {
		case loading && !o.introDone:
			o.introDone, hint = true, "analisando a partida"
		case !loading && justStarted && !o.introGG:
			o.introDone, o.introGG, hint = true, true, "bom jogo"
		}
		if hint != "" {
			o.introBusy = true
		}
		o.mu.Unlock()
		if hint != "" {
			o.hide()
			go o.playIntro(gw, hint)
		}
	}
	o.mu.Lock()
	busy := o.introBusy || (cfg.Loading && loading && gw.Front && !o.introDone) // esperando a animação começar
	o.mu.Unlock()
	if busy {
		return 80 * time.Millisecond
	}
	var f ovFrame
	f.W, f.H = gw.W, gw.H
	f.MinMetrics, f.MinItems = cfg.MinMetrics, cfg.MinItems
	f.Min = cfg.Min
	f.Pos = o.framePos(cfg, gw.W, gw.H)
	f.Loading = loading
	if cfg.Loading && loading { // só na tela de carregamento; na partida não aparece (fica no app, em Partida atual)
		f.Players = scout.view()
		open := loading // aberto no carregamento; na partida vira a aba "Partida" (abre com um clique)
		o.mu.Lock()
		switch o.scoutUser {
		case 1:
			open = true
		case 2:
			open = false
		}
		o.mu.Unlock()
		f.ScoutOpen = open
	}
	if loading {
		if len(f.Players) == 0 {
			o.note("carregamento: sem jogadores ainda")
			o.hide()
			return time.Second
		}
	} else {
		o.ensureGameData(d)
		o.mu.Lock()
		prices, vals, avg, skills := o.prices, o.vals, o.avg, o.skills
		o.mu.Unlock()
		if cfg.Metrics {
			if m, ok := calcMetrics(d, prices, avg); ok {
				f.Metrics = &m
			}
		}
		if cfg.Items && len(prices) > 0 {
			if len(vals) == 0 {
				vals = prices
			}
			if l, t, ok := calcItemDiff(d, vals); ok {
				f.Lanes, f.TeamDiff, f.HasItems = l, t, true
			}
		}
		o.mu.Lock()
		items := o.items
		o.mu.Unlock()
		var core *ovCore
		hideCore := false
		if (cfg.Core || cfg.Death) && len(items) > 0 {
			inv := o.trackInv(d)
			core = calcCore(d, items, inv)
			// sem escolher o item: o painel do canto some 20 s depois da compra e volta na próxima
			if core != nil && !core.Pinned {
				var last time.Time
				for _, t := range inv {
					if t.After(last) {
						last = t
					}
				}
				if !last.Equal(o.choiceAt) {
					o.choiceAt, o.choiceSeen = last, time.Now()
				}
				hideCore = time.Since(o.choiceSeen) > 20*time.Second
			}
		}
		if cfg.Core && !hideCore {
			f.Core = core
		}
		if k := coreKey(core); k != o.lastCore {
			o.lastCore = k
			diag("overlay: fechando item: %s", k)
		}
		if me := d.me(); cfg.Death && me != nil && me.IsDead && core != nil { // só se está montando um item
			f.Dead, f.Respawn = true, me.RespawnTimer
			if core.ID > 0 {
				f.DeathCore = core
			}
		}
		tm := calcTimers(d)
		if cfg.Timers {
			f.Timers = &tm
		}
		if cfg.Spike && len(items) > 0 {
			o.mu.Lock()
			f.Foe = o.spike.step(d, items)
			o.mu.Unlock()
		}
		if cfg.Skills {
			f.Skill, f.Level = nextSkill(d, skills)
			ab := d.ActivePlayer.Abilities
			f.AbLv = [4]int{ab.Q.AbilityLevel, ab.W.AbilityLevel, ab.E.AbilityLevel, ab.R.AbilityLevel}
		}
	}
	mode := "partida"
	if loading {
		mode = fmt.Sprintf("carregamento (%d jogadores)", len(f.Players))
	}
	if !gw.Front {
		o.note("%s, jogo %dx%d fora de foco", mode, gw.W, gw.H)
		o.hide()
		return 700 * time.Millisecond
	}
	o.note("%s, jogo %dx%d em %d,%d, desenhando", mode, gw.W, gw.H, gw.X, gw.Y)
	pos := fmt.Sprintf("@%d,%d", gw.X, gw.Y)
	sig, fast := f.sig()+pos, fmt.Sprintf("%dx%d%s|%s%d|%v|%v%v|%v", f.W, f.H, pos, f.Skill, f.Level, len(f.Players), f.MinMetrics, f.MinItems, f.Pos)
	// cada painel tem a própria janelinha e só ela é redesenhada quando muda: dá pra atualizar todo segundo
	due := loading || fast != o.lastFast || time.Since(o.lastAt) >= time.Second
	o.mu.Lock()
	dragging := o.drag != nil && o.drag.moved
	stale := o.drag != nil && time.Since(o.drag.at) > 20*time.Second
	o.mu.Unlock()
	if stale { // não deveria acontecer; garante que nada fica travado
		o.release()
		dragging = false
	}
	if !dragging && (!o.shown || (sig != o.lastSig && due)) {
		o.paintMu.Lock()
		img, hits, panels := renderOverlayHits(f)
		if img != nil {
			o.mu.Lock()
			o.hits, o.panels, o.lastFrame, o.lastGW = hits, panels, f, gw
			o.mu.Unlock()
			ovShow(gw, img, panels, f.Loading)
			o.shown, o.lastSig, o.lastFast, o.lastAt = true, sig, fast, time.Now()
		}
		o.paintMu.Unlock()
	}
	if loading {
		return 700 * time.Millisecond
	}
	return time.Second
}

// anota quando cada item apareceu no seu inventário (pra saber o que você comprou por último)
func (o *overlayApp) trackInv(d *ldAll) map[int]time.Time {
	me := d.me()
	o.mu.Lock()
	defer o.mu.Unlock()
	first := o.invAt == nil
	if first {
		o.invAt = map[int]time.Time{}
	}
	if me == nil {
		return o.invAt
	}
	now := time.Now()
	cur := map[int]bool{}
	for _, it := range me.Items {
		cur[it.ItemID] = true
		if _, ok := o.invAt[it.ItemID]; !ok {
			t := now
			if first { // app aberto no meio da partida: o que já estava lá conta como antigo
				t = time.Time{}
			}
			o.invAt[it.ItemID] = t
		}
	}
	for id := range o.invAt {
		if !cur[id] {
			delete(o.invAt, id)
		}
	}
	m := make(map[int]time.Time, len(o.invAt))
	for k, v := range o.invAt {
		m[k] = v
	}
	return m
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
					ID               int      `json:"id"`
					Name             string   `json:"name"`
					PriceTotal       int      `json:"priceTotal"`
					From             []int    `json:"from"`
					To               []int    `json:"to"`
					Categories       []string `json:"categories"`
					InStore          *bool    `json:"inStore"`
					RequiredChampion string   `json:"requiredChampion"`
					RequiredAlly     string   `json:"requiredAlly"`
					IconPath         string   `json:"iconPath"`
				}
				if _, err := c.do("GET", "/lol-game-data/assets/v1/items.json", nil, &items); err == nil {
					p, vals := map[int]int{}, map[int]int{}
					info := map[int]ovItemInfo{}
					for _, it := range items {
						p[it.ID] = it.PriceTotal
						boots, consum := false, false
						for _, cat := range it.Categories {
							switch cat {
							case "Boots":
								boots = true
							case "Consumable", "Trinket":
								consum = true
							}
						}
						// "Valor em itens": como a Blitz, não conta o que todo mundo compra com o ouro do começo
						// (Doran, pet da selva, item de suporte, Ceifador), nem poções, sentinelas e amuletos
						v := it.PriceTotal
						if consum || (len(it.To) == 0 && it.PriceTotal <= 500 && !boots) {
							v = 0
						}
						vals[it.ID] = v
						store := it.InStore == nil || *it.InStore
						info[it.ID] = ovItemInfo{Name: it.Name, Total: it.PriceTotal, From: it.From, To: it.To, Boots: boots, Icon: it.IconPath,
							Final: len(it.To) == 0 && store && it.RequiredChampion == "" && it.RequiredAlly == "" && it.ID < 100000}
					}
					o.mu.Lock()
					o.prices, o.vals, o.items = p, vals, info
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
					if ids := ciencialolSetItems(c, champ); len(ids) > 0 {
						setGameSet(ids)
						diag("overlay: build do arsenal do Ciência LOL: %d itens", len(ids))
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
				time.AfterFunc(30*time.Second, func() { // tenta de novo daqui a pouco
					o.mu.Lock()
					o.skillsOn = false
					o.mu.Unlock()
				})
				return
			}
			setGameOpgg(append(append([]int(nil), b.Boots...), b.Items...))
			o.mu.Lock()
			o.skills = b.Skills
			o.mu.Unlock()
		}()
	}
}

// ---- quadro a desenhar ----

type ovFrame struct {
	W, H                 int
	Players              []ovPlayer
	Loading, ScoutOpen   bool
	Metrics              *ovMetrics
	Lanes                []ovLane
	TeamDiff             int
	HasItems             bool
	Skill                string
	Level                int
	AbLv                 [4]int // pontos em Q, W, E, R
	Only, Hide           string // pro arraste: desenhar só um painel / todos menos um
	MinMetrics, MinItems bool
	Pos                  map[string]image.Point
	// overlays novos
	Core      *ovCore
	Dead      bool
	Respawn   float64
	DeathCore *ovCore
	Timers    *ovTimers
	Alerts    []ovAlert
	Foe       []ovAlert // avisos do inimigo da rota (ao lado)
	Min       map[string]bool
}

func (f ovFrame) shows(name string) bool {
	return (f.Only == "" || f.Only == name) && f.Hide != name
}

// assinatura do que aparece na tela (só redesenha quando muda)
func (f ovFrame) sig() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%dx%d|", f.W, f.H)
	for _, p := range f.Players {
		fmt.Fprintf(&b, "%s%s%d%v%d%v%d;", p.Champ, p.Rank, p.SeasonWR, p.Ready, p.Group, p.Badges, p.ChampN)
	}
	fmt.Fprintf(&b, "L%vO%v|", f.Loading, f.ScoutOpen)
	if m := f.Metrics; m != nil {
		fmt.Fprintf(&b, "m%.1f/%.0f/%.0f/%.1f|", m.CSMin, m.GoldMin, m.KP, m.VisMin)
	}
	for _, l := range f.Lanes {
		fmt.Fprintf(&b, "%s%d;", l.Lane, l.Diff/50)
	}
	fmt.Fprintf(&b, "t%d|s%s%d|%v%v|%v", f.TeamDiff/50, f.Skill, f.Level, f.MinMetrics, f.MinItems, f.Pos)
	if f.Core != nil {
		fmt.Fprintf(&b, "|c%d/%d/%v/%v/%d", f.Core.ID, f.Core.Remain, f.Core.Gold >= f.Core.Remain, f.Core.Pinned, len(f.Core.Options))
		for _, op := range f.Core.Options {
			fmt.Fprintf(&b, ",%d", op.ID)
		}
		if f.Core.Gold < f.Core.Remain {
			fmt.Fprintf(&b, "/%d", (f.Core.Remain-f.Core.Gold)/25)
		}
	}
	fmt.Fprintf(&b, "|d%v%d", f.Dead, int(math.Ceil(f.Respawn)))
	if f.DeathCore != nil {
		fmt.Fprintf(&b, "/%d/%d", f.DeathCore.ID, (f.DeathCore.Remain-f.DeathCore.Gold)/25)
	}
	if t := f.Timers; t != nil {
		fmt.Fprintf(&b, "|tm%d/%d/%d/%d/%v", int(math.Ceil(t.Dragon)), int(math.Ceil(t.Grubs)), int(math.Ceil(t.Herald)), int(math.Ceil(t.Baron)), t.Elder)
		fmt.Fprintf(&b, "/b%d%v/e%d%v", int(math.Ceil(t.BaronBuff)), t.BaronUs, int(math.Ceil(t.ElderBuff)), t.ElderUs)
	}
	for _, a := range f.Alerts {
		b.WriteString("|a" + a.Text)
	}
	for _, a := range f.Foe {
		b.WriteString("|f" + a.Text)
	}
	fmt.Fprintf(&b, "|m%v", f.Min)
	return b.String()
}
