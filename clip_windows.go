//go:build windows

package main

// Copiar o card da partida: põe a imagem direto na área de transferência do Windows
// (PNG e bitmap), sem depender da permissão de área de transferência do navegador.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	clU32             = syscall.NewLazyDLL("user32.dll")
	clK32             = syscall.NewLazyDLL("kernel32.dll")
	pClOpen           = clU32.NewProc("OpenClipboard")
	pClClose          = clU32.NewProc("CloseClipboard")
	pClEmpty          = clU32.NewProc("EmptyClipboard")
	pClSet            = clU32.NewProc("SetClipboardData")
	pClRegisterFormat = clU32.NewProc("RegisterClipboardFormatW")
	pClGlobalAlloc    = clK32.NewProc("GlobalAlloc")
	pClGlobalLock     = clK32.NewProc("GlobalLock")
	pClGlobalUnlock   = clK32.NewProc("GlobalUnlock")
	pClGlobalFree     = clK32.NewProc("GlobalFree")
	pClMove           = clK32.NewProc("RtlMoveMemory")
)

func clipGlobal(b []byte) (uintptr, error) {
	h, _, err := pClGlobalAlloc.Call(0x0002, uintptr(len(b))) // GMEM_MOVEABLE
	if h == 0 {
		return 0, err
	}
	p, _, err := pClGlobalLock.Call(h)
	if p == 0 {
		pClGlobalFree.Call(h)
		return 0, err
	}
	pClMove.Call(p, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	pClGlobalUnlock.Call(h)
	return h, nil
}

func copyImage(pngBytes []byte) error {
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return errors.New("imagem inválida")
	}
	r := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, r.Min, draw.Src)
	w, h := r.Dx(), r.Dy()
	// CF_DIB: cabeçalho de 40 bytes + pixels BGRA de baixo pra cima
	dib := make([]byte, 40+w*h*4)
	le := binary.LittleEndian
	le.PutUint32(dib[0:], 40)
	le.PutUint32(dib[4:], uint32(w))
	le.PutUint32(dib[8:], uint32(h))
	le.PutUint16(dib[12:], 1)
	le.PutUint16(dib[14:], 32)
	le.PutUint32(dib[20:], uint32(w*h*4))
	for y := 0; y < h; y++ {
		src := rgba.Pix[y*rgba.Stride : y*rgba.Stride+w*4]
		dst := dib[40+(h-1-y)*w*4:]
		for x := 0; x < w; x++ {
			dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = src[x*4+2], src[x*4+1], src[x*4], 255
		}
	}
	ok := false
	for i := 0; i < 10; i++ {
		if r, _, _ := pClOpen.Call(0); r != 0 {
			ok = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ok {
		return errors.New("a área de transferência está ocupada, tente de novo")
	}
	defer pClClose.Call()
	pClEmpty.Call()
	if hd, err := clipGlobal(dib); err == nil {
		if r, _, _ := pClSet.Call(8, hd); r == 0 { // CF_DIB
			pClGlobalFree.Call(hd)
			return errors.New("não deu pra copiar a imagem")
		}
	} else {
		return err
	}
	name, _ := syscall.UTF16PtrFromString("PNG")
	if f, _, _ := pClRegisterFormat.Call(uintptr(unsafe.Pointer(name))); f != 0 {
		if hp, err := clipGlobal(pngBytes); err == nil {
			if r, _, _ := pClSet.Call(f, hp); r == 0 {
				pClGlobalFree.Call(hp)
			}
		}
	}
	return nil
}

func downloadsDir() string {
	if p, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0); err == nil && p != "" {
		return p
	}
	return ""
}

func revealFile(p string) { exec.Command("explorer", "/select,", p).Start() }
