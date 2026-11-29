// Command driveflix is the portable media server. It runs entirely from the
// folder that holds the executable (or --root in development).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	stdlog "log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/adoriginality/home-server/internal/api"
	"github.com/adoriginality/home-server/internal/auth"
	"github.com/adoriginality/home-server/internal/config"
	"github.com/adoriginality/home-server/internal/db"
	"github.com/adoriginality/home-server/internal/library"
	"github.com/adoriginality/home-server/internal/logging"
	"github.com/adoriginality/home-server/internal/metadata"
	"github.com/adoriginality/home-server/internal/remote"
	"github.com/adoriginality/home-server/internal/server"
	"github.com/adoriginality/home-server/internal/update"
	"github.com/adoriginality/home-server/web"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

// stopRequests receives "quit" or "unplug" from the admin page or tray.
var stopRequests = make(chan string, 1)

func requestStop(reason string) {
	select {
	case stopRequests <- reason:
	default:
	}
}

// trayInfo is what the tray menu needs from the running server.
type trayInfo struct {
	localURL string
	remote   func() remote.Status
}

var trayState atomic.Pointer[trayInfo]

func main() {
	args := os.Args[1:]
	serve := func() (string, error) {
		var console io.Writer
		if hasConsole() {
			console = os.Stdout
		}
		return run(args, console)
	}
	var (
		reason string
		err    error
		used   bool
	)
	if !slices.Contains(args, "--no-tray") && !slices.Contains(args, "-no-tray") &&
		!slices.Contains(args, "--version") && !slices.Contains(args, "-version") {
		reason, err, used = runWithTray(serve)
	}
	if !used {
		reason, err = serve()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "DriveFlix could not start:", err)
		showMessage("DriveFlix could not start", err.Error(), true)
		os.Exit(1)
	}
	if reason == "update" {
		finishUpdate()
		return
	}
	if reason == "unplug" {
		showMessage("DriveFlix", "DriveFlix has stopped and saved everything. It is now safe to unplug the drive.", false)
	}
}

func run(args []string, console io.Writer) (stopReason string, err error) {
	fs := flag.NewFlagSet("driveflix", flag.ContinueOnError)
	rootFlag := fs.String("root", "", "drive root folder (default: the folder holding this program)")
	portFlag := fs.Int("port", 0, "override server.port from the config file")
	showVersion := fs.Bool("version", false, "print version and exit")
	noBrowser := fs.Bool("no-browser", false, "do not open the browser at startup")
	fs.Bool("no-tray", false, "run without the Windows tray icon")
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if *showVersion {
		fmt.Fprintln(console, "DriveFlix", version)
		return "", nil
	}

	started := time.Now()
	root, err := config.ResolveRoot(*rootFlag)
	if err != nil {
		return "", err
	}
	paths := config.NewPaths(root)
	if err := os.MkdirAll(paths.ConfigDir, 0o755); err != nil {
		return "", fmt.Errorf("create config folder: %w", err)
	}
	cfg, created, err := config.Load(paths.ConfigFile)
	if err != nil {
		return "", err
	}
	if *portFlag != 0 {
		cfg.Server.Port = *portFlag
		if err := cfg.Validate(); err != nil {
			return "", err
		}
	}
	if err := paths.EnsureLayout(&cfg); err != nil {
		return "", err
	}

	log, logCloser, err := logging.Setup(paths.Logs, cfg.Log.Level, console)
	if err != nil {
		return "", err
	}
	defer logCloser.Close()
	// Libraries that use the standard logger (Tailscale) write into our
	// log at debug level instead of the console.
	stdlog.SetFlags(0)
	stdlog.SetOutput(slogWriter{log})
	log.Info("starting DriveFlix", "version", version, "root", paths.Root)
	if created {
		log.Info("created default config", "file", paths.ConfigFile)
	}

	if err := paths.ResetTranscode(); err != nil {
		log.Warn("could not clear old transcode files", "err", err)
	}

	ctx := context.Background()
	database, recoveredFrom, err := openDatabase(ctx, paths, log)
	if err != nil {
		return "", err
	}
	defer func() {
		if err := database.Close(); err != nil {
			log.Error("closing database", "err", err)
		} else {
			log.Info("database closed cleanly")
		}
	}()
	applied, err := database.Migrate(ctx)
	if err != nil {
		return "", err
	}
	if len(applied) > 0 {
		log.Info("applied database migrations", "versions", applied)
	}

	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := os.Stat(paths.Tool(tool)); err != nil {
			log.Warn("bundled tool missing; playback features will be limited", "tool", tool, "expected", paths.Tool(tool))
		}
	}

	// appCtx stops background work (library scans) on shutdown.
	appCtx, stopBackground := context.WithCancel(context.Background())
	defer stopBackground()

	prober := library.FFprobe{}
	if _, err := os.Stat(paths.Tool("ffprobe")); err == nil {
		prober.Path = paths.Tool("ffprobe")
	}
	scanner := &library.Scanner{
		DB:          database,
		Paths:       paths,
		Movies:      cfg.Library.Movies,
		Shows:       cfg.Library.Shows,
		Videos:      cfg.Library.Videos,
		Prober:      prober,
		Log:         log,
		Concurrency: 2,
	}
	meta := &metadata.Worker{DB: database, Paths: paths, Client: metadata.NewClient(cfg.TMDB.APIKey), Log: log}
	if !meta.Enabled() {
		log.Info("no TMDB API key in config; posters and descriptions are off (frame grabs are used instead)")
	}
	thumbs := &library.Thumbnailer{S: scanner}
	saver := &library.SaverCopier{S: scanner}
	saver.Off.Store(!cfg.DataSaver.Copies)
	saver.RemoteOnly.Store(cfg.DataSaver.RemoteOnly)
	if _, err := os.Stat(paths.Tool("ffmpeg")); err == nil {
		thumbs.FFmpeg = paths.Tool("ffmpeg")
		saver.FFmpeg = paths.Tool("ffmpeg")
	}
	// After every scan: grab frames from new videos for tiles, then fetch
	// TMDB posters and descriptions for new or stale titles.
	scanner.AfterScan = func(ctx context.Context) {
		if _, err := thumbs.Run(ctx); err != nil && ctx.Err() == nil {
			log.Warn("thumbnails", "err", err)
		}
		if meta.Enabled() {
			if _, err := meta.StartJob(ctx); err != nil && !errors.Is(err, metadata.ErrBusy) {
				log.Warn("could not start metadata update", "err", err)
			}
		}
		// Small copies for mobile data run last, slowly, in the background.
		saver.Start(appCtx)
	}
	defer meta.Wait()
	defer saver.Wait()
	if err := scanner.MarkInterrupted(ctx); err != nil {
		log.Warn("could not tidy old jobs", "err", err)
	}
	// Wait for a running scan to stop before the deferred database close.
	defer scanner.Wait()
	defer stopBackground()

	auditFile, err := os.OpenFile(filepath.Join(paths.Logs, "auth.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return "", fmt.Errorf("open auth log: %w", err)
	}
	defer auditFile.Close()
	authSvc := auth.NewService(database, log, auditFile)
	mediaKey, err := auth.LoadOrCreateKey(filepath.Join(paths.ConfigDir, "media.key"))
	if err != nil {
		return "", err
	}
	if _, err := database.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`,
		time.Now().UTC().Format(time.RFC3339)); err != nil {
		log.Warn("could not prune old sessions", "err", err)
	}
	if need, _ := authSvc.SetupNeeded(ctx); need {
		log.Info("first run: open DriveFlix in a browser on this computer to create the admin account")
	}

	// Self update: look for new releases; install only when the admin asks.
	exe := update.ExePath()
	updater := &update.Manager{Version: version, Exe: exe, Repo: cfg.Update.Repo, APIBase: cfg.Update.APIURL,
		Log: func(msg string, args ...any) { log.Warn(msg, args...) }}
	update.CleanUp(exe)
	if note := readRollbackNote(paths.Data); note != "" {
		log.Warn(note)
		updater.NoteRollback(note)
	}
	updateHandoff.exe, updateHandoff.args, updateHandoff.port = exe, args, cfg.Server.Port
	updateHandoff.dataDir, updateHandoff.previous = paths.Data, version
	if cfg.Update.AutoCheck && updater.Status().Supported {
		go runUpdateChecks(appCtx, updater)
	}

	rc := &remoteCtl{ctx: appCtx, paths: paths, cfg: cfg.Remote, log: log}
	defer rc.stop()

	handler := server.New(server.Options{
		Log: log,
		API: api.Deps{
			Version: version, Started: started, DB: database, Paths: paths,
			Library: scanner, Metadata: meta, AppCtx: appCtx, Saver: saver, Log: log, Update: updater,
			Auth: authSvc, Signer: auth.NewSigner(mediaKey), Remote: rc,
			RecoveredFrom: recoveredFrom,
			Config:        cfg,
			Shutdown:      requestStop,
		},
		UI: web.Dist(),
	})

	host := "127.0.0.1"
	if cfg.Server.BindLAN {
		host = "" // all interfaces
	}
	addr := net.JoinHostPort(host, strconv.Itoa(cfg.Server.Port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", fmt.Errorf("listen on %s (is DriveFlix already running, or is the port in use?): %w", addr, err)
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()
	log.Info("DriveFlix is ready",
		"url", fmt.Sprintf("http://127.0.0.1:%d", cfg.Server.Port),
		"lan", cfg.Server.BindLAN,
		"startup_ms", time.Since(started).Milliseconds())

	// Remote access (Tailscale Funnel), if turned on.
	rc.handler = handler
	rc.start()
	trayState.Store(&trayInfo{localURL: fmt.Sprintf("http://127.0.0.1:%d/", cfg.Server.Port), remote: rc.Status})

	// Scan in the background so startup stays fast on big libraries.
	scanner.RunScheduled(appCtx, time.Duration(cfg.Library.RescanMinutes)*time.Minute)
	// Nightly database copy in data/backups (keeps 7).
	go runBackups(appCtx, database, paths, log)

	if !*noBrowser {
		openBrowser(fmt.Sprintf("http://127.0.0.1:%d/", cfg.Server.Port))
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case sig := <-stop:
		log.Info("shutting down", "signal", sig.String())
	case stopReason = <-stopRequests:
		log.Info("shutting down", "requested", stopReason)
		if stopReason == "update" {
			updateHandoff.want = updater.Status().Latest
		}
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return "", err
		}
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Warn("forced shutdown", "err", err)
	}
	return stopReason, nil
}

// openDatabase opens the database, restoring the newest good backup if the
// file is damaged (for example after the drive was pulled out mid write).
func openDatabase(ctx context.Context, paths config.Paths, log *slog.Logger) (*db.DB, string, error) {
	d, err := db.Open(paths.DB)
	if err == nil {
		if err = d.IntegrityCheck(ctx); err == nil {
			return d, "", nil
		}
		d.DB.Close()
	}
	log.Error("database is damaged; restoring the newest backup", "err", err)
	used, rerr := db.Recover(ctx, paths.DB, paths.Backups, time.Now())
	if rerr != nil {
		return nil, "", fmt.Errorf("database is damaged and restoring a backup failed: %w", rerr)
	}
	if used == "" {
		return nil, "", fmt.Errorf("the database file %s is damaged and there is no backup yet: %w", paths.DB, err)
	}
	d, err = db.Open(paths.DB)
	if err != nil {
		return nil, "", err
	}
	log.Warn("database restored from backup", "backup", filepath.Base(used))
	return d, filepath.Base(used), nil
}

// runBackups copies the database when the last copy is a day old.
func runBackups(ctx context.Context, d *db.DB, paths config.Paths, log *slog.Logger) {
	check := func() {
		if time.Since(db.LastBackup(paths.Backups)) < 24*time.Hour {
			return
		}
		if p, err := d.Backup(ctx, paths.Backups, time.Now()); err != nil {
			log.Warn("database backup failed", "err", err)
		} else {
			log.Info("database backed up", "file", filepath.Base(p))
		}
	}
	check()
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			check()
		}
	}
}

// slogWriter adapts the standard logger to slog at debug level.
type slogWriter struct{ l *slog.Logger }

func (w slogWriter) Write(p []byte) (int, error) {
	w.l.Debug(strings.TrimSpace(string(p)))
	return len(p), nil
}
