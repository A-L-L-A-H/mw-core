package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/A-L-L-A-H/mw-agyhost/internal/buildinfo"
	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
	"github.com/A-L-L-A-H/mw-agyhost/internal/daemon"
)

func main() {
	if err := config.Migrate(); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	dataDir, err := config.BaseDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "datadir:", err)
		os.Exit(1)
	}
	server := daemon.NewServer(cfg, dataDir)
	fmt.Println("agy-hostd", buildinfo.String(), daemon.PipeName("phase0"))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := daemon.Start(ctx, server); err != nil {
		fmt.Fprintln(os.Stderr, "start:", err)
		os.Exit(1)
	}
	<-ctx.Done()
	_ = daemon.Stop(server)
}
