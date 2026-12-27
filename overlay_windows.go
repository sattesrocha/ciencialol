//go:build windows

package main

// Janela do overlay: transparente, sempre no topo, sem foco e deixando o clique passar pro jogo.
// Usa UpdateLayeredWindow com a imagem já desenhada (transparência por pixel).

import (
	"hash/fnv"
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
	ovHwnd     uintptr // desenho (deixa todo clique passar)
	ovDragHwnd uintptr // painel sendo arrastado
	ovVeilHwnd uintptr // animação de entrada: escurecimento da tela
	ovIntHwnd  uintptr // animação de entrada: logo e título
	ovOnce     sync.Once
	ovCmds     = make(chan func(), 4)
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
	front := fg == h || (ovHwnd != 0 && fg == ovHwnd)
	if !front {
		// na tela de carregamento o Windows às vezes não dá o foco pro jogo, mesmo com ele na tela:
		// vale também se o que está visível no meio da janela é o próprio jogo
		cx, cy := int32(pt.X)+int32(w/2), int32(pt.Y)+int32(hh/2)
		at, _, _ := pOvWindowFromPoint.Call(uintptr(uint32(cx)) | uintptr(uint32(cy))<<32)
		if at != 0 {
			root, _, _ := pOvGetAncestor.Call(at, 2) // GA_ROOT
			front = root == h
		}
	}
	return ovGameWin{X: int(pt.X), Y: int(pt.Y), W: w, H: hh, Front: front}, true
}

var (
	pOvWindowFromPoint = ovU32.NewProc("WindowFromPoint")
	pOvGetAncestor     = ovU32.NewProc("GetAncestor")
)

func ovWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	const wmNCHitTest = 0x0084
	if msg == wmNCHitTest {
		return ^uintptr(0) // HTTRANSPARENT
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
			hd, _, _ := pOvCreateWindowExW.Call(wsExLayered|wsExTransparent|wsExTopmost|wsExToolWindow|wsExNoActivate,
				uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(ovUTF16("Ciência LOL arraste"))), wsPopup,
				0, 0, 1, 1, 0, 0, inst, 0)
			ovDragHwnd = hd
			mk := func(title string) uintptr {
				h, _, _ := pOvCreateWindowExW.Call(wsExLayered|wsExTransparent|wsExTopmost|wsExToolWindow|wsExNoActivate,
					uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(ovUTF16(title))), wsPopup, 0, 0, 1, 1, 0, 0, inst, 0)
				return h
			}
			ovVeilHwnd, ovIntHwnd = mk("Ciência LOL entrada"), mk("Ciência LOL logo")
			go ovMouseWatch()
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

// Mostra o overlay. Na partida, cada painel vai numa janelinha só dele, do tamanho do painel, e só
// é redesenhada quando muda (a tela cheia transparente pesava: o Windows recompunha a tela inteira).
// Na tela de carregamento (full) continua uma imagem só, do tamanho do jogo.
func ovShow(gw ovGameWin, img *image.RGBA, panels map[string]image.Rectangle, full bool) {
	if !ovStart() {
		return
	}
	ovMouseMu.Lock()
	ovMouseGW, ovMouseOn = gw, true // o mouse continua sendo lido (botões e arraste)
	ovMouseMu.Unlock()
	if full {
		ovRun(func() {
			ovPiecesHide("")
			ovPaint(ovHwnd, gw, img)
		})
		return
	}
	type job struct {
		name string
		x, y int
		img  *image.RGBA
		sum  uint64
	}
	var jobs []job
	keep := map[string]bool{}
	for name, r := range panels {
		r = r.Intersect(img.Bounds())
		if r.Empty() {
			continue
		}
		keep[name] = true
		small := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		for yy := 0; yy < r.Dy(); yy++ {
			o := img.PixOffset(r.Min.X, r.Min.Y+yy)
			copy(small.Pix[yy*small.Stride:yy*small.Stride+r.Dx()*4], img.Pix[o:o+r.Dx()*4])
		}
		h := fnv.New64a()
		h.Write(small.Pix)
		jobs = append(jobs, job{name, gw.X + r.Min.X, gw.Y + r.Min.Y, small, h.Sum64()})
	}
	ovRun(func() {
		pOvShowWindow.Call(ovHwnd, 0) // a janela de tela cheia só fica pro carregamento
		for _, j := range jobs {
			p := ovPieceFor(j.name)
			if p == nil {
				continue
			}
			if p.shown && p.sum == j.sum && p.x == j.x && p.y == j.y {
				continue // nada mudou nesse painel
			}
			ovPaint(p.hwnd, ovGameWin{X: j.x, Y: j.y}, j.img)
			p.shown, p.sum, p.x, p.y = true, j.sum, j.x, j.y
		}
		for name, p := range ovPieces {
			if !keep[name] && p.shown {
				pOvShowWindow.Call(p.hwnd, 0)
				p.shown = false
			}
		}
	})
}

type ovPiece struct {
	hwnd  uintptr
	shown bool
	sum   uint64
	x, y  int
}

var ovPieces = map[string]*ovPiece{} // só na thread das janelas

// janelinha do painel (criada na primeira vez)
func ovPieceFor(name string) *ovPiece {
	if p := ovPieces[name]; p != nil {
		return p
	}
	inst, _, _ := pOvGetModuleHandleW.Call(0)
	const ex = 0x00080000 | 0x00000020 | 0x00000008 | 0x00000080 | 0x08000000 // layered, transparent, topmost, toolwindow, noactivate
	h, _, _ := pOvCreateWindowExW.Call(ex, uintptr(unsafe.Pointer(ovUTF16("CienciaLoLOverlay"))),
		uintptr(unsafe.Pointer(ovUTF16("Ciência LOL "+name))), 0x80000000, 0, 0, 1, 1, 0, 0, inst, 0)
	if h == 0 {
		return nil
	}
	p := &ovPiece{hwnd: h}
	ovPieces[name] = p
	return p
}

// esconde as janelinhas dos painéis (menos "except")
func ovPiecesHide(except string) {
	for name, p := range ovPieces {
		if name != except && p.shown {
			pOvShowWindow.Call(p.hwnd, 0)
			p.shown = false
		}
	}
}

func ovDragShow(x, y int, img *image.RGBA) {
	if !ovStart() || ovDragHwnd == 0 {
		return
	}
	ovRun(func() { ovPaint(ovDragHwnd, ovGameWin{X: x, Y: y}, img) })
}

func ovDragMove(x, y int) {
	if ovDragHwnd == 0 {
		return
	}
	ovRun(func() {
		const swpNoSize, swpNoActivate, swpNoZOrder = 0x1, 0x10, 0x4
		pOvSetWindowPos.Call(ovDragHwnd, 0, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoActivate|swpNoZOrder)
	})
}

func ovDragHide() {
	if ovDragHwnd == 0 {
		return
	}
	ovRun(func() { pOvShowWindow.Call(ovDragHwnd, 0) })
}

// ---- animação de entrada ----

func ovIntroVeil(gw ovGameWin, img *image.RGBA) {
	if !ovStart() || ovVeilHwnd == 0 {
		return
	}
	ovRun(func() { ovPaintA(ovVeilHwnd, gw, img, 0) })
}

func ovIntroFrame(x, y int, img *image.RGBA, veil uint8) {
	if ovIntHwnd == 0 {
		return
	}
	ovRun(func() {
		blend := [4]byte{0, 0, veil, 1}
		pOvUpdateLayeredWindow.Call(ovVeilHwnd, 0, 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(&blend)), 2) // só a transparência
		ovPaintA(ovIntHwnd, ovGameWin{X: x, Y: y}, img, 255)
	})
}

func ovIntroHide() {
	if ovIntHwnd == 0 {
		return
	}
	ovRun(func() {
		pOvShowWindow.Call(ovIntHwnd, 0)
		pOvShowWindow.Call(ovVeilHwnd, 0)
	})
}

func ovHide() {
	ovMouseMu.Lock()
	ovMouseOn = false
	ovMouseMu.Unlock()
	if ovHwnd == 0 {
		return
	}
	ovRun(func() {
		pOvShowWindow.Call(ovHwnd, 0) // SW_HIDE
		if ovDragHwnd != 0 {
			pOvShowWindow.Call(ovDragHwnd, 0)
		}
		ovPiecesHide("")
	})
}

// O jogo segura o mouse enquanto está em foco, então a janela do overlay não recebe clique.
// Em vez disso, olha o botão esquerdo: se apertou em cima de um botão do overlay, age.
// (o clique também chega ao jogo, mas ali no canto o botão esquerdo não faz nada)
var (
	ovMouseMu sync.Mutex
	ovMouseGW ovGameWin
	ovMouseOn bool

	pOvGetAsyncKeyState = ovU32.NewProc("GetAsyncKeyState")
	pOvGetCursorPos     = ovU32.NewProc("GetCursorPos")
)

func ovMouseWatch() {
	down := false
	for {
		if down {
			time.Sleep(8 * time.Millisecond) // arrastando: acompanha o mouse de perto
		} else {
			time.Sleep(25 * time.Millisecond)
		}
		ovMouseMu.Lock()
		on, gw := ovMouseOn, ovMouseGW
		ovMouseMu.Unlock()
		if !on {
			if down {
				overlay.release() // nunca deixa um arraste preso
			}
			down = false
			continue
		}
		st, _, _ := pOvGetAsyncKeyState.Call(0x01) // VK_LBUTTON
		now := st&0x8000 != 0
		var pt ovPoint
		pOvGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		x, y := int(pt.X)-gw.X, int(pt.Y)-gw.Y
		switch {
		case now && !down:
			if g, ok := ovGameWindow(); ok && g.Front {
				overlay.press(x, y)
			}
		case now && down:
			overlay.dragMove(x, y)
		case !now && down:
			overlay.release()
		}
		down = now
	}
}

// memória de desenho de cada janela, reaproveitada enquanto o tamanho não muda
type ovSurf struct {
	w, h     int
	mem, bmp uintptr
	old      uintptr
	bits     []byte
}

var ovSurfs = map[uintptr]*ovSurf{}

func ovSurface(hwnd, screen uintptr, w, h int) *ovSurf {
	if sf, ok := ovSurfs[hwnd]; ok && sf.w == w && sf.h == h {
		return sf
	}
	if sf, ok := ovSurfs[hwnd]; ok {
		pOvSelectObject.Call(sf.mem, sf.old)
		pOvDeleteObject.Call(sf.bmp)
		pOvDeleteDC.Call(sf.mem)
		delete(ovSurfs, hwnd)
	}
	mem, _, _ := pOvCreateCompatibleDC.Call(screen)
	if mem == 0 {
		return nil
	}
	bh := ovBmpHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bh.Size = uint32(unsafe.Sizeof(bh))
	var bits unsafe.Pointer
	bmp, _, _ := pOvCreateDIBSection.Call(mem, uintptr(unsafe.Pointer(&bh)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		pOvDeleteDC.Call(mem)
		return nil
	}
	old, _, _ := pOvSelectObject.Call(mem, bmp)
	sf := &ovSurf{w: w, h: h, mem: mem, bmp: bmp, old: old, bits: unsafe.Slice((*byte)(bits), w*h*4)}
	ovSurfs[hwnd] = sf
	return sf
}

func ovPaint(hwnd uintptr, gw ovGameWin, img *image.RGBA) { ovPaintA(hwnd, gw, img, 255) }

func ovPaintA(hwnd uintptr, gw ovGameWin, img *image.RGBA, alpha uint8) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	screen, _, _ := pOvGetDC.Call(0)
	if screen == 0 {
		return
	}
	defer pOvReleaseDC.Call(0, screen)
	sf := ovSurface(hwnd, screen, w, h)
	if sf == nil {
		return
	}
	dst, src := sf.bits, img.Pix
	for y := 0; y < h; y++ { // RGBA (já pré-multiplicado) → BGRA
		so, do := y*img.Stride, y*w*4
		row := src[so : so+w*4]
		out := dst[do : do+w*4]
		for i := 0; i < len(row); i += 4 {
			out[i], out[i+1], out[i+2], out[i+3] = row[i+2], row[i+1], row[i], row[i+3]
		}
	}
	mem := sf.mem
	pt := ovPoint{int32(gw.X), int32(gw.Y)}
	sz := ovSize{int32(w), int32(h)}
	var zero ovPoint
	blend := [4]byte{0, 0, alpha, 1} // AC_SRC_OVER, 0, opacidade da janela, AC_SRC_ALPHA
	r, _, e := pOvUpdateLayeredWindow.Call(hwnd, screen, uintptr(unsafe.Pointer(&pt)), uintptr(unsafe.Pointer(&sz)), mem,
		uintptr(unsafe.Pointer(&zero)), 0, uintptr(unsafe.Pointer(&blend)), 2) // ULW_ALPHA
	if r == 0 {
		diag("overlay: UpdateLayeredWindow falhou: %v", e)
	}
	const swpNoMove, swpNoSize, swpNoActivate = 0x2, 0x1, 0x10
	pOvSetWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate) // HWND_TOPMOST
	pOvShowWindow.Call(hwnd, 4)                                                            // SW_SHOWNOACTIVATE
}
