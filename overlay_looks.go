package main

// Tela de carregamento: arte vertical da skin que cada um escolheu, feitiços e runas.
// Arte e feitiços vêm do cliente do LoL (sessão da partida); as runas, da API da partida
// (aparecem assim que o jogo passa a responder — antes disso o card mostra só os feitiços).

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"sync"
)

type ovLooks struct {
	mu      sync.Mutex
	art     map[int]image.Image // por id da skin (campeão*1000 + índice)
	spell   map[int]image.Image // por id do feitiço
	perk    map[int]image.Image // por id da runa ou do caminho
	getting map[string]bool
	spellP  map[int]string // id -> caminho do ícone
	perkP   map[int]string
	runes   map[string][2]int      // nome no jogo ou campeão -> runa principal, caminho secundário
	skins   map[int]map[int]string // campeão -> id da skin -> arte
	mine    [2]int                 // suas runas, pela sua página ativa (antes de a partida responder)
}

var looks = &ovLooks{art: map[int]image.Image{}, spell: map[int]image.Image{}, perk: map[int]image.Image{},
	getting: map[string]bool{}, runes: map[string][2]int{}, skins: map[int]map[int]string{}}

func decodeImg(b []byte) image.Image {
	if im, err := png.Decode(bytes.NewReader(b)); err == nil {
		return im
	}
	if im, err := jpeg.Decode(bytes.NewReader(b)); err == nil {
		return im
	}
	return nil
}

// busca uma vez (em segundo plano) e guarda
func (l *ovLooks) fetch(c *lcuConn, key string, path string, put func(image.Image)) {
	l.mu.Lock()
	if l.getting[key] || path == "" {
		l.mu.Unlock()
		return
	}
	l.getting[key] = true
	l.mu.Unlock()
	go func() {
		b, err := c.getRaw(path)
		var im image.Image
		if err == nil {
			im = decodeImg(b)
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		if im == nil {
			delete(l.getting, key) // tenta de novo depois
			return
		}
		put(im)
	}()
}

// listas de ícones (feitiços e runas): uma vez, em segundo plano
func (l *ovLooks) loadLists(c *lcuConn) {
	l.mu.Lock()
	need := l.spellP == nil && !l.getting["lists"]
	if need {
		l.getting["lists"] = true
	}
	l.mu.Unlock()
	if need {
		go l.loadListsNow(c)
	}
}

func (l *ovLooks) loadListsNow(c *lcuConn) {
	defer func() {
		l.mu.Lock()
		delete(l.getting, "lists")
		l.mu.Unlock()
	}()
	var sp []struct {
		ID       int    `json:"id"`
		IconPath string `json:"iconPath"`
	}
	c.do("GET", "/lol-game-data/assets/v1/summoner-spells.json", nil, &sp)
	var pk []struct {
		ID       int    `json:"id"`
		IconPath string `json:"iconPath"`
	}
	c.do("GET", "/lol-game-data/assets/v1/perks.json", nil, &pk)
	var st struct {
		Styles []struct {
			ID       int    `json:"id"`
			IconPath string `json:"iconPath"`
		} `json:"styles"`
	}
	c.do("GET", "/lol-game-data/assets/v1/perkstyles.json", nil, &st)
	if len(sp) == 0 { // cliente ainda carregando: tenta de novo depois
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.spellP, l.perkP = map[int]string{}, map[int]string{}
	for _, s := range sp {
		l.spellP[s.ID] = s.IconPath
	}
	for _, p := range pk {
		l.perkP[p.ID] = p.IconPath
	}
	for _, s := range st.Styles {
		l.perkP[s.ID] = s.IconPath
	}
}

// arte vertical da tela de carregamento da skin (ou da skin padrão)
func (l *ovLooks) ensureArt(c *lcuConn, champ, skin int) {
	if champ <= 0 {
		return
	}
	id := champ*1000 + skin
	l.mu.Lock()
	skip := l.art[id] != nil || l.getting["art"+itoa(id)] || l.getting["cj"+itoa(id)]
	if !skip {
		l.getting["cj"+itoa(id)] = true
	}
	l.mu.Unlock()
	if skip {
		return
	}
	// tudo em segundo plano: a lista de skins do campeão é grande e não pode segurar o resto
	go func() {
		path := l.artPath(c, champ, id)
		l.mu.Lock()
		delete(l.getting, "cj"+itoa(id))
		l.mu.Unlock()
		l.fetch(c, "art"+itoa(id), path, func(im image.Image) { l.art[id] = im })
	}()
}

// caminho da arte da skin (cromas usam a da skin; sem achar, a padrão)
func (l *ovLooks) artPath(c *lcuConn, champ, id int) string {
	l.mu.Lock()
	paths := l.skins[champ]
	l.mu.Unlock()
	if paths == nil {
		var ch struct {
			Skins []struct {
				ID             int    `json:"id"`
				LoadScreenPath string `json:"loadScreenPath"`
				Chromas        []struct {
					ID int `json:"id"`
				} `json:"chromas"`
			} `json:"skins"`
		}
		if _, err := c.do("GET", "/lol-game-data/assets/v1/champions/"+itoa(champ)+".json", nil, &ch); err != nil || len(ch.Skins) == 0 {
			return ""
		}
		paths = map[int]string{}
		for _, s := range ch.Skins {
			paths[s.ID] = s.LoadScreenPath
			for _, cr := range s.Chromas {
				paths[cr.ID] = s.LoadScreenPath
			}
		}
		l.mu.Lock()
		l.skins[champ] = paths
		l.mu.Unlock()
	}
	if p := paths[id]; p != "" {
		return p
	}
	return paths[champ*1000]
}

func (l *ovLooks) ensureSpell(c *lcuConn, id int) {
	if id <= 0 {
		return
	}
	l.mu.Lock()
	p, have := l.spellP[id], l.spell[id] != nil
	l.mu.Unlock()
	if !have {
		l.fetch(c, "sp"+itoa(id), p, func(im image.Image) { l.spell[id] = im })
	}
}

func (l *ovLooks) ensurePerk(c *lcuConn, id int) {
	if id <= 0 {
		return
	}
	l.mu.Lock()
	p, have := l.perkP[id], l.perk[id] != nil
	l.mu.Unlock()
	if !have {
		l.fetch(c, "pk"+itoa(id), p, func(im image.Image) { l.perk[id] = im })
	}
}

// runas de cada jogador, pela API da partida
func (l *ovLooks) setRunes(d *ldAll) {
	if d == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, p := range d.AllPlayers {
		k, s := p.Runes.Keystone.ID, p.Runes.SecondaryRuneTree.ID
		if k == 0 {
			continue
		}
		for _, n := range []string{p.RiotGameName, strings.SplitN(p.RiotID, "#", 2)[0], p.SummonerName, "c:" + p.ChampionName} {
			if n != "" && n != "c:" {
				l.runes[strings.ToLower(n)] = [2]int{k, s}
			}
		}
	}
}

func (l *ovLooks) runesOf(name, champ string) [2]int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r, ok := l.runes[strings.ToLower(name)]; ok && name != "" {
		return r
	}
	return l.runes["c:"+strings.ToLower(champ)]
}

// suas runas saem da sua página ativa no cliente, sem esperar a partida
func (l *ovLooks) loadMine(c *lcuConn) {
	l.mu.Lock()
	busy := l.getting["mine"]
	l.getting["mine"] = true
	l.mu.Unlock()
	if busy {
		return
	}
	go func() {
		var pg struct {
			SelectedPerkIds []int `json:"selectedPerkIds"`
			SubStyleID      int   `json:"subStyleId"`
		}
		_, err := c.do("GET", "/lol-perks/v1/currentpage", nil, &pg)
		l.mu.Lock()
		defer l.mu.Unlock()
		if err == nil && len(pg.SelectedPerkIds) > 0 {
			l.mine = [2]int{pg.SelectedPerkIds[0], pg.SubStyleID}
		} else {
			delete(l.getting, "mine")
		}
	}()
}

func (l *ovLooks) mineRunes() [2]int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.mine
}

func (l *ovLooks) reset() {
	l.mu.Lock()
	l.runes = map[string][2]int{}
	l.mine = [2]int{}
	delete(l.getting, "mine")
	l.mu.Unlock()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// coloca no jogador as imagens que já chegaram
func (l *ovLooks) attach(p *ovPlayer) {
	r := l.runesOf(p.Name, p.Champ)
	if r[0] == 0 && p.Me {
		r = l.mineRunes()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	p.Rune, p.RuneSub = r[0], r[1]
	p.art = l.art[p.ChampID*1000+p.Skin]
	if p.art == nil {
		p.art = l.art[p.ChampID*1000]
	}
	p.spells = [2]image.Image{l.spell[p.Spell1], l.spell[p.Spell2]}
	p.runes = [2]image.Image{l.perk[r[0]], l.perk[r[1]]}
}
