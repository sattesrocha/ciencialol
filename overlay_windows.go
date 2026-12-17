//go:build windows

package main

// Janela do overlay: transparente, sempre no topo, sem foco e deixando o clique passar pro jogo.
// Usa UpdateLayeredWindow com a imagem já desenhada (transparência por pixel).

import (
	"image"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	ovU32 = syscall.NewLazyDLL("user32.dll")
	ovG32 = syscall.NewLazyDLL("gdi32.dll")
	ovK32 = syscall.NewLazyDLL("kernel32.dll")

	pOvFindWindowW         = ovU32.NewProc("FindWindowW")
	pOvGetClientRect       = ovU32.NewProc("GetClientRect")
	pOvClientToScreen      = ovU32.NewProc("ClientToScreen")
	pOvGetForegroundWindow = ovU32.NewProc("GetForegroundWindow")
	pOvIsIconic            = ovU32.NewProc("IsIconic")
	pOvIsWindowVisible     = ovU32.NewProc("IsWindowVisible")
	pOvRegisterClassExW    = ovU32.NewProc("RegisterClassExW")
	pOvCreateWindowExW     = ovU32.NewProc("CreateWindowExW")
	pOvDefWindowProcW      = ovU32.NewProc("DefWindowProcW")
	pOvShowWindow          = ovU32.NewProc("ShowWindow")
	pOvSetWindowPos        = ovU32.NewProc("SetWindowPos")
	pOvUpdateLayeredWindow = ovU32.NewProc("UpdateLayeredWindow")
	pOvGetDC               = ovU32.NewProc("GetDC")
	pOvReleaseDC           = ovU32.NewProc("ReleaseDC")
	pOvPeekMessageW        = ovU32.NewProc("PeekMessageW")
	pOvTranslateMessage    = ovU32.NewProc("TranslateMessage")
	pOvDispatchMessageW    = ovU32.NewProc("DispatchMessageW")
	pOvCreateCompatibleDC  = ovG32.NewProc("CreateCompatibleDC")
	pOvCreateDIBSection    = ovG32.NewProc("CreateDIBSection")
	pOvSelectObject        = ovG32.NewProc("SelectObject")
	pOvDeleteObject        = ovG32.NewProc("DeleteObject")
	pOvDeleteDC            = ovG32.NewProc("DeleteDC")
	pOvGetModuleHandleW    = ovK32.NewProc("GetModuleHandleW")
)

type ovRect struct{ L, T, R, B int32 }
type ovPoint struct{ X, Y int32 }
type ovSize struct{ CX, CY int32 }

type ovWndClass struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type ovMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      ovPoint
	_       uint32
}

type ovBmpHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type ovGameWin struct {
	X, Y, W, H int
	Front      bool
}

var (
	ovHwnd      uintptr // desenho (deixa todo clique passar)
	ovClickHwnd uintptr // só os botões: invisível, recebe clique onde há botão
	ovOnce      sync.Once
	ovCmds      = make(chan func(), 4)
)

func ovUTF16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

// janela do jogo (a partida, não o cliente)
func ovGameWindow() (ovGameWin, bool) {
	h, _, _ := pOvFindWindowW.Call(uintptr(unsafe.Pointer(ovUTF16("RiotWindowClass"))), 0)
	if h == 0 {
		return ovGameWin{}, false
	}
	if ic, _, _ := pOvIsIconic.Call(h); ic != 0 {
		return ovGameWin{}, false
	}
	if vis, _, _ := pOvIsWindowVisible.Call(h); vis == 0 {
		return ovGameWin{}, false
	}
	var rc ovRect
	pOvGetClientRect.Call(h, uintptr(unsafe.Pointer(&rc)))
	var pt ovPoint
	pOvClientToScreen.Call(h, uintptr(unsafe.Pointer(&pt)))
	fg, _, _ := pOvGetForegroundWindow.Call()
	w, hh := int(rc.R-rc.L), int(rc.B-rc.T)
	if w <= 0 || hh <= 0 {
		return ovGameWin{}, false
	}
	return ovGameWin{X: int(pt.X), Y: int(pt.Y), W: w, H: hh, Front: fg == h || (ovHwnd != 0 && fg == ovHwnd) || (ovClickHwnd != 0 && fg == ovClickHwnd)}, true
}

// Só os painéis recebem clique: nos pixels transparentes a janela em camadas deixa o clique ir
// direto pro jogo. A janela nunca pega o foco.
func ovWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	const wmMouseActivate, wmLButtonDown, maNoActivate = 0x0021, 0x0201, 3
	switch msg {
	case wmMouseActivate:
		return maNoActivate
	case wmLButtonDown:
		x, y := int(int16(lp&0xffff)), int(int16((lp>>16)&0xffff))
		go overlay.click(x, y)
		return 0
	}
	r, _, _ := pOvDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func ovStart() bool {
	ovOnce.Do(func() {
		ready := make(chan struct{})
		go func() {
			runtime.LockOSThread()
			inst, _, _ := pOvGetModuleHandleW.Call(0)
			cls := ovUTF16("CienciaLoLOverlay")
			wc := ovWndClass{WndProc: syscall.NewCallback(ovWndProc), Instance: inst, ClassName: cls}
			wc.Size = uint32(unsafe.Sizeof(wc))
			pOvRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
			const (
				wsExLayered     = 0x00080000
				wsExTransparent = 0x00000020
				wsExTopmost     = 0x00000008
				wsExToolWindow  = 0x00000080
				wsExNoActivate  = 0x08000000
				wsPopup         = 0x80000000
			)
			h, _, err := pOvCreateWindowExW.Call(wsExLayered|wsExTransparent|wsExTopmost|wsExToolWindow|wsExNoActivate,
				uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(ovUTF16("Ciência LOL overlay"))), wsPopup,
				0, 0, 1, 1, 0, 0, inst, 0)
			if h == 0 {
				diag("overlay: não criou a janela: %v", err)
			}
			ovHwnd = h
			hc, _, err := pOvCreateWindowExW.Call(wsExLayered|wsExTopmost|wsExToolWindow|wsExNoActivate,
				uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(ovUTF16("Ciência LOL botões"))), wsPopup,
				0, 0, 1, 1, 0, 0, inst, 0)
			if hc == 0 {
				diag("overlay: não criou a janela dos botões: %v", err)
			}
			ovClickHwnd = hc
			close(ready)
			var m ovMsg
			for {
				for {
					r, _, _ := pOvPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1) // PM_REMOVE
					if r == 0 {
						break
					}
					pOvTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
					pOvDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
				}
				select {
				case f := <-ovCmds:
					f()
				case <-time.After(30 * time.Millisecond):
				}
			}
		}()
		<-ready
	})
	return ovHwnd != 0
}

func ovRun(f func()) {
	done := make(chan struct{})
	select {
	case ovCmds <- func() { f(); close(done) }:
	case <-time.After(2 * time.Second):
		return
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
}

func ovShow(gw ovGameWin, img *image.RGBA, hits []ovHit) {
	if !ovStart() {
		return
	}
	ovRun(func() {
		ovPaint(ovHwnd, gw, img)
		if ovClickHwnd == 0 {
			return
		}
		if len(hits) == 0 {
			pOvShowWindow.Call(ovClickHwnd, 0)
			return
		}
		// quase invisível (alfa 1), mas o Windows conta como "tem algo aqui" e entrega o clique
		mask := image.NewRGBA(img.Bounds())
		for _, h := range hits {
			r := h.R.Intersect(mask.Bounds())
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					mask.Pix[mask.PixOffset(x, y)+3] = 1
				}
			}
		}
		ovPaint(ovClickHwnd, gw, mask)
	})
}

func ovHide() {
	if ovHwnd == 0 {
		return
	}
	ovRun(func() {
		pOvShowWindow.Call(ovHwnd, 0) // SW_HIDE
		if ovClickHwnd != 0 {
			pOvShowWindow.Call(ovClickHwnd, 0)
		}
	})
}

func ovPaint(hwnd uintptr, gw ovGameWin, img *image.RGBA) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	screen, _, _ := pOvGetDC.Call(0)
	if screen == 0 {
		return
	}
	defer pOvReleaseDC.Call(0, screen)
	mem, _, _ := pOvCreateCompatibleDC.Call(screen)
	if mem == 0 {
		return
	}
	defer pOvDeleteDC.Call(mem)
	bh := ovBmpHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bh.Size = uint32(unsafe.Sizeof(bh))
	var bits unsafe.Pointer
	bmp, _, _ := pOvCreateDIBSection.Call(mem, uintptr(unsafe.Pointer(&bh)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return
	}
	defer pOvDeleteObject.Call(bmp)
	dst := unsafe.Slice((*byte)(bits), w*h*4)
	src := img.Pix
	for y := 0; y < h; y++ { // RGBA (já pré-multiplicado) → BGRA
		so, do := y*img.Stride, y*w*4
		for x := 0; x < w; x++ {
			i, j := so+x*4, do+x*4
			dst[j], dst[j+1], dst[j+2], dst[j+3] = src[i+2], src[i+1], src[i], src[i+3]
		}
	}
	old, _, _ := pOvSelectObject.Call(mem, bmp)
	defer pOvSelectObject.Call(mem, old)
	pt := ovPoint{int32(gw.X), int32(gw.Y)}
	sz := ovSize{int32(w), int32(h)}
	var zero ovPoint
	blend := [4]byte{0, 0, 255, 1} // AC_SRC_OVER, 0, opacidade total, AC_SRC_ALPHA
	r, _, e := pOvUpdateLayeredWindow.Call(hwnd, screen, uintptr(unsafe.Pointer(&pt)), uintptr(unsafe.Pointer(&sz)), mem,
		uintptr(unsafe.Pointer(&zero)), 0, uintptr(unsafe.Pointer(&blend)), 2) // ULW_ALPHA
	if r == 0 {
		diag("overlay: UpdateLayeredWindow falhou: %v", e)
	}
	const swpNoMove, swpNoSize, swpNoActivate = 0x2, 0x1, 0x10
	pOvSetWindowPos.Call(ovHwnd, ^uintptr(0), 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate) // HWND_TOPMOST
	pOvShowWindow.Call(ovHwnd, 4)                                                            // SW_SHOWNOACTIVATE
}
