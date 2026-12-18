package main

// Convite rápido: chama pro lobby do LoL quem está na sala do app.
// Cada app conta o próprio Riot ID (Nome#TAG) pra sala; quem aperta o botão convida os outros.

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

type lcuWhoRes struct {
	Riot string `json:"riot"` // Nome#TAG
}

// Riot ID de quem está logado no LoL deste PC
func lcuWho() (lcuWhoRes, error) {
	c, err := lcuConnect()
	if err != nil {
		return lcuWhoRes{}, err
	}
	c.cl.Timeout = 6 * time.Second
	defer c.cl.CloseIdleConnections()
	var me struct {
		GameName string `json:"gameName"`
		TagLine  string `json:"tagLine"`
	}
	if _, err := c.do("GET", "/lol-summoner/v1/current-summoner", nil, &me); err != nil || me.GameName == "" {
		return lcuWhoRes{}, errors.New("o LoL não está aberto")
	}
	return lcuWhoRes{Riot: me.GameName + "#" + me.TagLine}, nil
}

type inviteRes struct {
	Sent    []string `json:"sent"`
	Already []string `json:"already"`
	Failed  []string `json:"failed"`
}

// convida os Riot IDs pro lobby aberto
func lcuInvite(riots []string) (inviteRes, error) {
	var res inviteRes
	c, err := lcuConnect()
	if err != nil {
		return res, errors.New("abra o LoL primeiro")
	}
	c.cl.Timeout = 8 * time.Second
	defer c.cl.CloseIdleConnections()
	var lob struct {
		Members []struct {
			Puuid string `json:"puuid"`
		} `json:"members"`
		Invitations []struct {
			ToSummonerID int64  `json:"toSummonerId"`
			State        string `json:"state"`
		} `json:"invitations"`
	}
	if _, err := c.do("GET", "/lol-lobby/v2/lobby", nil, &lob); err != nil {
		return res, errors.New("abra um lobby no LoL (escolha o modo de jogo) e aperte de novo")
	}
	in := map[string]bool{}
	for _, m := range lob.Members {
		in[m.Puuid] = true
	}
	invited := map[int64]bool{}
	for _, iv := range lob.Invitations {
		if iv.State == "Pending" || iv.State == "Accepted" {
			invited[iv.ToSummonerID] = true
		}
	}
	type inv struct {
		ToSummonerID int64 `json:"toSummonerId"`
	}
	var send []inv
	var names []string
	seen := map[string]bool{}
	for _, r := range riots {
		r = strings.TrimSpace(r)
		i := strings.LastIndex(r, "#")
		if i <= 0 || i == len(r)-1 || seen[strings.ToLower(r)] {
			continue
		}
		seen[strings.ToLower(r)] = true
		var al struct {
			Puuid string `json:"puuid"`
		}
		q := "/lol-summoner/v1/alias/lookup?gameName=" + url.QueryEscape(r[:i]) + "&tagLine=" + url.QueryEscape(r[i+1:])
		if _, err := c.do("GET", q, nil, &al); err != nil || al.Puuid == "" {
			res.Failed = append(res.Failed, r)
			continue
		}
		if in[al.Puuid] {
			res.Already = append(res.Already, r)
			continue
		}
		var sm struct {
			SummonerID int64 `json:"summonerId"`
		}
		if _, err := c.do("GET", "/lol-summoner/v2/summoners/puuid/"+al.Puuid, nil, &sm); err != nil || sm.SummonerID == 0 {
			res.Failed = append(res.Failed, r)
			continue
		}
		if invited[sm.SummonerID] {
			res.Already = append(res.Already, r)
			continue
		}
		send = append(send, inv{sm.SummonerID})
		names = append(names, r)
	}
	if len(send) > 0 {
		if _, err := c.do("POST", "/lol-lobby/v2/lobby/invitations", send, nil); err != nil {
			diag("convite: %v", err)
			return res, fmt.Errorf("o LoL não aceitou o convite agora (%v)", err)
		}
		res.Sent = names
	}
	diag("convite: enviados %d, já no lobby %d, não achados %d", len(res.Sent), len(res.Already), len(res.Failed))
	return res, nil
}
