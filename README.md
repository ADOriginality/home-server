# DriveFlix

A private, portable media server that lives entirely on one external drive:
plug the drive into any Windows PC, double click one EXE, and your own DVD
collection is browsable and playable in a browser.

- Full spec and phased plan: [docs/LAUNCH.md](docs/LAUNCH.md)
- Hands-on checks for the real drive and phone: [docs/VERIFY_AT_HOME.md](docs/VERIFY_AT_HOME.md)
- Notes for Claude Code: [CLAUDE.md](CLAUDE.md)

## Status

- Phase 0 (skeleton): Go server with an embedded React page, paths resolved
  relative to the EXE, YAML config, SQLite with migrations, logs on the
  drive, and a workflow that builds and smoke tests the Windows drive package.
- Phase 1 (library): scanner for `Media/Movies` and `Media/Shows` with a
  lenient Jellyfin-style filename parser, ffprobe details, rename detection,
  scheduled rescans, and a library summary on the status page.
- Phase 2 (metadata): TMDB posters, descriptions, cast, episode names,
  cached on the drive, Fix match, 150 day refresh.
- Phase 3 (accounts): admin plus family account, Argon2id, sessions,
  lockout, rate limits, audit log.
- Phase 4 (library UI and player): home rows, browse, search, title pages,
  player with resume, next episode, subtitles, keyboard shortcuts.
- Phase 5 (remote): embedded Tailscale with Funnel, public HTTPS address,
  admin only on the PC or tailnet.
- Phase 6 (downloads): MP4 downloads (iPhone Files, Android, PC), Android
  "Save in app" offline library, installable home screen app.
- Phase 7 (polish): nightly database backups with automatic recovery,
  Safe to unplug, admin dashboard (drive space, watching now, log), browser
  opens on start, tray icon (fyne.io/systray) with Open, remote address,
  Safe to unplug and Quit.

Scope change: media is converted to MP4 (H.264/AAC) with HandBrake before
it goes on the drive, so on-the-fly transcoding (R14) and the built in rip
converter (R17) are not part of v1. See docs/VERIFY_AT_HOME.md, Phase 6.

## Development (no Windows needed)

Requires Go (the version in `go.mod` downloads automatically) and Node 22.

```sh
(cd web && npm ci && npm run build)       # build the UI that gets embedded
go run ./cmd/driveflix --root ./dev-drive # serve http://127.0.0.1:8484
go test ./... && (cd web && npm test)     # all tests
./scripts/build.sh                        # dist/drive/DriveFlix/DriveFlix.exe
```

For UI work, run the Go server as above and `cd web && npm run dev` in a
second terminal; Vite proxies `/api` to the Go server.

## Releases

Every push builds and tests on `windows-latest`, adds a pinned ffmpeg build,
zips the drive folder and smoke tests it under two drive letters. Pushes to
`main` also publish `DriveFlix-drive.zip` on the Releases page.
