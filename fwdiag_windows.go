//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// anota no diagnóstico as regras do Firewall do Windows pra este programa (o celular pelo Wi-Fi
// não conecta quando o Windows bloqueou o .exe novo). Só lê: não muda nada.
func firewallDiag() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	base := strings.ToLower(filepath.Base(exe))
	cmd := exec.Command("netsh", "advfirewall", "firewall", "show", "rule", "name=all", "dir=in", "verbose")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.Output()
	if err != nil {
		diag("firewall: não deu pra ler as regras (%v)", err)
		return
	}
	blocks := strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n\n")
	n := 0
	for _, b := range blocks {
		if !strings.Contains(strings.ToLower(b), base) {
			continue
		}
		n++
		var keep []string
		for _, l := range strings.Split(b, "\n") {
			ll := strings.ToLower(l)
			for _, k := range []string{"nome", "name", "habilitad", "enabled", "perfis", "profiles", "ação", "acao", "action", "protocol", "porta local", "localport"} {
				if strings.HasPrefix(ll, k) {
					keep = append(keep, strings.Join(strings.Fields(l), " "))
					break
				}
			}
		}
		diag("firewall: regra pra %s: %s", base, strings.Join(keep, " | "))
		if n >= 6 {
			break
		}
	}
	if n == 0 {
		diag("firewall: nenhuma regra pra %s (o Windows ainda não perguntou ou não guardou a resposta)", base)
	}
}
