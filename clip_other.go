//go:build !windows

package main

import "errors"

func copyImage(pngBytes []byte) error { return errors.New("só no Windows") }
func downloadsDir() string            { return "" }
func revealFile(p string)             {}
