//go:build !windows

package main

import "image"

type ovGameWin struct {
	X, Y, W, H int
	Front      bool
}

func ovGameWindow() (ovGameWin, bool)                    { return ovGameWin{}, false }
func ovShow(gw ovGameWin, img *image.RGBA, hits []ovHit) {}
func ovHide()                                            {}

func ovDragShow(x, y int, img *image.RGBA) {}
func ovDragMove(x, y int)                  {}
func ovDragHide()                          {}
