# CLAUDE.md — DriveFlix

Portable personal media server. One Windows EXE that runs entirely from an
external drive, serves a Netflix-style web UI, streams remotely over an
embedded Tailscale node, and lets 2 users download MP4s for offline viewing.
Full spec: docs/LAUNCH.md. Read it before starting any phase.

## Stack
- Go 1.27+ (pinned in go.mod), chi, CGO_ENABLED=0, target windows/amd64 (also builds on linux for tests)
- SQLite via modernc.org/sqlite, WAL mode, numbered SQL migrations embedded
- YAML config via gopkg.in/yaml.v3; logging via stdlib log/slog
- Web: React + Vite + TypeScript + Tailwind in /web, built output embedded with go:embed
- Player: native <video> (direct play of MP4)
- ffmpeg/ffprobe called as external processes from ./bin relative to the EXE
- Remote: tailscale.com/tsnet, ListenFunnel for the public player (no app for viewers), admin on tailnet/localhost only, state dir ./data/tailscale
- Auth: argon2id (m=19456 KiB, t=2, p=1), session cookies, signed media URLs
- Tray: fyne.io/systray (Windows only; EXE built with -H windowsgui)
- Scope: media is converted to MP4 (H.264/AAC) with HandBrake before it goes
  on the drive; no live transcoding (R14) or built in rip converter (R17)

## Layout
/cmd/driveflix      main package
/internal/config    paths (relative to os.Executable), YAML config
/internal/db        migrations, queries
/internal/logging   slog setup, writes to data/logs
/internal/server    HTTP server, router, middleware, embedded UI
/internal/library   scanner, filename parser, ffprobe
/internal/metadata  TMDB client, image cache
/internal/auth      users, sessions, rate limit, lockout
/internal/stream    direct play, HLS sessions, encoder detection
/internal/download  downloads, mobile copies
/internal/remote    tsnet
/internal/update    self update from GitHub releases
/internal/api       HTTP handlers, /api/v1
/web                frontend (web/embed.go embeds web/dist)
/dist/drive         assembled drive folder for release
/dev-drive          stand-in drive root for cloud development

## How the pieces fit
- One sign in (users) has up to 6 profiles (internal/auth/profiles.go). The
  session remembers the chosen profile; library.Viewer carries it. Progress,
  My List and screen time are per profile; kids rules for titles are per
  account (kids_titles). Kids filtering is always done in SQL on the server.
- Media tokens (stream/download) are signed for a profile id.
- Data saver copies live in data/saver (internal/library/saver.go); the
  player picks the source (web/src/player.ts pickSource), the server can
  force it away from home (data_saver.remote_only).
- Streaming (internal/api/streaming.go): 1 MB read ahead from the drive,
  pacing for viewers away from home, and a 20 second memory of checked
  stream links that any non GET request clears.
- Page changes (web/src/router.tsx): phones animate only <main> (.page-move,
  direction from pageMotion) so the bars never move; wide screens with a
  mouse use the View Transitions API (poster grows into the title page).
  Back restores the scroll position with no animation. Every animation
  honors prefers-reduced-motion.
- A scan never deletes entries under a folder it could not read.
- Updates (internal/update, cmd/driveflix/update.go): the admin presses
  Update now; the EXE downloads DriveFlix.exe from the latest GitHub release,
  checks its SHA-256, swaps it in (old one kept as .old), and the old process
  starts the new one and puts the old one back if it does not answer. Never
  installs by itself. Needs a public repository.
- Pages remember their last answer in memory (web/src/cache.ts) so going back
  is instant; forgetAll() runs on sign in, sign out and profile change.
- The player (web/src/pages/PlayerPage.tsx) is one long lived screen: next
  episode swaps the video inside it. Pure decisions live in player.ts with tests.

## Rules
- Never write outside the EXE's folder. No registry, no AppData, no installers.
- Store every media path relative to the drive root (forward slashes).
- Every file-serving handler must resolve and verify the path stays inside Media/ or data/
  (use config.SafeJoin).
- Work one phase at a time from docs/LAUNCH.md "Phased build plan". Finish its gate,
  run `go test ./...` and `npm test`, then stop and summarize for Anthony.
- Add every check that needs the real drive or a phone to docs/VERIFY_AT_HOME.md.
- Ask before adding any dependency not listed above.
- Keep the EXE (without ffmpeg) under 50 MB.
- No em dashes in UI copy or docs written for Anthony.

## Commands
- Build:  ./scripts/build.sh   (web build, then go build -o dist/drive/DriveFlix/DriveFlix.exe)
- Test:   go test ./... && (cd web && npm test)
- Run dev: (cd web && npm run build) && go run ./cmd/driveflix --root ./dev-drive
- Release: push to main; .github/workflows/release.yml builds on windows-latest and publishes DriveFlix-drive.zip
- Built entirely in Claude Code cloud: no local checkout; real drive checks go in docs/VERIFY_AT_HOME.md
