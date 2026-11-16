# Portable Media Server: Claude Code Project Launch Doc

Nov 15, 2026 · @Anthony

## Project vision

Build a private, Plex style media server that lives entirely on one external drive: plug the drive into any Windows PC, double click one EXE, and a personal Netflix for Anthony's own DVD collection is running and reachable from anywhere.

What the recording asked for, in order:

- **Self contained on the drive.** The EXE, every dependency, the database, posters and all media live on the external (terabyte class) drive. Unplug it, plug it into another computer, and it runs the same way with nothing installed on the host.
- **Movies and shows, organized and good looking.** A library browsed like Netflix: posters, seasons and episodes, categories, not a file list.
- **Web player, reachable from anywhere.** Watch in a browser on any device, at home or away, as long as there is an internet connection.
- **Downloads for offline viewing.** Pull a movie or episode down to a phone, laptop or other device and watch it with no connection.
- **Locked down, lightly.** Username and password login, very light user management (Anthony plus one family member), and brute force protection. Not public facing, so no enterprise security, but no open doors either.
- **Source material.** Movies and shows ripped from DVDs Anthony already owns, stored on the drive.

The working name used through this doc is **DriveFlix**; rename it anytime.

**Users:** 2 (admin plus one family viewer). **Host OS:** Windows 10/11 x64. **Concurrent streams to design for:** 2.

## Requirements

Version 1 is done when every **Must** below passes; **Should** items land in v1 if time allows; **Later** items are parked.

| ID | Requirement | Priority |
| --- | --- | --- |
| R1 | Runs from one EXE on the external drive; no installer, no admin rights, nothing written outside the drive (except the Windows firewall rule prompt) | Must |
| R2 | All paths resolved relative to the EXE so the drive letter can change (E:, F:, etc.) | Must |
| R3 | Bundles ffmpeg/ffprobe and every runtime on the drive; works on a clean Windows 10/11 x64 PC | Must |
| R4 | Scans Movies and Shows folders, groups episodes into seasons, detects new files on rescan | Must |
| R5 | Pulls posters, backdrops, descriptions, year, rating and cast from TMDB, cached on the drive so it works offline afterward | Must |
| R6 | Browser based player with resume position, next episode, subtitles, keyboard shortcuts | Must |
| R7 | Plays on Chrome, Edge, Firefox and iOS/Android Safari/Chrome without plugins | Must |
| R8 | Per user Continue Watching and watched state | Must |
| R9 | Download button per movie/episode that saves a playable MP4 to the device | Must |
| R10 | Login with username and password; admin can add, disable or reset the second user | Must |
| R11 | Brute force protection: rate limiting plus temporary lockout | Must |
| R12 | HTTPS for all remote access | Must |
| R13 | Reachable from outside the home network without exposing the PC directly to the internet | Must |
| R14 | On the fly transcoding when a device cannot play the stored file, with GPU acceleration when available | Should |
| R15 | Installable as a PWA (home screen icon, offline downloads library inside the app) | Should |
| R16 | Tray icon with Start/Stop/Open Dashboard and a status page showing the remote URL | Should |
| R17 | Built in tool to convert raw DVD rips to the house format (see Media pipeline) | Should |
| R18 | Collections, genres, search, Recently Added row | Should |
| R19 | Native TV apps (Roku, Fire TV), Chromecast | Later |
| R20 | Multi drive libraries, macOS/Linux builds | Later |

Non functional targets: start to ready in under 10 seconds on a 2,000 title library; first frame within 3 seconds on direct play; idle RAM under 150 MB; the whole app (minus media and ffmpeg) under 50 MB.

## Build vs. reuse

Build custom, but borrow Jellyfin's conventions: Plex now charges for exactly the feature Anthony wants (remote streaming), and Jellyfin, while free, is not truly drive portable out of the box.

| Option | Remote streaming cost | Portable from one drive | Fit |
| --- | --- | --- | --- |
| [Plex](https://www.plex.tv/zh/blog/important-2025-plex-updates/) | Plex Pass or Remote Watch Pass required since April 29, 2025 (Remote Watch Pass from $1.99/month); enforcement began late 2025 ([Privacy Guides](https://www.privacyguides.org/news/2025/11/26/plex-begins-enforcing-new-restrictions-on-remote-streaming-this-week/)) | No: installer, Plex account sign in, data in AppData | Poor |
| [Jellyfin](https://forum.jellyfin.org/printthread.php?tid=8408) (free, open source) | Free | Partly: a portable Windows build exists, but data defaults to %LOCALAPPDATA% unless launched with `--datadir`, and the .NET server plus web client is large | Good fallback |
| Emby | Premiere subscription for most features | No | Poor |
| **DriveFlix (custom)** | Free | Yes, by design: one EXE, relative paths, everything on the drive | Best fit, more work |

Why custom wins here: Anthony's spec is narrow (2 users, Windows, one drive, browser only), so a purpose built app can be far smaller, start in seconds, and stay simple to secure. It is also a solid Claude Code project.

Fallback if the build stalls: Jellyfin portable launched from a `.bat` on the drive with `--datadir` and `--ffmpeg` pointed at drive folders, fronted by the same remote access setup in this doc. Keep folder naming Jellyfin compatible (see Media pipeline) so switching costs nothing.

## Architecture and tech stack

Write the server in Go and compile it to one `DriveFlix.exe` with the web UI embedded inside it; ship ffmpeg beside it in a `bin` folder. Go is the only mainstream option that gives a single static Windows binary with no runtime to install, cross compiled from any machine.

| Layer | Choice | Why |
| --- | --- | --- |
| Server | Go 1.24+, `net/http` + chi router, `CGO_ENABLED=0` | One static EXE, fast startup, low RAM, no .NET/Node/Python on the host |
| Database | SQLite via [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite@v1.15.4) (pure Go, windows/amd64 supported since v1.14) in WAL mode | No C compiler, no DB server; one `.db` file on the drive |
| Web UI | React + Vite + TypeScript, built to static files and baked into the EXE with Go `embed` | One artifact to copy; UI version always matches server |
| Player | hls.js + native `<video>` | Direct play for MP4, HLS fallback when transcoding; iOS Safari plays HLS natively |
| Media tools | ffmpeg + ffprobe, Windows x64 static build from [BtbN/FFmpeg-Builds](https://github.com/btbn/ffmpeg-builds) (about 160 MB unzipped, GPL variant for x264) | Probing, transcoding, thumbnails, subtitle extraction; Windows 10 22H2+ |
| Metadata | TMDB API v3 | Posters, descriptions, cast; free for personal use with attribution |
| Tray | `getlantern/systray` (or `fyne.io/systray`) | Start/Stop/Open buttons without a console window |
| Remote access | Tailscale Funnel via embedded tsnet; own domain later, see Remote access | No router port forwarding |

**Core components inside the EXE:**

1. **Bootstrap:** finds its own folder (`os.Executable`), loads `config/driveflix.yaml`, opens the DB, runs migrations, checks `bin/ffmpeg.exe` exists.
2. **Library scanner:** walks `Media/Movies` and `Media/Shows`, runs ffprobe on new or changed files (keyed by path + size + mtime), writes rows, queues metadata fetches. Rescans on demand and every 30 minutes.
3. **Metadata worker:** TMDB lookups rate limited to well under TMDB's limits, images saved to `data/images/`.
4. **Stream service:** HTTP range requests for direct play; ffmpeg HLS sessions for transcodes, one process per session, killed on idle.
5. **Download service:** serves the original MP4 with `Content-Disposition: attachment`, or a pre built mobile copy.
6. **Auth service:** users, password hashing, sessions, rate limiter, lockout.
7. **Web UI:** served from embedded files at `/`, JSON API at `/api/v1`.

The server binds to `127.0.0.1` and the Tailscale interface only by default; LAN binding is a config switch.

## Drive layout

Everything lives under one root folder on the drive, and every path the app stores is relative to the EXE, so the drive works as E:, F: or any letter.

```
X:\DriveFlix\
  DriveFlix.exe            <- the server (UI embedded)
  Start DriveFlix.bat      <- optional: launches EXE, opens browser
  bin\
    ffmpeg.exe
    ffprobe.exe
    tailscale\             <- optional portable Tailscale/cloudflared
  config\
    driveflix.yaml         <- port, library paths, TMDB key, remote settings
  data\
    driveflix.db           <- SQLite (users, library, watch progress)
    images\                <- cached posters/backdrops
    subtitles\             <- extracted/converted .vtt files
    transcode\             <- temporary HLS segments, wiped on start
    logs\
  Media\
    Movies\
      The Matrix (1999)\The Matrix (1999).mp4
    Shows\
      The Office (2005)\Season 02\The Office (2005) - S02E01.mp4
  Rips\                    <- raw MakeMKV output waiting to be converted
  Tools\                   <- HandBrake portable, MakeMKV notes, presets
```

**Filesystem:** format the drive **NTFS** if it will only ever plug into Windows (journaling protects the database if the drive is yanked). Use **exFAT** only if a Mac must read it; it has no journal, so the app must close cleanly. Never FAT32 (4 GB file cap breaks HD movies).

**Drive rules the app enforces:**

- Refuses to start if the drive has under 5 GB free (transcode scratch needs room).
- Opens SQLite in WAL mode with `synchronous=NORMAL`, checkpoints on shutdown, and runs `PRAGMA integrity_check` at startup with an automatic nightly copy to `data/backups/` (keep 7).
- Tray menu has a **Safe to unplug** action: stops streams, checkpoints, closes the DB.
- Works on spinning USB hard drives: no more than 2 concurrent transcodes, sequential reads only during scans.

**Size planning:** a DVD movie re encoded to H.264 at the settings in Media pipeline runs about 1.0 to 1.5 GB; a 45 minute episode about 400 to 600 MB. A 4 TB drive holds roughly 2,500 movies or 7,000 episodes.

## Media pipeline

Convert every rip once into a "house format" MP4 that every browser and phone plays directly. That single decision removes most live transcoding, keeps the server light on any borrowed PC, and makes downloads instant.

**House format (target for every file in `Media/`):**

| Property | Setting |
| --- | --- |
| Container | MP4 with `+faststart` (index at the front so playback starts before the whole file loads) |
| Video | H.264 High profile, level 4.0, constant quality RF 20 (x264 `slow` preset), original 480p resolution, deinterlaced (decomb) where the DVD is interlaced |
| Audio track 1 | AAC stereo 160 kbps (plays everywhere) |
| Audio track 2 (optional) | Original AC3 5.1 passthrough for home theater use |
| Subtitles | Sidecar `.srt`/`.vtt` beside the file, plus forced subtitles burned in only when the movie needs them |

**Steps for each disc:**

1. **Rip** with MakeMKV (DVD ripping in MakeMKV is free) into `Rips/`. Output is a large MKV with MPEG-2 video, which browsers cannot play.
2. **Convert** with HandBrake (portable, kept in `Tools/`) using a saved `DriveFlix House` preset, or let DriveFlix do it: R17 adds an "Import rips" job that runs ffmpeg with the same settings and moves the result into `Media/`.
3. **Name** the file per the convention below. The importer offers TMDB matches and renames automatically.
4. **Scan:** DriveFlix picks it up, fetches artwork, and it appears under Recently Added.

**Naming convention (Jellyfin and Plex compatible):**

- Movies: `Media/Movies/Title (Year)/Title (Year).mp4`
- Shows: `Media/Shows/Show (Year)/Season 01/Show (Year) - S01E01.mp4`
- Multi episode file: `S01E01-E02`. Extras: `Title (Year)/extras/`.
- Optional exact match: append `[tmdbid-603]` to the folder name.

**Subtitles, the DVD gotcha:** DVD subtitles are images (VobSub), not text, and browsers cannot display them. Two options, both supported:

- Convert to text once with OCR (Subtitle Edit, free) and save as `.srt` beside the movie; DriveFlix converts SRT to WebVTT on the fly.
- Or burn them into the video during conversion (permanent, used for forced foreign language lines).

**Metadata:** TMDB is free for non commercial use with attribution: the app must show the TMDB logo and the line "This product uses the TMDB API but is not endorsed or certified by TMDB" on its About page ([TMDB API terms](https://themoviedb.org:443/api-terms-of-use), [summary](https://apidog.com/blog/tmdb-api-key/)). The terms also forbid caching TMDB data longer than six months, so the metadata worker refreshes any entry older than 150 days whenever the PC is online. Anthony will need his own free TMDB API key, entered in `config/driveflix.yaml`.

## Streaming and offline downloads

Direct play the house format MP4 by default, fall back to live HLS transcoding only when needed, and make downloads plain MP4 files saved to the device, because in-browser offline storage on iPhone is too small and too fragile for movies.

**Playback decision, per request:**

1. Client sends what it supports (codecs, max resolution, bandwidth estimate).
2. File is H.264/AAC MP4 and bandwidth is enough: **direct play** over HTTP range requests. Zero CPU on the server, instant seeking.
3. Codec unsupported (old MKV, HEVC on a browser without it) or bandwidth too low: **HLS transcode**. ffmpeg writes 6 second segments to `data/transcode/<session>/`; hls.js (or iOS native HLS) plays them. Quality presets: Original, 720p 4 Mbps, 480p 1.5 Mbps, 360p 700 kbps.
4. Only audio incompatible (AC3 surround in a browser): **remux**, copying video and converting audio to AAC, which costs almost no CPU.

**Hardware acceleration:** at startup, probe ffmpeg for `h264_nvenc` (NVIDIA), `h264_qsv` (Intel Quick Sync) and `h264_amf` (AMD) by running a 1 second test encode, use the first that works, else `libx264 -preset veryfast`. This matters because the drive will land on different PCs.

**Downloads (R9):**

| Device | How it works | Notes |
| --- | --- | --- |
| Windows/Mac laptop | Download button saves the MP4; plays in any player | Simplest case |
| Android phone | Download button saves the MP4 to Downloads; or, in the installed PWA, stored in-app via the Origin Private File System and played offline inside DriveFlix | Chrome grants large per-site quotas |
| iPhone/iPad | Download button saves the MP4 to the Files app; play from Files or VLC | Safari web storage is capped and can be cleared under storage pressure, and `navigator.storage.persist()` is not honored on iOS ([iOS Safari limits](https://swoff.netlify.app/docs/concepts/ios-safari-limitations), [PWA on iOS](https://abratabia.com/pwa-games/pwa-on-ios.php)), so no in-app movie storage on iOS |

**Download options:** "Original" (the house file, about 1 to 1.5 GB per movie) or "Mobile" (a 480p, 1.2 Mbps copy around 500 MB per movie, generated by a background job and cached in `data/mobile/` so the second download is instant). Downloads support HTTP resume so a dropped connection does not restart a 1.5 GB file.

**Bandwidth reality check:** remote streaming is limited by the home internet **upload** speed, not download. A typical 10 to 20 Mbps cable upload handles 2 direct play DVD streams (about 3 to 4 Mbps each). The status page should show measured upload throughput.

## Remote access

Publish DriveFlix to the web with Tailscale Funnel, built into DriveFlix.exe through Tailscale's `tsnet` Go library. Viewers open a public HTTPS address in any browser with no app, no domain, no router changes, and nothing installed on the host PC. A custom domain can be added later (option B).

[tsnet](https://pkg.go.dev/tailscale.com@v1.98.6/tsnet) runs a complete Tailscale node inside the program itself, with a userspace network stack, so it needs no root privileges and no installed service ([tsnet docs](https://pkg.go.dev/tailscale.com@v1.104.0/tsnet)). Its `ListenFunnel` call puts the server on the public internet with a valid HTTPS certificate at `https://driveflix.<tailnet>.ts.net`, on port 443, 8443 or 10000, once HTTPS is enabled in the Tailscale admin console ([docs](https://pkg.go.dev/tailscale.com@v1.98.9/tsnet)). Its state lives in `data/tailscale/` on the drive, so the same address follows the drive to every PC.

| Option | How viewers connect | Cost | Portable | Verdict |
| --- | --- | --- | --- | --- |
| **A. Embedded tsnet + Funnel** | Any browser, no app: `https://driveflix.<tailnet>.ts.net` | Free personal plan | Yes, lives in the EXE | **Primary, v1** |
| B. Own domain (later) | Any browser at e.g. `watch.yourdomain.com`. Funnel does not support custom domains, so this means either a small VPS (about $5/month) running Caddy that relays to DriveFlix over Tailscale, or a Cloudflare Tunnel with caching off | Domain + VPS, or free with Cloudflare | Yes | Upgrade path. Prefer the VPS: Cloudflare's rules on video through its network are disputed as of 2026 ([analysis](https://lumadock.com/tutorials/cloudflare-tunnel-jellyfin?currency=6)) |
| C. Tailnet only (private) | Tailscale app on the device | Free | Yes | Optional extra for admin access, not required |
| D. Router port forward + Let's Encrypt | Any browser | Free | No: every house has a different router, and CGNAT ISPs block it | Rejected |

**Funnel caveat:** Funnel traffic is relayed through Tailscale's servers, so throughput is lower than a direct connection and Tailscale does not publish a fixed limit. The Phase 5 gate tests two simultaneous remote streams; if they buffer, move to option B (the VPS relay connects to DriveFlix over a direct Tailscale link, so it is not throttled the same way). The Mobile quality preset is the fallback in the meantime.

**How option A works for Anthony:**

1. One time: create a free Tailscale account, enable MagicDNS and HTTPS certificates, allow Funnel in the tailnet policy, and generate a reusable auth key. Paste the key into the DriveFlix first run screen.
2. DriveFlix joins as hostname `driveflix` and serves the web player publicly on 443 with `ListenFunnel`.
3. On any phone, laptop or TV browser, open `https://driveflix.<tailnet>.ts.net` and log in with your DriveFlix username and password. Nothing to install; add it to the home screen as a PWA if you like.
4. The admin pages are served on a separate tailnet only or localhost listener, so they are never reachable from the public address.

Because the address is public, DriveFlix's own login, rate limiting and lockout (Security) are the front door, and the public listener refuses everything except the login page until a session exists.

## Security

Light but real: two accounts, slow password hashing, rate limiting with lockout, HTTPS only, a public player address that shows nothing but a login page until you sign in, and admin pages never exposed publicly.

**Accounts and roles**

- Roles: `admin` (Anthony: manage users, libraries, settings) and `viewer` (watch, download, own progress). Optional per viewer flag to disable downloads.
- First run wizard forces creating the admin account; there is no default password.
- Admin can create, disable, rename and reset the viewer; viewers can change their own password.
- Passwords: minimum 12 characters, checked against a small bundled list of common passwords.

**Password storage:** Argon2id at the OWASP minimum of 19 MiB memory, 2 iterations, parallelism 1 ([OWASP cheat sheet](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)), via `golang.org/x/crypto/argon2`, stored as a PHC string, compared in constant time.

**Brute force protection**

| Control | Setting |
| --- | --- |
| Per IP rate limit on `/api/v1/auth/login` | 5 attempts per minute, token bucket, in memory |
| Per account lockout | 5 failures in 15 minutes locks the account for 15 minutes; doubles on each repeat, capped at 24 hours |
| Global circuit breaker | Over 50 failed logins per hour across all accounts: login disabled for 1 hour, admin sees a banner |
| Response timing | Same error text and similar timing for wrong username vs wrong password |
| Audit log | Every login success/failure with IP, user agent and time in `data/logs/auth.log`, viewable by admin |

**Sessions:** random 256 bit token in an `HttpOnly`, `Secure`, `SameSite=Strict` cookie; stored hashed in SQLite; 30 day sliding expiry; admin can revoke all sessions. CSRF protected by SameSite plus an `X-Requested-With` header check on state changing calls.

**Media URLs:** stream and download links carry a short lived signed token (HMAC, 6 hour expiry, bound to user) so a copied link stops working and video tags work without exposing the session cookie to third parties.

**Transport and exposure:** HTTPS via Tailscale certificates; plain HTTP only on `127.0.0.1` for the local machine. Security headers: CSP, `X-Content-Type-Options`, `Referrer-Policy`, `frame-ancestors 'none'`. No directory listing; path traversal guarded by resolving every media path and checking it stays under `Media/`.

**Secrets:** TMDB key, Tailscale auth key and the HMAC signing key live in `config/` on the drive. Anyone holding the physical drive holds the library, so optional: BitLocker To Go on the drive (Windows Pro) with a password prompt on plug in.

## Data model and API

Nine SQLite tables and a small REST API under `/api/v1` cover v1. Migrations are numbered SQL files embedded in the EXE and applied at startup.

**Tables**

| Table | Key columns |
| --- | --- |
| `users` | id, username (unique), password\_hash, role (admin/viewer), can\_download, disabled, created\_at |
| `sessions` | token\_hash, user\_id, created\_at, last\_seen\_at, expires\_at, ip, user\_agent |
| `login_attempts` | id, username, ip, success, created\_at |
| `titles` | id, kind (movie/show), tmdb\_id, name, sort\_name, year, overview, rating, genres (JSON), poster\_path, backdrop\_path, metadata\_fetched\_at, added\_at |
| `seasons` | id, title\_id, season\_number, name, poster\_path |
| `episodes` | id, season\_id, episode\_number, name, overview, still\_path, air\_date |
| `media_files` | id, title\_id or episode\_id, rel\_path (relative to drive root), size, mtime, duration\_s, video\_codec, audio\_codecs (JSON), width, height, bitrate, subtitle\_tracks (JSON), probe\_json |
| `watch_progress` | user\_id, media\_file\_id, position\_s, completed, updated\_at |
| `jobs` | id, type (scan/metadata/import/mobile\_copy), status, progress, payload (JSON), error, timestamps |

**Endpoints**

| Method and path | Purpose |
| --- | --- |
| `POST /auth/login`, `POST /auth/logout`, `GET /auth/me` | Session management |
| `GET /home` | Rows for the home screen: Continue Watching, Recently Added, Movies, Shows, genres |
| `GET /titles?kind=&genre=&q=&sort=&page=` | Browse and search |
| `GET /titles/{id}`, `GET /titles/{id}/seasons/{n}` | Detail pages |
| `GET /media/{fileId}/playback?caps=...` | Returns the play decision: direct URL, remux or HLS master URL, plus subtitle URLs |
| `GET /stream/{fileId}?t=<token>` | Direct play with HTTP Range support |
| `GET /hls/{session}/master.m3u8`, `.../{n}.ts` | Transcode output |
| `GET /subs/{fileId}/{track}.vtt` | Subtitles as WebVTT |
| \`GET /download/{fileId}?quality=original | mobile&t=\<token>\` |
| `PUT /progress/{fileId}` | Save position every 10 seconds and on pause |
| `GET /images/{kind}/{id}` | Cached artwork with long cache headers |
| `POST /admin/scan`, `GET /admin/jobs`, `POST /admin/import` | Library jobs |
| `GET/POST/PATCH /admin/users` | User management |
| `GET /admin/status` | Version, uptime, drive free space, Tailscale URL and state, encoder in use, active streams |

All IDs are integers; all responses JSON; errors as `{ "error": { "code", "message" } }`.

## Web player UI

A dark, poster first interface modeled on Netflix and Jellyfin's web client, built mobile first so it works on a phone, a laptop and a TV browser with the same code.

**Screens**

1. **Login:** username, password, "remember this device" (30 days). Shows lockout countdown when locked.
2. **Home:** hero banner (random backdrop from the library), then horizontal rows: Continue Watching (with progress bars), Recently Added, Movies, Shows, one row per top genre.
3. **Browse:** Movies or Shows grid with filters (genre, year, watched/unwatched) and sort (A to Z, recently added, year, rating).
4. **Search:** instant results as you type, across titles, cast and episode names.
5. **Title detail:** backdrop, poster, year, runtime, rating, overview, cast; buttons Play/Resume, Download (Original/Mobile), Mark Watched. Shows get a season picker and episode list with thumbnails and per episode progress.
6. **Player:** full screen `<video>`, custom controls (play/pause, 10 second skip, scrubber with time, volume, subtitles menu, audio track menu, quality menu, full screen), "Next episode" card 20 seconds before the end, resume prompt on open. Keyboard: Space, arrows, F, M, C.
7. **Downloads:** on Android PWA only, the in-app offline library with space used and delete buttons; elsewhere a help page explaining where files are saved.
8. **Admin (admin role only):** Dashboard (status, remote URL, active streams, drive space), Library (scan now, jobs, unmatched files with a "fix match" TMDB search), Import Rips, Users, Settings, Logs.
9. **About:** version, open source licenses (ffmpeg GPL notice, Tailscale BSD), and the required TMDB logo and attribution line.

**Design rules for Claude Code:** Tailwind CSS; poster aspect 2:3, backdrops 16:9; lazy load images; skeleton loaders; target 60 fps scrolling on a mid range phone; all touch targets at least 44 px; works in landscape on phones; respects reduced motion.

**PWA:** web app manifest and service worker caching only the app shell (not video), so it installs to home screens and opens instantly.

## Phased build plan

Eight phases, each ending in something Anthony can run and test on the real drive; Claude Code should finish and verify one phase before starting the next. Rough effort assumes Claude Code doing the coding with Anthony testing between sessions.

1. **Phase 0, Skeleton (1 session).** Go module, chi server, embedded "hello" React page, `os.Executable` based path resolution, YAML config, SQLite with migrations, structured logging to `data/logs/`. Cross compile `GOOS=windows GOARCH=amd64 CGO_ENABLED=0`. **Gate** (now): builds and tests pass in Claude Code against ./dev-drive. Gate (at home): EXE runs from the USB drive on two different PCs with different drive letters.
2. **Phase 1, Library (1 to 2 sessions).** Scanner for Movies/Shows using the naming convention, ffprobe integration, `titles/seasons/episodes/media_files` populated, rescan detects adds/removes/renames. **Gate:** a test folder of 20 sample files is scanned correctly in under 10 seconds.
3. **Phase 2, Metadata (1 session).** TMDB client with rate limiting and retries, image cache, unmatched queue, manual "fix match", 150 day refresh. **Gate:** posters and descriptions appear offline after one online scan.
4. **Phase 3, Auth (1 session).** First run admin wizard, Argon2id, sessions, login rate limit and lockout, user admin API, audit log. **Gate:** security tests in Testing pass.
5. **Phase 4, UI and direct play (2 to 3 sessions).** Home, browse, search, detail, player with range request streaming, resume and progress, subtitles (SRT to VTT), next episode. **Gate:** a house format movie plays and seeks instantly in Chrome, Edge, Firefox, iPhone Safari and Android Chrome on the LAN.
6. **Phase 5, Remote access (1 session).** Embed tsnet with state in `data/tailscale/`, first run auth key screen, `Listen`Funnel on 443 for the public player, **admin on a tailnet only listener, status page shows the URL. Gate: in a phone browser with no app installed, on cellular data with Wi-Fi off, play two movies at once without buffering.**
7. **Phase 6, Transcoding and downloads (2 sessions).** Play decision logic, HLS sessions with cleanup, hardware encoder detection, remux path, download endpoint with resume, Mobile copy job, Android PWA offline library. **Gate:** an MKV with AC3 plays remotely; a movie downloads to an iPhone Files app and plays in airplane mode.
8. **Phase 7, Polish and packaging (1 to 2 sessions).** Tray app, Safe to unplug, rip importer (R17), DB backups, admin dashboard, About/licenses, `Start DriveFlix.bat`, final polish of the GitHub Actions release zip (EXE + bin + empty data/Media tree), first set up in Phase 0. **Gate:** fresh drive set up from the zip in under 15 minutes by following the README.

Total: roughly 10 to 14 Claude Code sessions.

## Testing and acceptance

v1 ships when every box below is ticked on the real drive.

**Automated (Go `go test`, run by Claude Code every phase)**

- Filename parser: table driven tests for 50+ movie and episode name variants, including multi episode and extras.
- Path safety: `../` and absolute path attempts rejected on every file serving endpoint.
- Auth: hashing round trip, lockout timing, rate limiter, session expiry, viewer blocked from admin routes, download flag enforced.
- Range requests: correct `206` responses, `Content-Range`, resume of a partial download.
- Migrations: fresh DB and upgrade from each prior schema version.
- Frontend: Vitest for the play decision helper and progress saving; Playwright smoke test login, browse, play.

**Manual acceptance checklist**

- [ ] Plug drive into a second Windows PC that has never seen it; double click EXE; ready in under 10 seconds with nothing installed
- [ ] Drive letter changed (E: to F:); library and posters intact
- [ ] Windows firewall prompt appears once and Allow works; SmartScreen "More info, Run anyway" documented in README
- [ ] Movie plays and seeks on iPhone, Android, Windows Chrome/Edge, Mac Safari
- [ ] Remote playback over cellular in a plain browser via the public Funnel URL, no app installed
- [ ] Two simultaneous remote streams without buffering on the home upload speed
- [ ] Download to iPhone Files and Android Downloads; plays in airplane mode
- [ ] 6 wrong passwords lock the account; lock expires; audit log shows attempts
- [ ] Yank the drive mid stream, replug, restart: DB passes integrity check, progress kept to within 10 seconds
- [ ] TMDB attribution visible on About page

## Risks, legal notes and open questions

The biggest technical risk is playback compatibility on random host PCs; the biggest non technical one is the legal status of DVD ripping. Neither blocks the project.

| Risk | Impact | Mitigation |
| --- | --- | --- |
| Host PC has a weak CPU and no supported GPU | Live transcodes stutter | House format MP4 means almost everything direct plays; pre built Mobile copies |
| Unsigned EXE triggers SmartScreen and antivirus warnings | Scary first launch on a new PC | README instructions; optional later: code signing certificate |
| Windows firewall blocks LAN access | Phones on home Wi-Fi cannot connect | Tailscale path does not need inbound firewall rules; LAN mode documented |
| Drive unplugged without Safe to unplug | DB corruption | NTFS, WAL, integrity check at boot, nightly backups |
| Slow home upload speed | Remote buffering | Quality presets, Mobile copies, bandwidth shown on status page |
| iOS web storage limits | No in-app offline library on iPhone | Downloads go to the Files app instead |
| Tailscale changes tsnet or free plan terms | Remote access breaks | Keep remote access behind an interface; cloudflared fallback possible |
| TMDB terms (6 month cache limit, attribution) | Compliance | 150 day refresh, About page attribution |
| ffmpeg GPL licensing | Only matters if DriveFlix is ever distributed or sold | Ship ffmpeg as a separate EXE, include its license; revisit before any distribution |

**Legal note on ripping:** in the US, DMCA section 1201 bars bypassing DVD copy protection (CSS) except for specific exemptions, and requests for a personal backup exemption have been repeatedly rejected ([Public Knowledge](https://publicknowledge.org/?p=9550), [Techdirt](https://archive.techdirt.com/articles/20121025/15065220831/dmca-exemptions-announced-exemption-dvd-ripping-rejected.shtml)), even though copying unencrypted CDs is treated as fair use. Enforcement against individuals ripping discs they own for private use is essentially unheard of, but it is a legal gray area worth knowing. DriveFlix itself contains no ripping or decryption code; ripping happens in separate tools, and the app only plays files already on the drive. Not legal advice.

**Open questions for Anthony**

- [ ] Final product name (DriveFlix is a placeholder)
- [ ] Drive size and current format (NTFS or exFAT), and whether it must ever work on a Mac
- [ ] When to buy and connect a custom domain (option B), and which name
- [ ] Roughly how many movies and shows at launch, to size the first scan and the drive
- [ ] Keep 5.1 surround audio tracks, or stereo only to save space?
- [ ] Want the in-app rip importer (R17) in v1, or convert manually with HandBrake?

## Claude Code kickoff

Run the whole build from Claude Code in the cloud against the connected GitHub repo: Claude Code writes and tests the code, and GitHub Actions builds the finished Windows drive package and smoke tests it on a real Windows machine. Nothing gets installed at home; you download one zip, unzip it onto the drive, and do the hands on checks only a real drive and phone can do.

**Stage 1, all in Claude Code cloud (now):**

1. In the new chat connected to the repo, paste this doc (exported as Markdown) and the CLAUDE.md block below, and ask Claude Code to commit them as `docs/LAUNCH.md` and `CLAUDE.md`.
2. Paste the first prompt below. Claude Code builds and tests against a stand in `dev-drive/` folder, using small sample videos it generates with ffmpeg in its sandbox.
3. Phase 0 also adds `.github/workflows/release.yml`: on every push to `main`, a `windows-latest` runner builds the EXE, downloads a pinned BtbN ffmpeg build, assembles the full `DriveFlix/` drive folder, launches the EXE and checks that `/api/v1/health` responds, then attaches `DriveFlix-drive.zip` to a GitHub Release. That covers the "does it run on Windows" check without your PC.
4. Secrets never go in the repo. To test TMDB from the cloud, add the key as an environment variable in the Claude Code cloud environment and set network access to Custom with `api.themoviedb.org` added to the defaults; do the same with `proxy.golang.org` and `sum.golang.org` if Go module downloads are blocked.

**Stage 2, at home with the drive plugged in (about 15 minutes):**

1. Download the latest `DriveFlix-drive.zip` from the repo's Releases page.
2. Unzip it to the root of the external drive so you get `X:\DriveFlix\`.
3. Double click `DriveFlix.exe`, allow the firewall and SmartScreen prompts, and finish the first run wizard: admin account, TMDB key, Tailscale auth key.
4. Work through `docs/VERIFY_AT_HOME.md` (phone playback over cellular, downloads, drive letter change, unplug test) and report results in the Claude Code cloud chat. Fixes ship as a new release; replace just `DriveFlix.exe` on the drive, since your `data/` and `Media/` folders are never touched.

No Go, Node or Git install is needed on your PC at any point.

**Prerequisites:** the GitHub repo connected to Claude Code (done). Before Phase 2 and Phase 5 are verified, get a free TMDB API key and a free Tailscale account with an auth key.

```markdown
# CLAUDE.md — DriveFlix

Portable personal media server. One Windows EXE that runs entirely from an
external drive, serves a Netflix-style web UI, streams remotely over an
embedded Tailscale node, and lets 2 users download MP4s for offline viewing.
Full spec: docs/LAUNCH.md. Read it before starting any phase.

## Stack
- Go 1.24+, chi, CGO_ENABLED=0, target windows/amd64 (also builds on linux for tests)
- SQLite via modernc.org/sqlite, WAL mode, numbered SQL migrations embedded
- Web: React + Vite + TypeScript + Tailwind in /web, built output embedded with go:embed
- Player: native <video> + hls.js
- ffmpeg/ffprobe called as external processes from ./bin relative to the EXE
- Remote: tailscale.com/tsnet, ListenFunnel for the public player (no app for viewers), admin on tailnet/localhost only, state dir ./data/tailscale
- Auth: argon2id (m=19456 KiB, t=2, p=1), session cookies, signed media URLs

## Layout
/cmd/driveflix      main package
/internal/config    paths (relative to os.Executable), YAML config
/internal/db        migrations, queries
/internal/library   scanner, filename parser, ffprobe
/internal/metadata  TMDB client, image cache
/internal/auth      users, sessions, rate limit, lockout
/internal/stream    direct play, HLS sessions, encoder detection
/internal/download  downloads, mobile copies
/internal/remote    tsnet
/internal/api       HTTP handlers, /api/v1
/web                frontend
/dist/drive         assembled drive folder for release

## Rules
- Never write outside the EXE's folder. No registry, no AppData, no installers.
- Store every media path relative to the drive root.
- Every file-serving handler must resolve and verify the path stays inside Media/ or data/.
- Work one phase at a time from docs/LAUNCH.md "Phased build plan". Finish its gate,
  run `go test ./...` and `npm test`, then stop and summarize for Anthony.
- Ask before adding any dependency not listed above.
- Keep the EXE (without ffmpeg) under 50 MB.
- No em dashes in UI copy or docs written for Anthony.

## Commands
- Build:  ./scripts/build.ps1   (web build, then go build -o dist/drive/DriveFlix/DriveFlix.exe)
- Test:   go test ./... && (cd web && npm test)
- Run dev: go run ./cmd/driveflix --root ./dev-drive
- Release: push to main; .github/workflows/release.yml builds on windows-latest and publishes DriveFlix-drive.zip
- Built entirely in Claude Code cloud: no local checkout; real drive checks go in docs/VERIFY_AT_HOME.md
```

**First prompt to paste into Claude Code:**

```
Read CLAUDE.md and docs/LAUNCH.md fully. This project is built entirely
in Claude Code cloud. I have no local checkout and no drive attached, so
use ./dev-drive as the stand-in drive root (gitignore its Media and data
folders) and never assume a Windows machine or drive letter is present.

Do Phase 0 only: Go module and folder layout, chi server with an embedded
placeholder React page and a /api/v1/health endpoint, path resolution
relative to the EXE with a --root flag for dev, YAML config, SQLite with a
migrations runner and the users table, logging to data/logs, and
scripts/build.sh that cross compiles DriveFlix.exe for windows/amd64.
Add tests for path resolution, including simulated drive letter changes.

Also add .github/workflows/release.yml: on push to main, build on
windows-latest, download a pinned BtbN ffmpeg win64 GPL build into bin/,
assemble the DriveFlix drive folder, start the EXE and check
/api/v1/health, then publish DriveFlix-drive.zip as a GitHub Release.

Create docs/VERIFY_AT_HOME.md listing every check that needs my real
drive or phone, and keep adding to it each phase. Show me the plan before
writing code, then build, run the tests, commit and push.
```

After each phase, start the next session with: "Read CLAUDE.md and docs/LAUNCH.md. Phase N is done. Start Phase N+1, plan first, still using ./dev-drive." Once the drive is set up at home, switch that last part to: "The drive is now at X:\\DriveFlix, work against it."

## Sources

All pages opened and cited above: [Plex 2025 updates](https://www.plex.tv/zh/blog/important-2025-plex-updates/), [Privacy Guides on Plex enforcement](https://www.privacyguides.org/news/2025/11/26/plex-begins-enforcing-new-restrictions-on-remote-streaming-this-week/), [Jellyfin portable forum thread](https://forum.jellyfin.org/printthread.php?tid=8408), [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite@v1.15.4), [BtbN FFmpeg-Builds](https://github.com/btbn/ffmpeg-builds), [TMDB API terms](https://themoviedb.org:443/api-terms-of-use), [TMDB key and limits guide](https://apidog.com/blog/tmdb-api-key/), [iOS Safari storage limits](https://swoff.netlify.app/docs/concepts/ios-safari-limitations), [PWA on iOS](https://abratabia.com/pwa-games/pwa-on-ios.php), [tsnet package docs](https://pkg.go.dev/tailscale.com@v1.104.0/tsnet), [Cloudflare Tunnel video analysis](https://lumadock.com/tutorials/cloudflare-tunnel-jellyfin?currency=6), [OWASP Password Storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html), [Public Knowledge on DVD exemption](https://publicknowledge.org/?p=9550).
