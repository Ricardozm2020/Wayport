// Command wayport runs the agent capability gateway.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Ricardozm2020/wayport/internal/adapter"
	"github.com/Ricardozm2020/wayport/internal/adapter/a2a"
	"github.com/Ricardozm2020/wayport/internal/adapter/dify"
	"github.com/Ricardozm2020/wayport/internal/adapter/httpsse"
	"github.com/Ricardozm2020/wayport/internal/catalog"
	"github.com/Ricardozm2020/wayport/internal/config"
	"github.com/Ricardozm2020/wayport/internal/keys"
	"github.com/Ricardozm2020/wayport/internal/server"
	"github.com/Ricardozm2020/wayport/internal/usage"
)

var version = "dev"

func main() {
	cfgPath := flag.String("config", "wayport.yaml", "path to the config file")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(*cfgPath, log); err != nil {
		log.Error("wayport exited", "err", err)
		os.Exit(1)
	}
}

func run(cfgPath string, log *slog.Logger) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	adapters := adapter.NewRegistry(dify.New(), httpsse.New(), a2a.New())
	cat := catalog.New()
	for _, cp := range cfg.Capabilities {
		if _, err := adapters.Get(cp.Adapter); err != nil {
			return fmt.Errorf("capability %q: %w (available: %v)", cp.ID, err, adapters.Names())
		}
		if err := cat.Register(cp); err != nil {
			return err
		}
	}
	ks, err := keys.NewStore(cfg.Consumers)
	if err != nil {
		return err
	}
	srv := &server.Server{
		Catalog: cat, Adapters: adapters, Keys: ks, Usage: usage.NewMemoryStore(0),
		PublicURL: cfg.PublicURL, Log: log,
	}
	if cfg.AdminKeyEnv != "" {
		srv.AdminKey = os.Getenv(cfg.AdminKeyEnv)
	}
	httpSrv := &http.Server{Addr: cfg.Listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdown)
	}()
	log.Info("wayport listening", "addr", cfg.Listen, "capabilities", len(cat.List()), "version", version)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
