package main

// Fim da partida: card da partida (com o melhor momento) e a nota da ciência.
// Durante a partida, olha os eventos do jogo e guarda o melhor momento do jogador deste PC
// (pentakill, quadra, roubo de Barão...). No fim, o app junta isso com o resumo do LoL.

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type pgMoment struct {
	Text string  `json:"text"` // "Triple kill"
	T    float64 `json:"t"`    // segundos de jogo
	Rank int     `json:"rank"`
	Icon string  `json:"icon"`
}

type pgView struct {
	Game  *lcuGameStats `json:"game,omitempty"`
	Best  *pgMoment     `json:"best,omitempty"`
	Champ string        `json:"champ"` // nome do campeão
	Name  string        `json:"name"`  // nick
}

type pgTracker struct {
	mu      sync.Mutex
	best    *pgMoment
	bestAt  time.Time
	inGame  bool
	started time.Time
}

var postgame = &pgTracker{}

// nome do jogador no jogo ("Nome#TAG"): compara só a parte do nome
func pgSame(a, b string) bool {
	cut := func(s string) string {
		if i := strings.Index(s, "#"); i >= 0 {
			s = s[:i]
		}
		return strings.ToLower(strings.TrimSpace(s))
	}
	return a != "" && b != "" && cut(a) == cut(b)
}

// melhor momento do jogador, olhando os eventos
func bestMoment(d *ldAll) *pgMoment {
	me := d.ActivePlayer.RiotID
	if me == "" {
		me = d.ActivePlayer.SummonerName
	}
	var best *pgMoment
	try := func(m pgMoment) {
		if best == nil || m.Rank > best.Rank || (m.Rank == best.Rank && m.T < best.T) {
			mm := m
			best = &mm
		}
	}
	stolen := func(v any) bool { return strings.EqualFold(fmt.Sprint(v), "true") }
	for _, e := range d.Events.Events {
		mine := pgSame(e.KillerName, me)
		switch e.EventName {
		case "Multikill":
			if !mine {
				continue
			}
			switch {
			case e.KillStreak >= 5:
				try(pgMoment{"Pentakill", e.EventTime, 100, "🔥"})
			case e.KillStreak == 4:
				try(pgMoment{"Quadra kill", e.EventTime, 80, "💥"})
			case e.KillStreak == 3:
				try(pgMoment{"Triple kill", e.EventTime, 60, "⚡"})
			case e.KillStreak == 2:
				try(pgMoment{"Double kill", e.EventTime, 25, "⚔️"})
			}
		case "BaronKill":
			if mine && stolen(e.Stolen) {
				try(pgMoment{"Roubou o Barão", e.EventTime, 70, "🟣"})
			} else if mine {
				try(pgMoment{"Matou o Barão", e.EventTime, 30, "🟣"})
			}
		case "DragonKill":
			if mine && stolen(e.Stolen) {
				try(pgMoment{"Roubou o dragão", e.EventTime, 50, "🐉"})
			} else if mine && strings.EqualFold(e.DragonType, "Elder") {
				try(pgMoment{"Matou o Dragão Ancião", e.EventTime, 45, "🐉"})
			}
		case "HeraldKill":
			if mine && stolen(e.Stolen) {
				try(pgMoment{"Roubou o Arauto", e.EventTime, 35, "👁️"})
			}
		case "Ace":
			if pgSame(e.Acer, me) {
				try(pgMoment{"Ace", e.EventTime, 40, "🏆"})
			}
		case "FirstBlood":
			if pgSame(e.Recipient, me) {
				try(pgMoment{"First blood", e.EventTime, 20, "🩸"})
			}
		}
	}
	return best
}

func (p *pgTracker) loop() {
	for {
		time.Sleep(5 * time.Second)
		ph, err := lcuPhase()
		if err != nil || ph != "InProgress" {
			p.mu.Lock()
			p.inGame = false
			p.mu.Unlock()
			continue
		}
		d, err := liveData()
		if err != nil || !d.started() {
			continue
		}
		p.mu.Lock()
		if !p.inGame { // partida nova
			p.inGame, p.best, p.started = true, nil, time.Now()
		}
		if b := bestMoment(d); b != nil {
			p.best, p.bestAt = b, time.Now()
		}
		p.mu.Unlock()
	}
}

// o que o app mostra no fim da partida
func postGameView() (pgView, error) {
	// só depois de uma partida (não fica abrindo conexão com o LoL a cada poucos segundos à toa)
	if ph, err := lcuPhase(); err != nil || (ph != "EndOfGame" && ph != "PreEndOfGame" && ph != "WaitingForStats") {
		return pgView{}, nil
	}
	c, err := lcuConnect()
	if err != nil {
		return pgView{}, err
	}
	c.cl.Timeout = 6 * time.Second
	defer c.cl.CloseIdleConnections()
	g, err := c.eogStats()
	if err != nil || g == nil {
		return pgView{}, nil
	}
	v := pgView{Game: g, Champ: scout.champName(c, g.Champ)}
	var me struct {
		GameName string `json:"gameName"`
	}
	if _, err := c.do("GET", "/lol-summoner/v1/current-summoner", nil, &me); err == nil {
		v.Name = me.GameName
	}
	postgame.mu.Lock()
	// o melhor momento vale pra partida que acabou de terminar (guardado há pouco)
	if postgame.best != nil && time.Since(postgame.bestAt) < time.Duration(g.Duration+600)*time.Second {
		b := *postgame.best
		v.Best = &b
	}
	postgame.mu.Unlock()
	return v, nil
}

func decodePNG64(b64 string) ([]byte, error) {
	if i := strings.Index(b64, ","); strings.HasPrefix(b64, "data:") && i > 0 {
		b64 = b64[i+1:]
	}
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(b) < 8 || string(b[1:4]) != "PNG" {
		return nil, errors.New("imagem inválida")
	}
	return b, nil
}

// copia a imagem do card pra área de transferência (pra colar no Discord/WhatsApp)
func copyImage64(b64 string) error {
	b, err := decodePNG64(b64)
	if err != nil {
		return err
	}
	if err := copyImage(b); err != nil {
		diag("card: copiar: %v", err)
		return err
	}
	diag("card: imagem copiada (%d KB)", len(b)/1024)
	return nil
}

// salva a imagem do card na pasta Downloads e mostra o arquivo
func saveImage(name, b64 string) (string, error) {
	b, err := decodePNG64(b64)
	if err != nil {
		return "", err
	}
	dir := downloadsDir()
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, "Downloads")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		diag("card: salvar: %v", err)
		return "", err
	}
	clean := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '-'
		}
		return r
	}, name)
	if clean == "" {
		clean = "partida"
	}
	p := filepath.Join(dir, "Ciência LOL - "+clean+".png")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		diag("card: salvar: %v", err)
		return "", err
	}
	diag("card: salvo em %s", p)
	revealFile(p)
	return p, nil
}
