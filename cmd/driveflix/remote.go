package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/adoriginality/home-server/internal/config"
	"github.com/adoriginality/home-server/internal/remote"
)

// remoteCtl owns the Tailscale node's lifecycle and its settings.
type remoteCtl struct {
	mu      sync.Mutex
	ctx     context.Context
	paths   config.Paths
	cfg     config.RemoteConfig
	log     *slog.Logger
	handler http.Handler
	svc     *remote.Service
}

func (c *remoteCtl) Status() remote.Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.svc == nil {
		return remote.Status{Enabled: c.cfg.Enabled, State: "off", Hostname: c.cfg.Hostname}
	}
	return c.svc.Status()
}

func (c *remoteCtl) Configure(enabled bool, authKey string) error {
	authKey = strings.TrimSpace(authKey)
	if authKey != "" && !strings.HasPrefix(authKey, "tskey-") {
		return errors.New("that does not look like a Tailscale auth key (they start with tskey-)")
	}
	saved, err := config.Update(c.paths.ConfigFile, func(cfg *config.Config) {
		cfg.Remote.Enabled = enabled
		if authKey != "" {
			cfg.Remote.AuthKey = authKey
		}
	})
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.cfg = saved.Remote
	c.mu.Unlock()
	c.stop()
	if enabled {
		c.start()
	}
	return nil
}

func (c *remoteCtl) start() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.svc != nil || !c.cfg.Enabled {
		return
	}
	host := c.cfg.Hostname
	if host == "" {
		host = "driveflix"
	}
	c.svc = &remote.Service{
		Dir:      c.paths.Tailscale,
		Hostname: host,
		AuthKey:  c.cfg.AuthKey,
		Log:      c.log,
		Full:     c.handler,
		Public:   remote.PublicHandler(c.handler),
	}
	c.svc.Start(c.ctx)
}

func (c *remoteCtl) stop() {
	c.mu.Lock()
	svc := c.svc
	c.svc = nil
	c.mu.Unlock()
	if svc != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		svc.Stop(ctx)
	}
}
