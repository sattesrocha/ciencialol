package main

// Overlays novos da partida (cada um liga/desliga no app, aba Overlay):
//   - Tela de morte: painel no canto enquanto você está morto (renasce em, item que está fechando)
//   - Item principal: o item grande que você está montando e quanto ouro falta pra fechar
//   - Janela de objetivo: inimigos mortos por bastante tempo → dá dragão/Barão/torre
//   - Números: o seu time está em mais ou em menos (5v3, 3v5)
//   - Pico do inimigo da rota: chegou no 6 antes de você, fechou um item grande
//   - Timers: dragão, Arauto e Barão
// Tudo vem da API do próprio jogo (127.0.0.1:2999) e da lista de itens do cliente.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type ovItemInfo struct {
	Name  string
	Total int
	From  []int
	To    []int // itens que usam este (vazio = item completo)
	Final bool  // item grande (não vira outro item)
	Boots bool
	Icon  string
}

type ovCore struct {
	ID      int // 0 = você precisa escolher entre as Options
	Name    string
	Remain  int // ouro que falta no item (descontando as partes que você já tem)
	Gold    int // ouro na mão
	Icon    string
	Pinned  bool        // escolhido por você (clique)
	Options []ovCoreOpt // itens possíveis com as peças que você tem
}

type ovCoreOpt struct {
	ID   int
	Name string
	Icon string
}

// item travado com um clique no painel (vale até fechar o item ou vender as peças)
var corePin struct {
	sync.Mutex
	id int
}

func setCorePin(id int) {
	corePin.Lock()
	corePin.id = id
	corePin.Unlock()
}

func getCorePin() int {
	corePin.Lock()
	defer corePin.Unlock()
	return corePin.id
}

type ovAlert struct {
	Text string
	Kind string // good | bad | info
}

type ovTimers struct {
	Dragon, Grubs, Herald, Baron float64 // segundos até nascer; 0 = vivo; -1 = não aparece
	Elder                        bool    // o próximo dragão é o Ancião (alguém já tem a alma)
	BaronBuff, ElderBuff         float64 // segundos que ainda faltam do buff do Barão / do Ancião; 0 = ninguém tem
	BaronUs, ElderUs             bool    // o buff é do seu time
}

// time de quem matou (nome do evento → jogador)
func (d *ldAll) teamOf(name string) string {
	if name == "" {
		return ""
	}
	for _, p := range d.AllPlayers {
		id, _, _ := strings.Cut(p.RiotID, "#")
		if name == p.RiotGameName || name == id || name == p.RiotID || name == p.SummonerName || name == p.ChampionName {
			return p.Team
		}
	}
	return ""
}

// conjunto do arsenal desta partida (lido do LoL no começo da partida)
var curSet struct {
	sync.Mutex
	items []int
}

func gameSet() []int {
	curSet.Lock()
	defer curSet.Unlock()
	return append([]int(nil), curSet.items...)
}

// itens mais comprados com o seu campeão (op.gg), pra desempatar quando a peça serve pra vários
var curOpgg struct {
	sync.Mutex
	items []int
}

func setGameOpgg(ids []int) {
	curOpgg.Lock()
	curOpgg.items = ids
	curOpgg.Unlock()
}

func gameOpgg() []int {
	curOpgg.Lock()
	defer curOpgg.Unlock()
	return append([]int(nil), curOpgg.items...)
}

func setGameSet(ids []int) {
	curSet.Lock()
	curSet.items = ids
	curSet.Unlock()
}

// última build importada (pra saber qual item grande vem a seguir)
var lastBuild struct {
	sync.Mutex
	champKey int
	champ    string
	items    []int
	at       time.Time
}

func recordImportedBuild(b lcuBuild) {
	var ids []int
	seen := map[int]bool{}
	for _, bl := range b.Blocks {
		for _, s := range bl.Items {
			if id, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && id > 0 && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	lastBuild.Lock()
	lastBuild.champKey, lastBuild.champ, lastBuild.items, lastBuild.at = b.ChampKey, b.Champ, ids, time.Now()
	lastBuild.Unlock()
	saveLastBuild()
}

// guarda a última build importada (vale mesmo fechando e abrindo o app antes da partida)
var lastBuildPath string

type lastBuildFile struct {
	ChampKey int       `json:"champKey"`
	Champ    string    `json:"champ"`
	Items    []int     `json:"items"`
	At       time.Time `json:"at"`
}

func saveLastBuild() {
	if lastBuildPath == "" {
		return
	}
	lastBuild.Lock()
	f := lastBuildFile{lastBuild.champKey, lastBuild.champ, lastBuild.items, lastBuild.at}
	lastBuild.Unlock()
	if b, err := json.Marshal(f); err == nil {
		_ = os.WriteFile(lastBuildPath, b, 0o644)
	}
}

func loadLastBuild(dir string) {
	lastBuildPath = filepath.Join(dir, "ultima-build.json")
	b, err := os.ReadFile(lastBuildPath)
	if err != nil {
		return
	}
	var f lastBuildFile
	if json.Unmarshal(b, &f) == nil && time.Since(f.At) < 4*time.Hour {
		lastBuild.Lock()
		lastBuild.champKey, lastBuild.champ, lastBuild.items, lastBuild.at = f.ChampKey, f.Champ, f.Items, f.At
		lastBuild.Unlock()
	}
}

func normName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// build importada pro campeão que você está jogando
func buildFor(me *ldPlayer) []int {
	lastBuild.Lock()
	defer lastBuild.Unlock()
	if len(lastBuild.items) == 0 || time.Since(lastBuild.at) > 4*time.Hour {
		return nil
	}
	ok := normName(lastBuild.champ) != "" && (normName(lastBuild.champ) == normName(me.ChampionName) || normName(lastBuild.champ) == normName(champKeyOf(me)))
	if !ok && lastBuild.champKey > 0 {
		if ch := remote.champByID(lastBuild.champKey); ch != nil {
			ok = strings.EqualFold(ch.Alias, champKeyOf(me)) || normName(ch.Name) == normName(me.ChampionName)
		}
	}
	if !ok {
		return nil
	}
	return append([]int(nil), lastBuild.items...)
}

// quanto do item já está pago com as partes que você tem no inventário, e quando a parte mais
// nova dele entrou no inventário (o item que você está montando é o da última compra)
func ownedValue(id int, items map[int]ovItemInfo, inv map[int]int) int {
	v, _ := ownedValueAt(id, items, inv, nil)
	return v
}

// valor das partes que você tem e, delas, as compradas desde "cutoff"
func ownedTrip(id int, items map[int]ovItemInfo, inv map[int]int, at map[int]time.Time, cutoff time.Time) (int, int) {
	v, trip := 0, 0
	var take func(x int)
	take = func(x int) {
		if inv[x] > 0 {
			inv[x]--
			v += items[x].Total
			if !at[x].Before(cutoff) {
				trip += items[x].Total
			}
			return
		}
		for _, f := range items[x].From {
			take(f)
		}
	}
	for _, f := range items[id].From {
		take(f)
	}
	return v, trip
}

func ownedValueAt(id int, items map[int]ovItemInfo, inv map[int]int, at map[int]time.Time) (int, time.Time) {
	v := 0
	var last time.Time
	var take func(x int)
	take = func(x int) {
		if inv[x] > 0 {
			inv[x]--
			v += items[x].Total
			if t := at[x]; t.After(last) {
				last = t
			}
			return
		}
		for _, f := range items[x].From {
			take(f)
		}
	}
	for _, f := range items[id].From {
		take(f)
	}
	return v, last
}

// o item que você está montando: o que usa a peça que você comprou por último (botas também).
// A build importada (arsenal do Ciência LOL) só desempata quando a mesma peça serve pra vários itens.
func calcCore(d *ldAll, items map[int]ovItemInfo, at ...map[int]time.Time) *ovCore {
	var bought map[int]time.Time // quando cada item apareceu no seu inventário
	if len(at) > 0 {
		bought = at[0]
	}
	me := d.me()
	if me == nil || len(items) == 0 {
		return nil
	}
	have := map[int]int{}
	hasBoots := false
	for _, it := range me.Items {
		have[it.ItemID] += max(1, it.Count)
		if inf := items[it.ItemID]; inf.Boots && inf.Total >= 900 {
			hasBoots = true // já tem bota completa
		}
	}
	inv := func() map[int]int {
		m := map[int]int{}
		for k, v := range have {
			m[k] = v
		}
		return m
	}
	// item travado por você
	if pin := getCorePin(); pin > 0 {
		it, ok := items[pin]
		v := ownedValue(pin, items, inv())
		if ok && have[pin] == 0 && v > 0 {
			return &ovCore{ID: pin, Name: it.Name, Remain: max(0, it.Total-v), Gold: int(d.ActivePlayer.CurrentGold), Icon: it.Icon, Pinned: true}
		}
		setCorePin(0) // fechou o item ou vendeu as peças
	}
	// peça mais nova: item do inventário que ainda vira outro (componente)
	latest, latestAt := 0, time.Time{}
	for id := range have {
		inf, ok := items[id]
		if !ok || len(inf.To) == 0 {
			continue
		}
		if t := bought[id]; latest == 0 || t.After(latestAt) || (t.Equal(latestAt) && id < latest) {
			latest, latestAt = id, t
		}
	}
	if latest == 0 {
		return nil // só itens completos, iniciais ou nada: não está montando nada
	}
	known := !latestAt.IsZero() // sem horário (app aberto no meio da partida): qualquer peça vale
	var contains func(t, x int) bool
	contains = func(t, x int) bool {
		for _, f := range items[t].From {
			if f == x || contains(f, x) {
				return true
			}
		}
		return false
	}
	inBuild := map[int]int{}
	build := gameSet()
	if len(build) == 0 {
		build = buildFor(me)
	}
	build = append(build, gameOpgg()...) // depois da sua build, os mais comprados do op.gg
	for i, id := range build {
		if _, ok := inBuild[id]; !ok {
			inBuild[id] = i + 1
		}
	}
	type cand struct{ id, val, trip, order int }
	cutoff := latestAt.Add(-90 * time.Second) // peças desta ida à loja
	var cs []cand
	for id, it := range items {
		if have[id] > 0 || len(it.From) == 0 {
			continue
		}
		tier2Boots := it.Boots && it.Total >= 900 && it.Total <= 1400
		if !(it.Final && !it.Boots && it.Total >= 1500) && !tier2Boots {
			continue
		}
		if tier2Boots && hasBoots {
			continue
		}
		if known && !contains(id, latest) {
			continue
		}
		v, trip := ownedTrip(id, items, inv(), bought, cutoff)
		if v <= 0 {
			continue
		}
		if !known {
			trip = v
		}
		cs = append(cs, cand{id, v, trip, inBuild[id]})
	}
	if len(cs) == 0 {
		return nil
	}
	sort.Slice(cs, func(i, j int) bool {
		a, b := cs[i], cs[j]
		if a.trip != b.trip { // usa mais do que você comprou agora (a Lágrima do começo não conta)
			return a.trip > b.trip
		}
		if a.val != b.val { // usa mais do que você já tem
			return a.val > b.val
		}
		if (a.order > 0) != (b.order > 0) { // empate: o que está na build importada
			return a.order > 0
		}
		if a.order > 0 && a.order != b.order {
			return a.order < b.order
		}
		if items[a.id].Total != items[b.id].Total { // mais perto de fechar
			return items[a.id].Total < items[b.id].Total
		}
		return a.id < b.id
	})
	// as peças servem igual pra mais de um item: você escolhe (clique no painel), nada de chute
	if len(cs) > 1 && cs[0].trip == cs[1].trip && cs[0].val == cs[1].val {
		c := &ovCore{Gold: int(d.ActivePlayer.CurrentGold)}
		for _, x := range cs {
			if x.trip != cs[0].trip || x.val != cs[0].val || len(c.Options) == 4 {
				break
			}
			it := items[x.id]
			c.Options = append(c.Options, ovCoreOpt{x.id, it.Name, it.Icon})
		}
		return c
	}
	pick, val := cs[0].id, cs[0].val
	it := items[pick]
	return &ovCore{ID: pick, Name: it.Name, Remain: max(0, it.Total-val), Gold: int(d.ActivePlayer.CurrentGold), Icon: it.Icon}
}

func (d *ldAll) myTeam() string {
	if me := d.me(); me != nil {
		return me.Team
	}
	return ""
}

// timers de dragão, Arauto e Barão a partir dos eventos da partida
func calcTimers(d *ldAll) ovTimers {
	t := d.GameData.GameTime
	lastDragon, lastBaron, heraldDead, grubs := -1.0, -1.0, false, 0
	lastElder, baronTeam, elderTeam := -1.0, "", ""
	drakes := map[string]int{} // dragões elementais por time (4 = alma: depois só nasce o Ancião)
	soul := false
	for _, e := range d.Events.Events {
		switch e.EventName {
		case "DragonKill":
			lastDragon = e.EventTime
			if strings.EqualFold(e.DragonType, "Elder") {
				lastElder, elderTeam = e.EventTime, d.teamOf(e.KillerName)
			} else if tm := d.teamOf(e.KillerName); tm != "" {
				drakes[tm]++
				soul = soul || drakes[tm] >= 4
			}
		case "BaronKill":
			lastBaron, baronTeam = e.EventTime, d.teamOf(e.KillerName)
		case "HeraldKill":
			heraldDead = true
		case "HordeKill": // cada Acuamina
			grubs++
		}
	}
	next := func(first, respawn, last float64) float64 {
		at := first
		if last >= 0 {
			at = last + respawn
		}
		return math.Max(0, at-t)
	}
	// No covil do Barão, um de cada vez: Acuaminas (8:00 até 14:45, uma vez só), Arauto (15:00 até
	// 19:45) e Barão (20:00, volta 6 min depois). A barrinha mostra só o que vem a seguir ali.
	tm := ovTimers{Dragon: next(5*60, 5*60, lastDragon), Grubs: -1, Herald: -1, Baron: -1, Elder: soul}
	if soul { // com a alma, o Ancião nasce 6 min depois do último dragão
		tm.Dragon = next(0, 6*60, lastDragon)
	}
	// buffs: Mão do Barão dura 3:00 e Aspecto do Dragão (Ancião) 2:30, pra quem estava vivo
	me := d.myTeam()
	if lastBaron >= 0 && t-lastBaron < 180 {
		tm.BaronBuff, tm.BaronUs = 180-(t-lastBaron), baronTeam != "" && baronTeam == me
	}
	if lastElder >= 0 && t-lastElder < 150 {
		tm.ElderBuff, tm.ElderUs = 150-(t-lastElder), elderTeam != "" && elderTeam == me
	}
	switch {
	case grubs < 3 && t < 14*60+45:
		tm.Grubs = next(8*60, 0, -1)
	case !heraldDead && t < 19*60+45:
		tm.Herald = next(15*60, 0, -1)
	default:
		tm.Baron = next(20*60, 6*60, lastBaron)
	}
	return tm
}

func fmtClock(s float64) string {
	n := int(math.Ceil(s))
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}

// avisos que valem enquanto a situação durar (objetivo, números)
func calcAlerts(d *ldAll, cfg ovConfig, tm ovTimers) []ovAlert {
	team := d.myTeam()
	if team == "" || d.GameData.GameTime < 3*60 {
		return nil
	}
	var deadUs, deadThem []float64
	for _, p := range d.AllPlayers {
		if !p.IsDead {
			continue
		}
		if p.Team == team {
			deadUs = append(deadUs, p.RespawnTimer)
		} else {
			deadThem = append(deadThem, p.RespawnTimer)
		}
	}
	var out []ovAlert
	if cfg.Objective {
		long := 0
		minT := 999.0
		for _, r := range deadThem {
			if r >= 12 {
				long++
				minT = math.Min(minT, r)
			}
		}
		if long >= 2 && len(deadUs) < len(deadThem) {
			var obj []string
			if tm.Baron == 0 {
				obj = append(obj, "Barão")
			}
			if tm.Dragon == 0 {
				obj = append(obj, "dragão")
			}
			if tm.Herald == 0 {
				obj = append(obj, "Arauto")
			}
			if tm.Grubs == 0 {
				obj = append(obj, "Acuaminas")
			}
			what := "torre"
			if len(obj) > 0 {
				what = strings.Join(obj, " ou ")
			}
			out = append(out, ovAlert{fmt.Sprintf("%d inimigos mortos por %ds: dá %s", long, int(minT), what), "good"})
		}
	}
	return out
}

// pico do inimigo da rota: nível 6 antes de você, item grande fechado (aviso de 8 s, uma vez cada)
type ovSpike struct {
	seen   map[string]bool
	alerts []timedAlert
	items  map[int]bool // itens que o inimigo da rota já tinha
	init   bool
}

type timedAlert struct {
	ovAlert
	until time.Time
}

func (s *ovSpike) step(d *ldAll, items map[int]ovItemInfo) []ovAlert {
	if s.seen == nil {
		s.seen, s.items = map[string]bool{}, map[int]bool{}
	}
	me := d.me()
	var foe *ldPlayer
	if me != nil && me.Position != "" && me.Position != "NONE" {
		for i := range d.AllPlayers {
			p := &d.AllPlayers[i]
			if p.Team != me.Team && p.Position == me.Position {
				foe = p
			}
		}
	}
	now := time.Now()
	if foe != nil {
		if foe.Level >= 6 && me.Level < 6 && !s.seen["lv6"] {
			s.seen["lv6"] = true
			s.alerts = append(s.alerts, timedAlert{ovAlert{foe.ChampionName + " chegou no 6 antes de você", "bad"}, now.Add(15 * time.Second)})
		}
		if foe.Level >= 6 {
			s.seen["lv6"] = true
		}
		for _, it := range foe.Items {
			info, ok := items[it.ItemID]
			if !ok || !info.Final || info.Boots || info.Total < 2500 {
				continue
			}
			if !s.items[it.ItemID] {
				s.items[it.ItemID] = true
				if s.init { // na primeira leitura (app aberto no meio da partida) não avisa o que ele já tinha
					s.alerts = append(s.alerts, timedAlert{ovAlert{foe.ChampionName + " fechou " + info.Name, "bad"}, now.Add(15 * time.Second)})
				}
			}
		}
		s.init = true
	}
	var out []ovAlert
	keep := s.alerts[:0]
	for _, a := range s.alerts {
		if now.Before(a.until) {
			keep = append(keep, a)
			out = append(out, a.ovAlert)
		}
	}
	s.alerts = keep
	return out
}

// ---- desenho ----

var (
	itemIconMu sync.Mutex
	itemIcons  = map[string]image.Image{}
	itemIconOn = map[string]bool{}
)

// ícone do item (vem do cliente do LoL; busca uma vez)
func itemIcon(path string) image.Image {
	if path == "" {
		return nil
	}
	itemIconMu.Lock()
	img, busy := itemIcons[path], itemIconOn[path]
	if img == nil && !busy {
		itemIconOn[path] = true
		go func() {
			c, err := lcuConnect()
			if err != nil {
				return
			}
			c.cl.Timeout = 8 * time.Second
			defer c.cl.CloseIdleConnections()
			if b, err := c.getRaw(path); err == nil {
				if im, err := decodeImage(b); err == nil {
					itemIconMu.Lock()
					itemIcons[path] = im
					itemIconMu.Unlock()
				}
			}
		}()
	}
	itemIconMu.Unlock()
	return img
}

func decodeImage(b []byte) (image.Image, error) {
	if im, err := png.Decode(bytes.NewReader(b)); err == nil {
		return im, nil
	}
	return jpeg.Decode(bytes.NewReader(b))
}

func coreLine(cr *ovCore) (string, color.NRGBA) {
	if cr.Gold >= cr.Remain {
		return "Dá pra fechar agora!", ovGreen
	}
	return fmt.Sprintf("Faltam %s de ouro", fmtThousands(cr.Remain-cr.Gold)), ovTitle
}

func fmtThousands(n int) string {
	s := strconv.Itoa(n)
	if n >= 1000 {
		s = s[:len(s)-3] + "." + s[len(s)-3:]
	}
	return s
}

func (c *ovCanvas) drawCore(f ovFrame) {
	cr := f.Core
	if cr.ID == 0 && len(cr.Options) > 0 {
		c.drawCoreChoice(f)
		return
	}
	w, head, pad := c.px(236), c.px(26), c.px(10)
	isz := c.px(38)
	h := head + pad + isz + pad
	x, y := c.place(f, "core", f.W-w-c.px(16), int(0.30*float64(f.H)), w, h)
	c.panel(x, y, w, h, head)
	c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+head), "drag:core"})
	c.text(x+pad, y+c.px(17.5), "Fechando item", 12, ovGold, true)
	bs := c.px(16)
	c.button(x+w-pad-bs+c.px(4), y+(head-bs)/2, bs, "–", "min:core")
	iy := y + head + pad
	c.icon(itemIcon(cr.Icon), x+pad, iy, isz, color.NRGBA{120, 90, 40, 220})
	tx := x + pad + isz + c.px(10)
	c.text(tx, iy+c.px(15), c.fit(cr.Name, 12.5, true, x+w-pad-tx-c.px(18)), 12.5, ovTitle, true)
	line, col := coreLine(cr)
	c.text(tx, iy+c.px(33), line, 11.5, col, true)
	if cr.Pinned { // trocar: solta o item escolhido
		c.button(x+w-pad-bs+c.px(4), iy+c.px(3), bs, "×", "unpin:core")
	} else if cr.ID > 0 { // clicar no item fixa ele (não some mais até fechar ou vender as peças)
		c.hits = append(c.hits, ovHit{image.Rect(x, y+head, x+w, y+h), "pin:" + strconv.Itoa(cr.ID)})
		c.button(x+w-pad-bs+c.px(4), iy+c.px(3), bs, "+", "pin:"+strconv.Itoa(cr.ID))
	}
}

// as peças servem pra vários itens: mostra os ícones pra você clicar no que está montando
func (c *ovCanvas) drawCoreChoice(f ovFrame) {
	cr := f.Core
	n := len(cr.Options)
	isz, gap, pad, head := c.px(40), c.px(8), c.px(10), c.px(26)
	w := max(c.px(236), 2*pad+n*isz+(n-1)*gap)
	h := head + pad + isz + c.px(20) + pad
	x, y := c.place(f, "core", f.W-w-c.px(16), int(0.30*float64(f.H)), w, h)
	c.panel(x, y, w, h, head)
	c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+head), "drag:core"})
	c.text(x+pad, y+c.px(17.5), "Qual item você está fechando?", 12, ovGold, true)
	bs := c.px(16)
	c.button(x+w-pad-bs+c.px(4), y+(head-bs)/2, bs, "–", "min:core")
	ix := x + (w-(n*isz+(n-1)*gap))/2
	iy := y + head + pad
	for _, o := range cr.Options {
		c.icon(itemIcon(o.Icon), ix, iy, isz, color.NRGBA{200, 170, 110, 230})
		c.hits = append(c.hits, ovHit{image.Rect(ix, iy, ix+isz, iy+isz), "pin:" + strconv.Itoa(o.ID)})
		ix += isz + gap
	}
	c.textCenter(x+w/2, iy+isz+c.px(15), "clique no item", 10.5, ovDim, false)
}

func (c *ovCanvas) drawTimers(f ovFrame) {
	tm := f.Timers
	type row struct {
		name string
		t    float64
		col  color.NRGBA
	}
	var rows []row
	if tm.Dragon >= 0 {
		nm := "Dragão"
		if tm.Elder {
			nm = "Ancião"
		}
		rows = append(rows, row{nm, tm.Dragon, color.NRGBA{235, 140, 80, 255}})
	}
	if tm.Grubs >= 0 {
		rows = append(rows, row{"Acuaminas", tm.Grubs, color.NRGBA{170, 120, 220, 255}})
	}
	if tm.Herald >= 0 {
		rows = append(rows, row{"Arauto", tm.Herald, color.NRGBA{150, 120, 230, 255}})
	}
	if tm.Baron >= 0 {
		rows = append(rows, row{"Barão", tm.Baron, color.NRGBA{190, 110, 230, 255}})
	}
	if len(rows) == 0 {
		return
	}
	pad, gap := c.px(10), c.px(14)
	h := c.px(28)
	w := pad
	for _, r := range rows {
		w += c.textW(r.name, 11.5, true) + c.px(6) + c.textW("00:00", 12, true) + gap
	}
	w += c.px(22) - gap + pad
	x, y := c.place(f, "timers", f.W/2-w/2, c.px(8), w, h)
	c.box(x, y, w, h, 6*c.s, math.Max(1, c.s), color.NRGBA{4, 12, 22, 214}, color.NRGBA{120, 90, 40, 190})
	c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w-c.px(24), y+h), "drag:timers"})
	xx := x + pad
	for _, r := range rows {
		c.text(xx, y+h/2+c.px(4), r.name, 11.5, r.col, true)
		xx += c.textW(r.name, 11.5, true) + c.px(6)
		v, col := "vivo", ovGreen
		if r.t > 0 {
			v, col = fmtClock(r.t), ovTitle
		}
		c.text(xx, y+h/2+c.px(4), v, 12, col, true)
		xx += c.textW("00:00", 12, true) + gap
	}
	bs := c.px(16)
	c.button(x+w-pad-bs+c.px(4), y+(h-bs)/2, bs, "–", "min:timers")
}

func (c *ovCanvas) drawDeath(f ovFrame) {
	w, head, pad := c.px(250), c.px(26), c.px(10)
	h := head + pad + c.px(26)
	if f.DeathCore != nil {
		h += c.px(50)
	}
	h += pad
	x, y := c.place(f, "death", f.W-w-c.px(16), int(0.62*float64(f.H))-h, w, h)
	c.panel(x, y, w, h, head)
	c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+head), "drag:death"})
	c.text(x+pad, y+c.px(17.5), "Enquanto você renasce", 12, ovGold, true)
	bs := c.px(16)
	c.button(x+w-pad-bs+c.px(4), y+(head-bs)/2, bs, "–", "min:death")
	yy := y + head + pad
	c.text(x+pad, yy+c.px(17), "Renasce em", 12, ovBody, false)
	c.textRight(x+w-pad, yy+c.px(18), fmt.Sprintf("%ds", int(math.Ceil(f.Respawn))), 17, ovTitle, true)
	yy += c.px(26)
	if cr := f.DeathCore; cr != nil {
		line := color.NRGBA{120, 90, 40, 110}
		c.box(x+pad, yy+c.px(4), w-2*pad, int(math.Max(1, c.s)), 0, 0, line, line)
		isz := c.px(34)
		iy := yy + c.px(12)
		c.icon(itemIcon(cr.Icon), x+pad, iy, isz, color.NRGBA{120, 90, 40, 220})
		tx := x + pad + isz + c.px(10)
		c.text(tx, iy+c.px(13), c.fit(cr.Name, 12, true, x+w-pad-tx), 12, ovTitle, true)
		t, col := coreLine(cr)
		c.text(tx, iy+c.px(30), t, 11.5, col, true)
	}
}

func (c *ovCanvas) drawAlerts(f ovFrame) {
	if len(f.Alerts) == 0 {
		return
	}
	pad, lh := c.px(12), c.px(30)
	w := c.px(120)
	for _, a := range f.Alerts {
		w = max(w, c.textW(a.Text, 13, true)+2*pad+c.px(10))
	}
	h := lh*len(f.Alerts) + c.px(4)*(len(f.Alerts)-1)
	x, y := c.place(f, "alerts", f.W/2-w/2, c.px(46), w, h) // embaixo dos timers, longe dos anúncios do jogo
	c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+h), "drag:alerts"})
	yy := y
	for _, a := range f.Alerts {
		edge := color.NRGBA{200, 170, 110, 220}
		switch a.Kind {
		case "good":
			edge = color.NRGBA{70, 190, 110, 240}
		case "bad":
			edge = color.NRGBA{235, 90, 90, 240}
		}
		c.box(x, yy, w, lh, 6*c.s, math.Max(1.5, 2*c.s), color.NRGBA{6, 12, 20, 228}, edge)
		c.box(x, yy, c.px(5), lh, 3*c.s, 0, edge, edge)
		c.text(x+pad+c.px(4), yy+lh/2+c.px(5), a.Text, 13, ovTitle, true)
		yy += lh + c.px(4)
	}
}

// conjunto de itens que o Ciência LOL pôs no LoL pra este campeão (o que aparece no arsenal):
// é a build que você está seguindo, mesmo que o app tenha sido reaberto
func ciencialolSetItems(c *lcuConn, champID int) []int {
	var me struct {
		SummonerID int64 `json:"summonerId"`
	}
	if _, err := c.do("GET", "/lol-summoner/v1/current-summoner", nil, &me); err != nil || me.SummonerID == 0 {
		return nil
	}
	var all struct {
		ItemSets []struct {
			UID    string `json:"uid"`
			Blocks []struct {
				Type  string `json:"type"`
				Items []struct {
					ID string `json:"id"`
				} `json:"items"`
			} `json:"blocks"`
		} `json:"itemSets"`
	}
	if _, err := c.do("GET", "/lol-item-sets/v1/item-sets/"+strconv.FormatInt(me.SummonerID, 10)+"/sets", nil, &all); err != nil {
		return nil
	}
	uid := "ciencialol-" + strconv.Itoa(champID)
	var ids []int
	seen := map[int]bool{}
	for _, set := range all.ItemSets {
		if set.UID != uid {
			continue
		}
		for _, bl := range set.Blocks {
			for _, it := range bl.Items {
				if id, err := strconv.Atoi(it.ID); err == nil && id > 0 && !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}
		}
	}
	return ids
}

func coreKey(c *ovCore) string {
	if c == nil {
		return "nenhum"
	}
	if c.ID == 0 {
		var n []string
		for _, o := range c.Options {
			n = append(n, o.Name)
		}
		return "escolha entre " + strings.Join(n, ", ")
	}
	return fmt.Sprintf("%s (%d)", c.Name, c.ID)
}

// avisos do inimigo da rota (15 s), ao lado, logo abaixo do "Fechando item"
// cards dos buffs ativos (Barão em roxo, Ancião no fogo azul-esverdeado), do lado direito
func (c *ovCanvas) drawBuffs(f ovFrame) {
	tm := f.Timers
	type card struct {
		title, sub         string
		left, total        float64
		us                 bool
		bg, edge, head, hi color.NRGBA // fundo, borda/barra, faixa do título, texto claro
		lo                 color.NRGBA // texto secundário
	}
	var cs []card
	if tm.BaronBuff > 0 {
		sub := ""
		if tm.Baron > 0 {
			sub = "Próximo Barão em " + fmtClock(tm.Baron)
		}
		cs = append(cs, card{"Buff do Barão", sub, tm.BaronBuff, 180, tm.BaronUs,
			color.NRGBA{26, 16, 48, 228}, color.NRGBA{127, 119, 221, 255}, color.NRGBA{38, 33, 92, 255}, color.NRGBA{238, 237, 254, 255}, color.NRGBA{175, 169, 236, 255}})
	}
	if tm.ElderBuff > 0 {
		cs = append(cs, card{"Buff do Ancião", "Execução abaixo de 20% de vida", tm.ElderBuff, 150, tm.ElderUs,
			color.NRGBA{10, 28, 29, 228}, color.NRGBA{93, 202, 165, 255}, color.NRGBA{4, 52, 44, 255}, color.NRGBA{225, 245, 238, 255}, color.NRGBA{93, 202, 165, 255}})
	}
	if len(cs) == 0 {
		return
	}
	pad, head, gap := c.px(12), c.px(28), c.px(8)
	ch := head + c.px(72)
	w := c.px(250)
	h := len(cs)*ch + (len(cs)-1)*gap
	dx, dy := f.W-w-c.px(16), int(0.30*float64(f.H))
	for _, n := range []string{"core", "foe"} { // embaixo do Fechando item e do aviso do inimigo
		if r, ok := c.panels[n]; ok && r.Max.Y+c.px(6) > dy {
			dx, dy = r.Max.X-w, r.Max.Y+c.px(6)
		}
	}
	x, y := c.place(f, "buffs", dx, dy, w, h)
	for i, b := range cs {
		cy := y + i*(ch+gap)
		bw := math.Max(1, c.s)
		c.box(x, cy, w, ch, 8*c.s, bw, b.bg, b.edge)
		in := int(bw)
		c.box(x+in, cy+in, w-2*in, head-in, 7*c.s, 0, b.head, b.head)
		c.box(x+in, cy+head, w-2*in, in, 0, 0, b.edge, b.edge)
		c.hits = append(c.hits, ovHit{image.Rect(x, cy, x+w, cy+head), "drag:buffs"})
		c.text(x+pad, cy+c.px(19), b.title, 12.5, b.hi, true)
		tag, tbg, tfg := "Inimigo", color.NRGBA{80, 19, 19, 255}, color.NRGBA{247, 193, 193, 255}
		if b.us {
			tag, tbg, tfg = "Seu time", color.NRGBA{23, 52, 4, 255}, color.NRGBA{192, 221, 151, 255}
		}
		tw := c.textW(tag, 10.5, true) + c.px(14)
		c.box(x+w-pad-tw, cy+c.px(6), tw, c.px(17), 5*c.s, 0, tbg, tbg)
		c.text(x+w-pad-tw+c.px(7), cy+c.px(18.5), tag, 10.5, tfg, true)
		ty := cy + head + c.px(32)
		nx := x + pad + c.text(x+pad, ty, fmtClock(b.left), 26, b.hi, true)
		c.text(nx+c.px(8), ty, "de "+fmtClock(b.total), 11.5, b.lo, true)
		by := ty + c.px(9)
		bwid := w - 2*pad
		c.box(x+pad, by, bwid, c.px(6), 3*c.s, 0, b.head, b.head)
		if fw := int(float64(bwid) * math.Min(1, b.left/b.total)); fw > c.px(6) {
			c.box(x+pad, by, fw, c.px(6), 3*c.s, 0, b.edge, b.edge)
		}
		if b.sub != "" {
			c.text(x+pad, by+c.px(22), b.sub, 11, b.lo, true)
		}
	}
}

func (c *ovCanvas) drawFoe(f ovFrame) {
	if len(f.Foe) == 0 {
		return
	}
	pad, lh, head := c.px(10), c.px(24), c.px(24)
	w := c.px(236)
	h := head + c.px(6) + lh*len(f.Foe) + c.px(6)
	dx, dy := f.W-w-c.px(16), int(0.30*float64(f.H))
	if r, ok := c.panels["core"]; ok { // embaixo do painel do item, com a mesma largura
		w = max(w, r.Dx())
		dx, dy = r.Max.X-w, r.Max.Y+c.px(6)
	}
	x, y := c.place(f, "foe", dx, dy, w, h)
	c.panel(x, y, w, h, head)
	c.hits = append(c.hits, ovHit{image.Rect(x, y, x+w, y+head), "drag:foe"})
	c.text(x+pad, y+c.px(16.5), "Inimigo da rota", 11.5, color.NRGBA{235, 110, 110, 255}, true)
	yy := y + head + c.px(6)
	for _, a := range f.Foe {
		c.box(x+pad, yy+c.px(4), c.px(3), lh-c.px(8), 1.5*c.s, 0, color.NRGBA{235, 90, 90, 230}, color.NRGBA{})
		c.text(x+pad+c.px(9), yy+lh/2+c.px(4), c.fit(a.Text, 12, true, w-2*pad-c.px(9)), 12, ovTitle, true)
		yy += lh
	}
}
