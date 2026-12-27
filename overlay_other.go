//go:build !windows

package main

import "image"

type ovGameWin struct {
	X, Y, W, H int
	Front      bool
}

func ovGameWindow() (ovGameWin, bool)                                                    { return ovGameWin{}, false }
func ovShow(gw ovGameWin, img *image.RGBA, panels map[string]image.Rectangle, full bool) {}
func ovHide()                                                                            {}

func ovDragShow(x, y int, img *image.RGBA) {}
func ovDragMove(x, y int)                  {}
func ovDragHide()                          {}

func ovIntroVeil(gw ovGameWin, img *image.RGBA)          {}
func ovIntroFrame(x, y int, img *image.RGBA, veil uint8) {}
func ovIntroHide()                                       {}

type ovClientWin struct {
	X, Y, W, H       int
	Front            bool
	ScreenL, ScreenR int
}

func ovClientWindow() (ovClientWin, bool) { return ovClientWin{}, false }
func ovSelShow(x, y int, img *image.RGBA) {}
func ovSelHide()                          {}
