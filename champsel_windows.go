//go:build windows

package main

// Janelinha da seleção: diferente do overlay do jogo, ela recebe clique (o cliente do LoL não
// segura o mouse), mas nunca pega o foco — o LoL continua sendo a janela ativa.

import (
	"image"
	"sync"
	"syscall"
	"unsafe"
)

type ovClientWin struct {
	X, Y, W, H       int
	Front            bool
	ScreenL, ScreenR int
}

var (
	pOvMonitorFromWindow = ovU32.NewProc("MonitorFromWindow")
	pOvGetMonitorInfoW   = ovU32.NewProc("GetMonitorInfoW")
	pOvLoadCursorW       = ovU32.NewProc("LoadCursorW")
	pOvGetWindowThreadPI = ovU32.NewProc("GetWindowThreadProcessId")

	ovSelHwnd uintptr
	ovSelOnce sync.Once
)

// cliente do LoL (lobby / seleção de campeões)
func ovClientWindow() (ovClientWin, bool) {
	h, _, _ := pOvFindWindowW.Call(uintptr(unsafe.Pointer(ovUTF16("RCLIENT"))), 0)
	if h == 0 {
		return ovClientWin{}, false
	}
	if ic, _, _ := pOvIsIconic.Call(h); ic != 0 {
		return ovClientWin{}, false
	}
	if vis, _, _ := pOvIsWindowVisible.Call(h); vis == 0 {
		return ovClientWin{}, false
	}
	var rc ovRect
	pOvGetClientRect.Call(h, uintptr(unsafe.Pointer(&rc)))
	var pt ovPoint
	pOvClientToScreen.Call(h, uintptr(unsafe.Pointer(&pt)))
	w, hh := int(rc.R-rc.L), int(rc.B-rc.T)
	if w <= 0 || hh <= 0 {
		return ovClientWin{}, false
	}
	fg, _, _ := pOvGetForegroundWindow.Call()
	front := fg == h || (ovSelHwnd != 0 && fg == ovSelHwnd)
	if !front && fg != 0 {
		// janelas filhas/irmãs do próprio cliente (mesmo processo) também contam
		var p1, p2 uint32
		pOvGetWindowThreadPI.Call(fg, uintptr(unsafe.Pointer(&p1)))
		pOvGetWindowThreadPI.Call(h, uintptr(unsafe.Pointer(&p2)))
		front = p1 != 0 && p1 == p2
	}
	cw := ovClientWin{X: int(pt.X), Y: int(pt.Y), W: w, H: hh, Front: front, ScreenL: 0, ScreenR: 1 << 20}
	if mon, _, _ := pOvMonitorFromWindow.Call(h, 2); mon != 0 { // MONITOR_DEFAULTTONEAREST
		var mi struct {
			Size          uint32
			Monitor, Work ovRect
			Flags         uint32
		}
		mi.Size = uint32(unsafe.Sizeof(mi))
		if r, _, _ := pOvGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r != 0 {
			cw.ScreenL, cw.ScreenR = int(mi.Work.L), int(mi.Work.R)
		}
	}
	return cw, true
}

func ovSelWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	const (
		wmMouseActivate = 0x0021
		wmLButtonDown   = 0x0201
		maNoActivate    = 3
	)
	switch msg {
	case wmMouseActivate:
		return maNoActivate
	case wmLButtonDown:
		x, y := int(int16(lp&0xffff)), int(int16((lp>>16)&0xffff))
		go champsel.click(x, y) // fora da thread da janela (o clique redesenha por ela)
		return 0
	}
	r, _, _ := pOvDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func ovSelStart() bool {
	if !ovStart() {
		return false
	}
	ovSelOnce.Do(func() {
		ovRun(func() {
			inst, _, _ := pOvGetModuleHandleW.Call(0)
			cls := ovUTF16("CienciaLoLSelecao")
			cur, _, _ := pOvLoadCursorW.Call(0, 32649) // IDC_HAND
			wc := ovWndClass{WndProc: syscall.NewCallback(ovSelWndProc), Instance: inst, ClassName: cls, Cursor: cur}
			wc.Size = uint32(unsafe.Sizeof(wc))
			pOvRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
			const (
				wsExLayered    = 0x00080000
				wsExTopmost    = 0x00000008
				wsExToolWindow = 0x00000080
				wsExNoActivate = 0x08000000
				wsPopup        = 0x80000000
			)
			h, _, err := pOvCreateWindowExW.Call(wsExLayered|wsExTopmost|wsExToolWindow|wsExNoActivate,
				uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(ovUTF16("Ciência LOL seleção"))), wsPopup,
				0, 0, 1, 1, 0, 0, inst, 0)
			if h == 0 {
				diag("seleção: não criou a janelinha: %v", err)
			}
			ovSelHwnd = h
		})
	})
	return ovSelHwnd != 0
}

func ovSelShow(x, y int, img *image.RGBA) {
	if !ovSelStart() {
		return
	}
	ovRun(func() { ovPaint(ovSelHwnd, ovGameWin{X: x, Y: y}, img) })
}

func ovSelHide() {
	if ovSelHwnd == 0 {
		return
	}
	ovRun(func() { pOvShowWindow.Call(ovSelHwnd, 0) })
}
