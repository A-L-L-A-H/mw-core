package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/A-L-L-A-H/mw-agyhost/internal/buildinfo"
	"github.com/A-L-L-A-H/mw-agyhost/internal/chat"
	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
	"github.com/A-L-L-A-H/mw-agyhost/internal/daemon"
	"github.com/A-L-L-A-H/mw-agyhost/internal/discovery"
	"github.com/A-L-L-A-H/mw-agyhost/internal/instance"
	"github.com/A-L-L-A-H/mw-agyhost/internal/taskos"
	"github.com/A-L-L-A-H/mw-agyhost/internal/tray"
	"github.com/A-L-L-A-H/mw-agyhost/internal/webhost"
)

type productionHost struct {
	daemon *daemon.Server
	web    *webhost.Server
	radar  *discovery.Radar
}

func newProductionHost(cfg config.Config, dataDir string) (*productionHost, error) {
	if dataDir == "" {
		dataDir = cfg.Host.DataDir
	}
	if dataDir == "" {
		return nil, errors.New("daemon state unavailable: missing data directory")
	}
	info, err := os.Stat(dataDir)
	if err != nil {
		return nil, fmt.Errorf("daemon state unavailable: %w", err)
	}
	if !info.IsDir() {
		return nil, errors.New("daemon state unavailable: data directory is not a directory")
	}

	d := daemon.NewServer(cfg, dataDir)
	if d == nil {
		return nil, errors.New("daemon state unavailable: daemon not initialized")
	}

	radar := d.Radar()
	if radar == nil {
		return nil, errors.New("daemon state unavailable: discovery state missing")
	}
	_ = radar.Load()
	radar.ScanOnce()

	ui := webhost.New(chat.NewClient(), radar, taskos.NewClient(""), d.Approvals(), dataDir, d)
	return &productionHost{daemon: d, web: ui, radar: radar}, nil
}

// run acquires the single-instance slot and returns the release function.
//
// It is split out of main so the behaviour can be exercised in a test without
// starting the daemon, the WebHost or the tray.
func run() (release func(), err error) {
	return runWithName(instance.DefaultName)
}

// runWithName is the testable core of run. A distinct name keeps tests away
// from the real production slot, so they cannot be blocked by (or block) a
// running agy-host.exe.
func runWithName(name string) (release func(), err error) {
	guard, err := instance.Acquire(name)
	if err != nil {
		return nil, err
	}
	return guard.Release, nil
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// Claim the single-instance slot before anything else is started, so a
	// second launch cannot add a second tray icon or race the first one for
	// the WebHost port. The slot is taken before the daemon and the WebHost
	// come up, and it is released when this process exits. Later os.Exit calls
	// bypass deferred cleanup, but the OS closes this process's handles on
	// exit, so the named mutex slot is still reclaimed.
	release, err := run()
	if err != nil {
		if errors.Is(err, instance.ErrAlreadyRunning) {
			fmt.Println("agy-host is already running")
			os.Exit(0)
		}
		fmt.Fprintln(os.Stderr, "single-instance guard:", err)
		os.Exit(1)
	}
	defer release()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	if err := config.Migrate(); err != nil {
		fmt.Fprintln(os.Stderr, "config migrate:", err)
		os.Exit(1)
	}
	dataDir, err := config.BaseDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "daemon state:", err)
		os.Exit(1)
	}

	host, err := newProductionHost(cfg, dataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := host.daemon.Start(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "daemon:", err)
		os.Exit(1)
	}
	defer func() {
		if err := host.web.Stop(); err != nil {
			fmt.Fprintln(os.Stderr, "webhost stop:", err)
		}
		if err := host.daemon.Stop(); err != nil {
			fmt.Fprintln(os.Stderr, "daemon stop:", err)
		}
	}()

	if err := host.web.Start(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "webhost:", err)
		os.Exit(1)
	}

	fmt.Println("agy-host", buildinfo.String(), "UI:", host.web.Addr())
	app := tray.New(host.web.Addr(), host.radar)

	trayActions := map[string]func(){
		tray.ActionChat:         func() { app.OpenURL(host.web.Addr() + "/chat") },
		tray.ActionIntegrations: func() { app.OpenURL(host.web.Addr() + "/integrations") },
		tray.ActionApprovals:    func() { app.OpenURL(host.web.Addr() + "/approvals") },
		tray.ActionReport:       func() { app.OpenURL(host.web.Addr() + "/report") },
		tray.ActionSettings:     func() { app.OpenURL(host.web.Addr() + "/settings") },
		tray.ActionDoctor:       func() { app.OpenURL(host.web.Addr() + "/doctor") },
		tray.ActionQuit:         cancel,
	}
	for _, action := range app.Menu().Actions() {
		if fn := trayActions[action]; fn != nil {
			app.SetAction(action, fn)
		}
	}

	if err := app.Run(ctx); err != nil {
		// Tray/notification-area initialisation failure (for example
		// Shell_NotifyIconW(NIM_ADD) failing in a headless or restricted
		// session) must not take down the whole host: the local Web UI is
		// still reachable and usable without a tray icon. Log the tray error
		// and keep running until the context is cancelled, or stdin is closed
		// (EOF) so a headless launch remains quittable without a tray menu.
		fmt.Fprintln(os.Stderr, "tray (non-fatal):", err)
		go func() {
			// Drain stdin until EOF, then cancel so main() can return.
			buf := make([]byte, 4096)
			for {
				if _, err := os.Stdin.Read(buf); err != nil {
					cancel()
					return
				}
			}
		}()
		<-ctx.Done()
	}
}
