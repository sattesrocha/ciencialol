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
	runes   map[string][2]int // nome no jogo ou campeão -> runa principal, caminho secundário
}

var looks = &ovLooks{art: map[int]image.Image{}, spell: map[int]image.Image{}, perk: map[int]image.Image{},
	getting: map[string]bool{}, runes: map[string][2]int{}}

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

func (l *ovLooks) loadLists(c *lcuConn) {
	l.mu.Lock()
	need := l.spellP == nil
	if need {
		l.spellP, l.perkP = map[int]string{}, map[int]string{}
	}
	l.mu.Unlock()
	if !need {
		return
	}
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
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range sp {
		l.spellP[s.ID] = s.IconPath
	}
	for _, p := range pk {
		l.perkP[p.ID] = p.IconPath
	}
	for _, s := range st.Styles {
		l.perkP[s.ID] = s.IconPath
	}
	if len(sp) == 0 { // cliente ainda carregando: tenta de novo
		l.spellP = nil
	}
}

// arte vertical da tela de carregamento da skin (ou da skin padrão)
func (l *ovLooks) ensureArt(c *lcuConn, champ, skin int) {
	if champ <= 0 {
		return
	}
	id := champ*1000 + skin
	l.mu.Lock()
	have := l.art[id] != nil
	l.mu.Unlock()
	if have {
		return
	}
	l.mu.Lock()
	busy := l.getting["art"+itoa(id)]
	l.mu.Unlock()
	if busy { // já foi pedida (fetch marca e desmarca se falhar)
		return
	}
	var ch struct {
		Skins []struct {
			ID             int    `json:"id"`
			LoadScreenPath string `json:"loadScreenPath"`
			Chromas        []struct {
				ID int `json:"id"`
			} `json:"chromas"`
		} `json:"skins"`
	}
	if _, err := c.do("GET", "/lol-game-data/assets/v1/champions/"+itoa(champ)+".json", nil, &ch); err != nil {
		return
	}
	path, base := "", ""
	for _, s := range ch.Skins {
		if s.ID == champ*1000 {
			base = s.LoadScreenPath
		}
		match := s.ID == id
		for _, cr := range s.Chromas { // croma: usa a arte da skin
			if cr.ID == id {
				match = true
			}
		}
		if match {
			path = s.LoadScreenPath
		}
	}
	if path == "" {
		path = base
	}
	l.fetch(c, "art"+itoa(id), path, func(im image.Image) { l.art[id] = im })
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

func (l *ovLooks) reset() {
	l.mu.Lock()
	l.runes = map[string][2]int{}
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
