package main

// Análise da partida (como a da Blitz): os 10 jogadores com elo, PDL, temporada, últimas partidas,
// KDA, desempenho com o campeão, quem joga junto (duo/trio) e selos.
//   - seleção de campeões: o seu time (a Riot esconde o inimigo até a partida carregar);
//   - carregamento: entra o time inimigo.
// Tudo vem do cliente do LoL. As estatísticas de cada jogador ficam guardadas por um tempo, então
// quem já foi buscado na seleção aparece na hora no carregamento.

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

const scoutGames = 10 // partidas do histórico consultadas por jogador

type ovPlayer struct {
	Puuid   string `json:"-"`
	Name    string `json:"name"`
	Level   int    `json:"level"`
	Team    int    `json:"team"` // 100 azul / 200 vermelho (0 na seleção)
	Ally    bool   `json:"ally"`
	Me      bool   `json:"me"`
	ChampID int    `json:"champId"`
	Champ   string `json:"champ"`
	Pos     string `json:"pos"`

	Rank      string    `json:"rank"` // "Ouro II", "Sem elo"
	LP        int       `json:"lp"`
	Flex      bool      `json:"flex"`
	SeasonWR  int       `json:"seasonWR"` // -1 sem dados
	SeasonN   int       `json:"seasonN"`
	RecentN   int       `json:"recentN"`
	RecentW   int       `json:"recentW"`
	KDA       string    `json:"kda"` // "6,1/4,2/8,0"
	KDARatio  float64   `json:"kdaRatio"`
	ChampN    int       `json:"champN"`
	ChampW    int       `json:"champW"`
	ChampKDA  float64   `json:"champKda"`
	Streak    int       `json:"streak"` // >0 vitórias seguidas, <0 derrotas
	Group     int       `json:"group"`  // 0 sozinho; 1, 2... grupos de quem joga junto
	GroupSize int       `json:"groupSize"`
	Ready     bool      `json:"ready"`
	RankReady bool      `json:"rankReady"`
	Badges    []ovBadge `json:"badges"`

	hist    []lcuGameStats
	fetched time.Time
	icon    image.Image // ícone do campeão (do próprio cliente do LoL)
	tile    image.Image // arte do campeão (recorte quadrado da splash)

	Skin, Spell1, Spell2 int            `json:"-"`
	Rune, RuneSub        int            `json:"-"`
	art                  image.Image    // arte vertical da skin (tela de carregamento)
	spells               [2]image.Image // feitiços
	runes                [2]image.Image // runa principal e caminho secundário
}

type ovBadge struct {
	Text string `json:"text"`
	Kind string `json:"kind"` // group1..4, good, bad, info
}

var tierPT = map[string]string{"IRON": "Ferro", "BRONZE": "Bronze", "SILVER": "Prata", "GOLD": "Ouro", "PLATINUM": "Platina",
	"EMERALD": "Esmeralda", "DIAMOND": "Diamante", "MASTER": "Mestre", "GRANDMASTER": "Grão-Mestre", "CHALLENGER": "Desafiante"}

func rankName(tier, div string) string {
	t, ok := tierPT[strings.ToUpper(tier)]
	if !ok {
		return "Sem elo"
	}
	switch strings.ToUpper(tier) {
	case "MASTER", "GRANDMASTER", "CHALLENGER":
		return t
	}
	if div == "" || div == "NA" {
		return t
	}
	return t + " " + div
}

var posPT = map[string]string{"top": "Topo", "jungle": "Selva", "middle": "Meio", "mid": "Meio", "bottom": "Atirador", "utility": "Suporte",
	"TOP": "Topo", "JUNGLE": "Selva", "MIDDLE": "Meio", "BOTTOM": "Atirador", "UTILITY": "Suporte"}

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

// elo, PDL e partidas da temporada (solo/duo; se não tiver, flex)
func lcuRankFull(c *lcuConn, puuid string) (rank string, lp int, flex bool, wr, n int) {
	var r struct {
		QueueMap map[string]struct {
			Tier     string `json:"tier"`
			Division string `json:"division"`
			LP       int    `json:"leaguePoints"`
			Wins     int    `json:"wins"`
			Losses   int    `json:"losses"`
		} `json:"queueMap"`
	}
	if _, err := c.do("GET", "/lol-ranked/v1/ranked-stats/"+puuid, nil, &r); err != nil {
		return "", 0, false, -1, 0
	}
	q, ok := r.QueueMap["RANKED_SOLO_5x5"]
	if !ok || q.Tier == "" || strings.EqualFold(q.Tier, "NONE") {
		if f, ok := r.QueueMap["RANKED_FLEX_SR"]; ok && f.Tier != "" && !strings.EqualFold(f.Tier, "NONE") {
			q, flex = f, true
		}
	}
	wr = -1
	if q.Wins+q.Losses > 0 {
		wr = int(math.Round(float64(q.Wins) * 100 / float64(q.Wins+q.Losses)))
	}
	return rankName(q.Tier, q.Division), q.LP, flex, wr, q.Wins + q.Losses
}

// ---- estatísticas derivadas do histórico ----

func (p *ovPlayer) derive() {
	var games []lcuGameStats
	for _, g := range p.hist {
		if g.Duration >= 300 && len(games) < scoutGames { // sem partidas refeitas
			games = append(games, g)
		}
	}
	p.RecentN, p.RecentW, p.ChampN, p.ChampW, p.Streak = len(games), 0, 0, 0, 0
	var k, d, a, ck, cd, ca float64
	for _, g := range games {
		if g.Win {
			p.RecentW++
		}
		k, d, a = k+float64(g.K), d+float64(g.D), a+float64(g.A)
		if p.ChampID != 0 && g.Champ == p.ChampID {
			p.ChampN++
			if g.Win {
				p.ChampW++
			}
			ck, cd, ca = ck+float64(g.K), cd+float64(g.D), ca+float64(g.A)
		}
	}
	p.KDA, p.KDARatio, p.ChampKDA = "", 0, 0
	if n := float64(len(games)); n > 0 {
		p.KDA = fmtDec(k/n, 1) + "/" + fmtDec(d/n, 1) + "/" + fmtDec(a/n, 1)
		p.KDARatio = (k + a) / math.Max(1, d)
		w := games[0].Win
		for _, g := range games {
			if g.Win != w {
				break
			}
			if w {
				p.Streak++
			} else {
				p.Streak--
			}
		}
	}
	if p.ChampN > 0 {
		p.ChampKDA = (ck + ca) / math.Max(1, cd)
	}
}

var groupNames = map[int]string{2: "Duo", 3: "Trio"}

func (p *ovPlayer) makeBadges() {
	p.Badges = nil
	if p.Group > 0 && p.GroupSize >= 2 {
		t, ok := groupNames[p.GroupSize]
		if !ok {
			t = fmt.Sprintf("Grupo de %d", p.GroupSize)
		}
		p.Badges = append(p.Badges, ovBadge{t, fmt.Sprintf("group%d", (p.Group-1)%4+1)})
	}
	if !p.Ready {
		return
	}
	switch {
	case p.Streak <= -3:
		p.Badges = append(p.Badges, ovBadge{fmt.Sprintf("%d derrotas seguidas", -p.Streak), "bad"})
	case p.Streak >= 3:
		p.Badges = append(p.Badges, ovBadge{fmt.Sprintf("%d vitórias seguidas", p.Streak), "good"})
	}
	if p.ChampID != 0 && p.RecentN >= 8 {
		if p.ChampN*100 >= p.RecentN*40 {
			p.Badges = append(p.Badges, ovBadge{"Main", "good"})
		} else if p.ChampN == 0 {
			p.Badges = append(p.Badges, ovBadge{"Testando", "info"})
		}
	}
	if p.Level > 0 && p.Level < 40 {
		p.Badges = append(p.Badges, ovBadge{"Conta nova", "info"})
	}
}

// grupos: o seu lobby e, nos dois times, quem aparece junto em 2+ partidas recentes
func assignGroups(list []*ovPlayer, party map[string]bool) {
	n := len(list)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int) { parent[find(a)] = find(b) }
	ids := make([]map[int64]bool, n)
	for i, p := range list {
		ids[i] = map[int64]bool{}
		for _, g := range p.hist {
			ids[i][g.GameID] = true
		}
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if list[i].Ally != list[j].Ally {
				continue
			}
			if list[i].Ally && party[list[i].Puuid] && party[list[j].Puuid] {
				union(i, j)
				continue
			}
			common := 0
			for id := range ids[i] {
				if ids[j][id] {
					common++
				}
			}
			if common >= 2 {
				union(i, j)
			}
		}
	}
	size := map[int]int{}
	for i := range list {
		size[find(i)]++
	}
	gid := map[int]int{}
	next := 1
	for i, p := range list {
		r := find(i)
		p.Group, p.GroupSize = 0, 0
		if size[r] < 2 {
			continue
		}
		if _, ok := gid[r]; !ok {
			gid[r] = next
			next++
		}
		p.Group, p.GroupSize = gid[r], size[r]
	}
}

// ---- busca ----

type ovScout struct {
	mu       sync.Mutex
	stepAt   time.Time
	conn     *lcuConn
	cache    map[string]*ovPlayer // estatísticas por puuid
	fetching map[string]bool
	list     []*ovPlayer // partida atual (aliados primeiro)
	party    map[string]bool
	phase    string
	partyAt  time.Time
	names    map[int]string
	aliases  map[int]string
	icons    map[int]image.Image
	tiles    map[int]image.Image
	iconGet  map[int]bool
}

var scout = &ovScout{cache: map[string]*ovPlayer{}, fetching: map[string]bool{}, party: map[string]bool{},
	icons: map[int]image.Image{}, tiles: map[int]image.Image{}, iconGet: map[int]bool{}}

// arquivo do cliente do LoL (imagens etc.), sem interpretar como JSON
func (c *lcuConn) getRaw(path string) ([]byte, error) {
	req, _ := http.NewRequest("GET", c.base+path, nil)
	req.SetBasicAuth("riot", c.pass)
	resp, err := c.cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("LoL respondeu %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 2<<20))
}

func (s *ovScout) ensureIcons(c *lcuConn, list []*ovPlayer) {
	var ids []int
	for _, p := range list {
		ids = append(ids, p.ChampID)
	}
	s.ensureIconIDs(c, ids)
}

func (s *ovScout) iconOf(id int) image.Image {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.icons[id]
}

func (s *ovScout) ensureIconIDs(c *lcuConn, ids []int) {
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		s.mu.Lock()
		need := s.icons[id] == nil && !s.iconGet[id]
		if need {
			s.iconGet[id] = true
		}
		s.mu.Unlock()
		if !need {
			continue
		}
		go func(id int) {
			b, err := c.getRaw(fmt.Sprintf("/lol-game-data/assets/v1/champion-icons/%d.png", id))
			var img, tile image.Image
			if err == nil {
				img, err = png.Decode(bytes.NewReader(b))
			}
			if tb, terr := c.getRaw(fmt.Sprintf("/lol-game-data/assets/v1/champion-tiles/%d/%d000.jpg", id, id)); terr == nil {
				tile, _ = jpeg.Decode(bytes.NewReader(tb))
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if err != nil && tile == nil {
				delete(s.iconGet, id) // tenta de novo depois
				return
			}
			if img != nil {
				s.icons[id] = img
			}
			if tile != nil {
				s.tiles[id] = tile
			}
		}(id)
	}
}

func (s *ovScout) lcu() (*lcuConn, error) {
	s.mu.Lock()
	c := s.conn
	s.mu.Unlock()
	if c != nil {
		return c, nil
	}
	c, err := lcuConnect()
	if err != nil {
		return nil, err
	}
	c.cl.Timeout = 10 * time.Second
	s.mu.Lock()
	s.conn = c
	s.mu.Unlock()
	return c, nil
}

func (s *ovScout) dropConn() {
	s.mu.Lock()
	s.conn = nil
	s.mu.Unlock()
}

func (s *ovScout) loadNames(c *lcuConn) {
	s.mu.Lock()
	have := s.names != nil
	s.mu.Unlock()
	if have || c == nil {
		return
	}
	names, aliases := map[int]string{}, map[int]string{}
	var cs []rmChamp
	if _, err := c.do("GET", "/lol-game-data/assets/v1/champion-summary.json", nil, &cs); err == nil {
		for _, ch := range cs {
			names[ch.ID] = ch.Name
			aliases[ch.ID] = ch.Alias
		}
	}
	s.mu.Lock()
	if len(names) > 0 {
		s.names, s.aliases = names, aliases
	}
	s.mu.Unlock()
}

func (s *ovScout) champName(c *lcuConn, id int) string {
	s.loadNames(c)
	s.mu.Lock()
	n, ok := s.names[id]
	s.mu.Unlock()
	if ok {
		return n
	}
	if id == 0 {
		return ""
	}
	return remote.champName(id)
}

// apelido interno do campeão ("MissFortune"), que o op.gg usa
func (s *ovScout) aliasOf(c *lcuConn, id int) string {
	s.loadNames(c)
	s.mu.Lock()
	a := s.aliases[id]
	s.mu.Unlock()
	if a != "" {
		return a
	}
	if ch := remote.champByID(id); ch != nil {
		return ch.Alias
	}
	return ""
}

type ovSeat struct {
	Skin, Spell1, Spell2 int
	Puuid                string
	ChampID              int
	Team                 int
	Ally                 bool
	Me                   bool
	Pos                  string
	Name                 string
}

// um passo, chamado pelo laço do overlay: atualiza quem está na partida e busca quem falta
func (s *ovScout) step(phase string) {
	s.mu.Lock()
	prev := s.phase
	// o laço do overlay roda rápido na tela de carregamento; a lista de jogadores não precisa
	// ser refeita a cada volta (cada vez são várias consultas ao cliente)
	if prev == phase && len(s.list) > 0 && time.Since(s.stepAt) < 900*time.Millisecond {
		s.mu.Unlock()
		return
	}
	s.stepAt = time.Now()
	s.phase = phase
	s.mu.Unlock()
	switch phase {
	case "Lobby", "Matchmaking", "ReadyCheck", "ChampSelect":
	case "InProgress", "GameStart", "Reconnect":
	default:
		if prev != phase {
			s.mu.Lock()
			s.list = nil
			s.mu.Unlock()
		}
		return
	}
	c, err := s.lcu()
	if err != nil {
		return
	}
	var me struct {
		Puuid string `json:"puuid"`
	}
	if _, err := c.do("GET", "/lol-summoner/v1/current-summoner", nil, &me); err != nil {
		s.dropConn()
		return
	}
	if phase == "Lobby" || phase == "Matchmaking" || phase == "ReadyCheck" || (phase == "ChampSelect" && time.Since(s.partyAt) > 10*time.Second) {
		s.refreshParty(c)
	}
	var seats []ovSeat
	switch phase {
	case "ChampSelect":
		seats = champSelectSeats(c, me.Puuid)
	case "InProgress", "GameStart", "Reconnect":
		seats, _ = gameSeats(c, me.Puuid)
	}
	if len(seats) == 0 {
		return
	}
	s.mu.Lock()
	var list []*ovPlayer
	var need []string
	for _, st := range seats {
		p := &ovPlayer{SeasonWR: -1}
		if st.Puuid != "" {
			if cp, ok := s.cache[st.Puuid]; ok && (s.fetching[st.Puuid] || (cp.Ready && time.Since(cp.fetched) < 30*time.Minute)) {
				cc := *cp
				p = &cc
			} else if !s.fetching[st.Puuid] {
				s.fetching[st.Puuid] = true
				need = append(need, st.Puuid)
			}
		}
		p.Puuid, p.ChampID, p.Team, p.Ally, p.Me = st.Puuid, st.ChampID, st.Team, st.Ally, st.Me
		p.Skin, p.Spell1, p.Spell2 = st.Skin, st.Spell1, st.Spell2
		if st.Pos != "" {
			p.Pos = st.Pos
		}
		if p.Name == "" {
			p.Name = st.Name
		}
		list = append(list, p)
	}
	s.list = list
	s.mu.Unlock()
	if len(need) > 0 { // estatísticas primeiro: é o que mais demora
		go s.fetchAll(c, need)
	}
	for _, l := range list {
		l.Champ = s.champName(c, l.ChampID)
	}
	// arte da skin, feitiços e runas da tela de carregamento: já vão sendo buscados na seleção
	// (do seu time), pra estarem prontos quando o carregamento abrir
	looks.loadLists(c)
	if phase == "ChampSelect" {
		if prev != phase {
			looks.reset()
		}
	} else {
		looks.loadMine(c)
	}
	for _, l := range list {
		looks.ensureArt(c, l.ChampID, l.Skin)
		looks.ensureSpell(c, l.Spell1)
		looks.ensureSpell(c, l.Spell2)
		r := looks.runesOf(l.Name, l.Champ)
		looks.ensurePerk(c, r[0])
		looks.ensurePerk(c, r[1])
	}
	if l := looks.mineRunes(); l[0] != 0 {
		looks.ensurePerk(c, l[0])
		looks.ensurePerk(c, l[1])
	}
	s.ensureIcons(c, list)
}

func (s *ovScout) refreshParty(c *lcuConn) {
	var lob struct {
		Members []struct {
			Puuid string `json:"puuid"`
		} `json:"members"`
	}
	s.mu.Lock()
	s.partyAt = time.Now()
	s.mu.Unlock()
	if _, err := c.do("GET", "/lol-lobby/v2/lobby", nil, &lob); err != nil {
		return
	}
	party := map[string]bool{}
	for _, m := range lob.Members {
		if m.Puuid != "" {
			party[m.Puuid] = true
		}
	}
	if len(party) > 0 {
		s.mu.Lock()
		s.party = party
		s.mu.Unlock()
	}
}

func champSelectSeats(c *lcuConn, mePuuid string) []ovSeat {
	type cell struct {
		Puuid              string `json:"puuid"`
		ChampionID         int    `json:"championId"`
		ChampionPickIntent int    `json:"championPickIntent"`
		AssignedPosition   string `json:"assignedPosition"`
		GameName           string `json:"gameName"`
		SelectedSkinID     int    `json:"selectedSkinId"`
		Spell1ID           int    `json:"spell1Id"`
		Spell2ID           int    `json:"spell2Id"`
	}
	var cs struct {
		MyTeam    []cell `json:"myTeam"`
		TheirTeam []cell `json:"theirTeam"`
	}
	if _, err := c.do("GET", "/lol-champ-select/v1/session", nil, &cs); err != nil {
		return nil
	}
	var out []ovSeat
	add := func(list []cell, ally bool) {
		for _, x := range list {
			ch := x.ChampionID
			if ch == 0 {
				ch = x.ChampionPickIntent
			}
			if !ally && x.Puuid == "" && ch == 0 {
				continue // inimigo escondido
			}
			st := ovSeat{Puuid: x.Puuid, ChampID: ch, Ally: ally, Me: x.Puuid != "" && x.Puuid == mePuuid,
				Pos: posPT[x.AssignedPosition], Name: x.GameName}
			if x.ChampionID != 0 { // campeão travado: já dá pra buscar a arte da skin e os feitiços
				if k := x.SelectedSkinID - x.ChampionID*1000; k > 0 && k < 1000 {
					st.Skin = k
				}
				st.Spell1, st.Spell2 = x.Spell1ID, x.Spell2ID
			}
			out = append(out, st)
		}
	}
	add(cs.MyTeam, true)
	add(cs.TheirTeam, false)
	return out
}

var lastSideNote int

func gameSeats(c *lcuConn, mePuuid string) ([]ovSeat, error) {
	var ss struct {
		GameData struct {
			TeamOne []map[string]any `json:"teamOne"`
			TeamTwo []map[string]any `json:"teamTwo"`
			Picks   []struct {
				ChampionID int    `json:"championId"`
				Skin       int    `json:"selectedSkinIndex"`
				Spell1     int    `json:"spell1Id"`
				Spell2     int    `json:"spell2Id"`
				Puuid      string `json:"puuid"`
			} `json:"playerChampionSelections"`
		} `json:"gameData"`
	}
	if _, err := c.do("GET", "/lol-gameflow/v1/session", nil, &ss); err != nil {
		return nil, err
	}
	var out []ovSeat
	myTeam := 0
	add := func(team int, list []map[string]any) {
		for _, p := range list {
			st := ovSeat{Team: team}
			if v, ok := num(p["championId"]); ok {
				st.ChampID = v
			}
			st.Puuid, _ = p["puuid"].(string)
			if n, _ := p["gameName"].(string); n != "" {
				st.Name = n
			} else if n, _ := p["summonerName"].(string); n != "" {
				st.Name = n
			}
			if v, _ := p["selectedPosition"].(string); v != "" {
				st.Pos = posPT[strings.ToLower(v)]
			}
			if mePuuid != "" && st.Puuid == mePuuid {
				st.Me, myTeam = true, team
			}
			for _, pk := range ss.GameData.Picks { // skin e feitiços (pelo puuid; senão pelo campeão)
				if (pk.Puuid != "" && pk.Puuid == st.Puuid) || (pk.Puuid == "" && pk.ChampionID == st.ChampID && st.ChampID > 0) {
					st.Skin, st.Spell1, st.Spell2 = pk.Skin, pk.Spell1, pk.Spell2
				}
			}
			out = append(out, st)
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
	if myTeam != 0 && lastSideNote != myTeam {
		lastSideNote = myTeam
		diag("overlay: seu time está no lado %s", map[int]string{100: "azul", 200: "vermelho"}[myTeam])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Ally && !out[j].Ally })
	return out, nil
}

func (s *ovScout) fetchAll(c *lcuConn, puuids []string) {
	t0 := time.Now()
	var wg sync.WaitGroup
	sem := make(chan struct{}, 10)
	for _, id := range puuids {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			// histórico (o mais lento) corre junto com nome e elo; o elo aparece assim que chega
			histC := make(chan []lcuGameStats, 1)
			go func() {
				h, _ := lcuHistoryOf(c, id, scoutGames)
				histC <- h
			}()
			p := &ovPlayer{Puuid: id, SeasonWR: -1}
			var sm struct {
				GameName string `json:"gameName"`
				Level    int    `json:"summonerLevel"`
			}
			if _, err := c.do("GET", "/lol-summoner/v2/summoners/puuid/"+id, nil, &sm); err == nil {
				p.Name, p.Level = sm.GameName, sm.Level
			}
			p.Rank, p.LP, p.Flex, p.SeasonWR, p.SeasonN = lcuRankFull(c, id)
			p.RankReady = true
			s.store(id, p)
			p2 := *p
			p2.hist = <-histC
			p2.Ready, p2.fetched = true, time.Now()
			s.store(id, &p2)
		}(id)
	}
	wg.Wait()
	diag("overlay: estatísticas de %d jogadores em %.1f s", len(puuids), time.Since(t0).Seconds())
}

// guarda o que já chegou de um jogador e atualiza a partida atual na hora
func (s *ovScout) store(id string, p *ovPlayer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cache[id] = p
	if p.Ready {
		delete(s.fetching, id)
	}
	for _, l := range s.list {
		if l.Puuid == id {
			champ, team, ally, me, pos, name := l.ChampID, l.Team, l.Ally, l.Me, l.Pos, l.Name
			skin, s1, s2 := l.Skin, l.Spell1, l.Spell2
			*l = *p
			l.ChampID, l.Team, l.Ally, l.Me = champ, team, ally, me
			l.Skin, l.Spell1, l.Spell2 = skin, s1, s2
			if l.Pos == "" {
				l.Pos = pos
			}
			if l.Name == "" {
				l.Name = name
			}
		}
	}
}

// partida atual com tudo calculado (cópia; segura pra desenhar e mandar pro app)
func (s *ovScout) view() []ovPlayer {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.list) == 0 {
		return nil
	}
	ptrs := make([]*ovPlayer, len(s.list))
	for i, p := range s.list {
		cp := *p
		cp.hist = p.hist
		ptrs[i] = &cp
	}
	for _, p := range ptrs {
		p.derive()
	}
	assignGroups(ptrs, s.party)
	out := make([]ovPlayer, len(ptrs))
	for i, p := range ptrs {
		p.makeBadges()
		p.icon, p.tile = s.icons[p.ChampID], s.tiles[p.ChampID]
		looks.attach(p)
		out[i] = *p
	}
	return out
}

func (s *ovScout) currentPhase() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.phase
}
