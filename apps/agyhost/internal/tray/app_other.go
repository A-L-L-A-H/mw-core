//go:build !windows

// Package tray implements the AGY Host notification-area shell.
//
// On non-Windows platforms the native notification area is unavailable, so
// this file provides a no-op implementation that still exposes the same
// Menu/Badge API as the Windows shell. The local WebHost URL is printed so
// the UI remains reachable during development and CI runs.
package tray

import (
	"context"
	"fmt"
	"sync"

	"github.com/A-L-L-A-H/mw-agyhost/internal/discovery"
)

// App is the no-op notification-area shell used on non-Windows platforms.
type App struct {
	webAddr string
	radar   *discovery.Radar

	menu *Menu

	mu     sync.Mutex
	badgeM sync.Mutex
	badge  Badge
}

// New creates the tray application shell bound to the local WebHost address.
func New(webAddr string, radar *discovery.Radar) *App {
	return &App{
		webAddr: webAddr,
		radar:   radar,
		menu:    NewMenu(),
		badge:   Healthy(),
	}
}

// Menu exposes the platform-neutral context menu model.
func (a *App) Menu() *Menu { return a.menu }

// Badge returns the current status badge.
func (a *App) Badge() Badge {
	a.badgeM.Lock()
	defer a.badgeM.Unlock()
	return a.badge
}

// SetBadge updates the status badge. No native icon exists on this platform,
// so the change is recorded only.
func (a *App) SetBadge(b Badge) {
	a.badgeM.Lock()
	a.badge = b
	a.badgeM.Unlock()
}

// SetAction registers the callback invoked when the named menu action fires.
func (a *App) SetAction(action string, fn ActionFunc) {
	a.menu.SetAction(action, fn)
}

// OpenURL prints the URL (no-op on non-Windows).
func (a *App) OpenURL(url string) {
	fmt.Println("OpenURL:", url)
}

// Run performs the discovery scan and blocks until the context is cancelled.
func (a *App) Run(ctx context.Context) error {
	if a.radar != nil {
		a.radar.ScanOnce()
	}
	fmt.Println("AGY Host UI:", a.webAddr+"/chat")
	<-ctx.Done()
	return nil
}
