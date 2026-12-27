//go:build !windows

package main

import (
	"errors"
	"log"
)

var errNoWebView = errors.New("the window only opens on Windows")

func showRunning() bool { return false }

func runWindow(url, icon, dataDir string) error { return errNoWebView }

func openBrowser(string) error { return errNoWebView }

func alert(text string) { log.Print(text) }
