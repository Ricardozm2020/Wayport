// Command wayport runs the agent capability gateway.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math/rand"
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
	"github.com/Ricardozm2020/wayport/internal/demo"
	"github.com/Ricardozm2020/wayport/internal/keys"
	"github.com/Ricardozm2020/wayport/internal/server"
	"github.com/Ricardozm2020/wayport/internal/usage"
	"github.com/Ricardozm2020/wayport/internal/webui"
)

var version = "dev"

func main() {
	cfgPath := flag.String("config", "wayport.yaml", "path to the config file")
	showVersion := flag.Bool("version", false, "print version and exit")
	demoMode := flag.Bool("demo", false, "run with mock agents and a week of synthetic traffic (no config needed)")
	listen := flag.String("listen", "", "override the listen address")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(*cfgPath, *demoMode, *listen, log); err != nil {
		log.Error("wayport exited", "err", err)
		os.Exit(1)
	}
}

func run(cfgPath string, demoMode bool, listen string, log *slog.Logger) error {
	var cfg *config.Config
	var err error
	adapters := adapter.NewRegistry(dify.New(), httpsse.New(), a2a.New())
	store := usage.NewMemoryStore(0)
	if demoMode {
		cfg = &config.Config{Listen: ":8080", Capabilities: demo.Capabilities(), Consumers: demo.Consumers()}
		for _, m := range demo.Mocks() {
			adapters.Register(m)
		}
		demo.Seed(store, time.Now(), rand.New(rand.NewSource(42)))
	} else if cfg, err = config.Load(cfgPath); err != nil {
		return err
	}
	if listen != "" {
		cfg.Listen = listen
	}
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
		Catalog: cat, Adapters: adapters, Keys: ks, Usage: store,
		PublicURL: cfg.PublicURL, Log: log, Version: version, UI: webui.Handler(),
	}
	if cfg.AdminKeyEnv != "" {
		srv.AdminKey = os.Getenv(cfg.AdminKeyEnv)
	}
	if demoMode {
		srv.AdminKey = demo.AdminKey
		log.Info("demo mode", "ui", "http://localhost"+cfg.Listen+"/ui/", "admin_key", demo.AdminKey, "consumer_key", demo.ConsumerKey)
	}
	httpSrv := &http.Server{Addr: cfg.Listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	drained := make(chan error, 1)
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		drained <- httpSrv.Shutdown(shutdown)
	}()
	log.Info("wayport listening", "addr", cfg.Listen, "capabilities", len(cat.List()), "version", version)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-drained
}
