# Verify at home

Checks that need the real drive, a real Windows PC or a phone. Claude Code
cannot do these from the cloud. Work through the sections for each phase that
has shipped, tick what passes, and paste anything that fails (with the
contents of `data\logs\driveflix.log`) into the Claude Code chat.

Each phase adds its own section. Earlier sections stay, so this file is also
the final v1 acceptance list.

## Getting the build

1. Open the repo's **Releases** page on GitHub and download the newest
   `DriveFlix-drive.zip`. (Releases are published when work is merged to
   `main`. Before that, the same zip is attached to each workflow run under
   **Actions**, as the `DriveFlix-drive` artifact.)
2. Unzip it to the root of the external drive so you get `X:\DriveFlix\`
   (X is whatever letter Windows gives the drive).
3. To update later, replace only `DriveFlix.exe`. Never delete `data\`,
   `config\` or `Media\`.

## Phase 0: Skeleton

Already checked automatically on a cloud Windows machine for every build:
the EXE starts, finds ffmpeg in `bin\`, creates its database and config, and
answers on two different drive letters in under 10 seconds.

What only you can check:

- [ ] **Drive format.** In File Explorer, right click the drive, Properties.
      File system should say **NTFS** (or exFAT if it must work on a Mac).
      Not FAT32.
- [ ] **First start on PC #1.** Double click `Start DriveFlix.bat`.
  - [ ] SmartScreen appears: "More info", then "Run anyway" works.
  - [ ] A console window opens with a line ending in `DriveFlix is ready`.
  - [ ] Your browser opens `http://127.0.0.1:8484/` and shows the DriveFlix
        page with Status **Running** and ffmpeg **Found**.
  - [ ] `X:\DriveFlix\config\driveflix.yaml` and `X:\DriveFlix\data\driveflix.db`
        now exist.
  - [ ] Nothing new appeared outside the drive (optional check: look in
        `%LOCALAPPDATA%` and `%APPDATA%` for anything named DriveFlix; there
        should be none).
- [ ] **Clean stop.** Close the console window. Start it again: it should
      start normally with no integrity warnings in the window.
- [ ] **Second PC, different letter.** Plug the drive into another Windows
      10/11 PC (ideally one where the drive gets a different letter, for
      example E: on one and F: on the other). Start DriveFlix. Same page,
      same result, ready within 10 seconds.
- [ ] **Change the letter on purpose** (optional): Disk Management, right
      click the drive, "Change Drive Letter and Paths". Start DriveFlix
      again; it should behave exactly the same.

Write down for the next session: drive size, NTFS or exFAT, and how long the
console took to print `DriveFlix is ready` on each PC.

## Phase 1: Library scanner

Checked automatically in the cloud: 54 file naming variants, plus a
gate test where 20 sample videos (house format MP4s and DVD style MKVs) are
scanned and sorted in well under 10 seconds, on Linux and on the Windows
build machine.

How the scanner works, in short:
- It runs a few seconds after DriveFlix starts, every 30 minutes after that
  (change `rescan_minutes` in `config\driveflix.yaml`), and whenever you
  press **Scan now** on the status page.
- Only new or changed files are read in detail, so rescans are fast.
- Moving or renaming a file is recognized as the same file, not a new one.
- Files it cannot sort, or cannot read, are listed at the bottom of the
  status page with the reason.

Naming your Baby Signing Time rips (suggested layout, as a show where each
volume is an episode):

```
Media\Shows\Baby Signing Time (2005)\Season 01\Baby Signing Time (2005) - S01E01.mkv
Media\Shows\Baby Signing Time (2005)\Season 01\Baby Signing Time (2005) - S01E02.mkv
```

You can add the volume's name after the episode number, for example
`Baby Signing Time (2005) - S01E01 - My First Signs.mkv`. Use the year on the
DVD case if it is different from 2005. MakeMKV names files like
`title_t00.mkv`; those show up under "Files DriveFlix could not sort" until
they are renamed.

Note: raw MakeMKV rips are MPEG-2 video, which browsers cannot play. They
will be listed and sorted now, but playing them needs either converting them
with HandBrake (see `docs\LAUNCH.md`, Media pipeline) or the in-app
converter planned for a later phase. Ripping now and converting later is fine.

Checks:

- [ ] Replace `DriveFlix.exe` on the drive with the one from the newest
      release. Start it. The status page shows **Database: ok (schema 2)**.
- [ ] Within a few seconds the **Library** box shows your Baby Signing Time
      rips (and anything else in `Media\`). Note how long the "Last scan"
      line says it took.
- [ ] Any files listed under "could not sort" make sense, and renaming one
      then pressing **Scan now** moves it into the list above.
- [ ] Rename or move a correctly named file into a different show or season
      folder, press **Scan now**: it moves, and the totals stay right.
- [ ] Delete (or move out of `Media\`) a test file, press **Scan now**: it
      disappears from the list.

exFAT reminder: exFAT has no journal, so always close DriveFlix (close its
window) before unplugging the drive. A proper "Safe to unplug" button comes
in a later phase.

## Phase 2: Posters and descriptions (TMDB)

Checked automatically in the cloud against a simulated TMDB: matching by
name and year, `[tmdbid-N]` folder tags, shows with episode names and
stills, unmatched titles, retries, the 150 day refresh, and the gate:
posters and descriptions still show with the internet off after one online
scan.

One time setup (about 5 minutes):
1. Create a free account at themoviedb.org, then go to Settings, API, and
   request a key (choose "Personal" use). Copy the **API Key** (the short
   one) or the **API Read Access Token** (the long one); either works.
2. Close DriveFlix. Open `config\driveflix.yaml` in Notepad and paste it:
   ```
   tmdb:
       api_key: "paste-your-key-here"
   ```
3. Start DriveFlix.

Checks:
- [ ] Within a minute of starting, posters appear next to titles in the
      Library box, and the console shows `metadata update finished`.
- [ ] `data\images\posters\` on the drive now has .jpg files.
- [ ] Baby Signing Time: if TMDB does not know it, it appears under
      "Titles TMDB could not match". Press **Fix match**, search, pick the
      right entry (or leave it; it still plays without a poster).
- [ ] Unplug the network cable or turn off Wi-Fi on the PC, restart
      DriveFlix: posters still show.
- [ ] Never share your TMDB key; it lives only in `config\` on the drive.

## Phase 3: Accounts and sign in

Checked automatically in the cloud: Argon2id hashing, password rules, first
run setup only from the PC itself and only once, sessions (12 hours, or 30
days with "remember this device", sliding), sign out, lockout after 5 wrong
passwords (15 minutes, doubling each time, capped at 24 hours), 5 failed
attempts per minute per device, the 1 hour pause after 50 failed sign ins
across all accounts (the PC itself can still sign in), audit log, viewer
blocked from admin pages, CSRF guard, and every library page needing a
session.

Checks:
- [ ] After updating `DriveFlix.exe`, open DriveFlix on the PC. It asks you
      to create the admin account. Pick a password of 12+ characters (a short
      sentence is easiest to remember).
- [ ] Under **Accounts**, add the family account. Sign in as them on your
      phone (with `bind_lan: true`, see Phase 1 notes): they see the welcome
      page but not Server status, Library or Accounts.
- [ ] On the phone, type the family password wrong 5 times: the page shows
      the account is locked with a countdown. On the PC, **Accounts** shows
      "locked" and **Unlock** clears it.
- [ ] `data\logs\auth.log` lists the attempts; **Show sign in history** on
      the PC shows the same.
- [ ] **Change your password** works, and other devices get signed out.
- [ ] Remember: a phone on the home network must use the PC's address (for
      example `http://192.168.1.50:8484`), and the first account can only
      be created on the PC itself.

## Phase 4: Library and player

Checked automatically in the cloud: home rows (Continue Watching, Recently
Added, Movies, Shows, genres), browse filters and sorting, search across
titles, cast and episode names, title pages with seasons and episodes,
progress saving and resume, next episode, Mark watched, subtitle sidecar
files converted from SRT to WebVTT, direct play with seeking (HTTP range
requests), signed stream links that expire after 6 hours, and the player
loading and playing a sample MP4 in a browser.

What plays right now: files already in the house format (MP4 with H.264
video and AAC audio, for example converted with HandBrake). Raw MakeMKV rips
show a "needs converting" message until Phase 6 adds converting on the fly.

Subtitles: put an `.srt` file next to the video with the same name, for
example `Up (2009).en.srt` or `Up (2009).srt`. DVD picture subtitles inside
MKV rips cannot be shown by browsers (see docs/LAUNCH.md, Media pipeline).

Checks (each on the LAN, or on the PC):
- [ ] Convert one DVD rip to MP4 with HandBrake (Fast 480p30 preset is
      fine for a test) and put it in `Media\Movies\Name (Year)\`. Press
      **Scan now** on the Admin page.
- [ ] It plays and seeks instantly in: Chrome, Edge, Firefox (PC), Safari
      on iPhone, Chrome on Android.
- [ ] Stop halfway, go back: it appears in Continue Watching; opening it
      offers "Resume from".
- [ ] For a show: the next episode card appears 20 seconds before the end,
      and the next episode starts by itself.
- [ ] Keyboard on the PC: Space pauses, arrows skip 10 seconds, F is full
      screen, M mutes, C turns subtitles on and off.
- [ ] The family account sees its own Continue Watching, separate from yours.

## Phase 5: Watch from anywhere (Tailscale Funnel)

Checked automatically in the cloud: the public address hides the admin
pages and first run setup, internet visitors are never treated as "this
PC", the visitor's real address is used for the sign in limits, a wrong or
fake auth key fails cleanly, and everything Tailscale stores stays in
`data\tailscale` on the drive (log upload to Tailscale is turned off).

One time setup (about 10 minutes, free):
1. Create a Tailscale account at tailscale.com (sign in with Google or
   Microsoft is fine).
2. In the Tailscale admin console:
   - **DNS** page: turn on **MagicDNS** and **HTTPS Certificates**.
   - **Access controls** page: make sure the policy allows Funnel. The
     default policy for new accounts already includes a `"funnel"` node
     attribute; if yours does not, add this inside the policy and save:
     ```
     "nodeAttrs": [{"target": ["autogroup:member"], "attr": ["funnel"]}],
     ```
   - **Settings, Keys**: **Generate auth key**. Turn on **Reusable**, leave
     the rest, copy the key (starts with `tskey-auth-`).
3. In DriveFlix on the PC: **Admin**, **Watch from anywhere**, paste the
   key, **Turn on remote access**. After a minute the status says
   **Connected** and shows an address like
   `https://driveflix.your-tailnet.ts.net`.

If something goes wrong:
- "Funnel is not allowed for this device yet": add the `nodeAttrs` funnel
  line in the Tailscale access controls (above). DriveFlix retries every
  minute, so there is no need to restart it.
- Phone shows "can't provide a secure connection" / ERR_SSL_PROTOCOL_ERROR:
  the HTTPS certificate is not issued yet. Admin, Watch from anywhere shows
  "Getting the secure (HTTPS) certificate" until it is ready (usually under
  2 minutes, the first time only). Also check that HTTPS Certificates is on
  in the Tailscale DNS page, and that the phone's Tailscale app or VPN (if
  any) is turned off for this test.

Checks:
- [ ] On your phone, turn Wi-Fi off (cellular only) and open the address in
      Safari or Chrome. The DriveFlix sign in page loads with a padlock
      (HTTPS). No app installed.
- [ ] Sign in as the family account and play a house format movie.
- [ ] Phase 5 gate: play two movies at once (two phones, or phone and a
      laptop on another network) over cellular without buffering. If they
      buffer, note your home upload speed (speedtest.net on the PC) and tell
      Claude; the fallback is lower quality streams in Phase 6 or the
      custom domain relay described in docs/LAUNCH.md.
- [ ] `https://.../admin` on the public address shows "Page not found":
      admin is only reachable on the PC (or from your own devices signed in
      to Tailscale, at the "Admin (tailnet)" address).
- [ ] Unplug the drive, plug it into another PC, start DriveFlix: the same
      public address comes back without a new key.

## Phase 6: Downloads and the home screen app

Scope change (Anthony, Nov 16): rips are converted to MP4 with HandBrake
before they go in `Media\`, so converting on the fly (R14) and the built in
rip converter (R17) are dropped. If an MKV and its MP4 sit side by side,
DriveFlix always plays the MP4; you can also move the MKVs to `Rips\`.

HandBrake settings that play everywhere: Format **MP4**, tick **Web
Optimized**, Video encoder **H.264 (x264)** (not H.265), Audio **AAC**
stereo as the first track. Presets "Fast 480p30" or "HQ 480p30 Surround"
are good starting points for DVDs.

Checked automatically in the cloud: download links are signed and expire
after 6 hours, a stream link does not work as a download link, the family
account's download switch is enforced, interrupted downloads resume (HTTP
range), file names come out as "Show S1 E2 Name.mp4", the manifest and
service worker are served correctly.

Checks:
- [ ] iPhone (over the remote address): open a movie, tap **Download**,
      allow the download. Open the Files app, Downloads: the MP4 is there.
      Turn on airplane mode and play it. (Phase 6 gate)
- [ ] Android: in Chrome, menu, **Add to Home screen** (or Install app).
      Open DriveFlix from the home screen, tap **Save in app** on an
      episode, wait for 100%, turn on airplane mode, open DriveFlix:
      Downloads shows it and **Play** works.
- [ ] Android or PC: **Download** saves an MP4 to the Downloads folder.
- [ ] Turn off downloads for the family account (Admin, Accounts): the
      Download buttons disappear for them.

## Phase 7: Polish and packaging

Checked automatically in the cloud: a database copy is made at startup
when the last one is a day old and every day after (7 kept in
`data\backups`); a damaged database (simulated by overwriting its header)
is detected at startup, moved aside as `driveflix.db.damaged-...` and
replaced with the newest good backup; **Safe to unplug** stops everything,
closes the database cleanly and exits; the admin dashboard shows drive
space, last backup and who is watching; the log is viewable from Admin.

Tray icon (added with Anthony's OK): DriveFlix now runs without a console
window and shows a red play icon next to the clock with Open DriveFlix,
the remote address, Safe to unplug and Quit.

Checks:
- [ ] Double click `DriveFlix.exe`: no black window appears, your browser
      opens DriveFlix by itself, and the red play icon shows next to the
      clock (under the ^ arrow if hidden).
- [ ] Right click the icon: **Open DriveFlix** opens the browser; with
      remote access on, the remote address is listed and opens it.
- [ ] **Quit** from the icon stops DriveFlix (the page stops loading).
- [ ] Admin, **Server status**: drive space looks right for your 952 GB
      drive, and "Last backup" shows a time a minute after starting.
- [ ] Choose **Safe to unplug** (tray icon or Admin page): a message says
      it is safe and the icon disappears. Unplug, replug, start again: everything is there.
- [ ] The yank test: while a video plays, pull the drive out. Plug it back
      in and start DriveFlix. It starts normally (if the database was
      damaged, Admin shows a yellow note that it was restored from a
      backup). Progress is kept to within about 10 seconds.
- [ ] Fresh setup test (optional): unzip a new release onto a spare USB
      stick, start it, create the admin, turn on remote access, play a
      movie. Under 15 minutes following `README.txt` on the drive.

## v1 acceptance (from docs/LAUNCH.md)

- [ ] Second PC that has never seen the drive: ready in under 10 seconds
- [ ] Drive letter changed: library and posters intact
- [ ] Firewall prompt (only with LAN access on) and SmartScreen "Run anyway"
- [ ] Plays and seeks on iPhone, Android, Windows Chrome/Edge, Mac Safari
- [ ] Remote playback over cellular in a plain browser, no app
- [ ] Two remote streams at once without buffering
- [ ] Download to iPhone Files and Android; plays in airplane mode
- [ ] 6 wrong passwords lock the account; the lock expires; the log shows it
- [ ] Yank the drive mid stream, replug, restart: database OK, progress kept
- [ ] TMDB attribution on the About page

## Look and feel update (Nov 16)

DriveFlix now grabs a picture from each video (about 20% in, skipping
black frames) and uses it for tiles, episode rows and the big banner when
TMDB has no artwork. Tiles are landscape like Netflix, with 2 per row on
phones up to 6 on wide screens; the page never scrolls sideways.

Checks:
- [ ] After updating, give it a minute after the first scan: every tile
      shows a picture from the video (Admin, Show log says "thumbnails
      made").
- [ ] Phone (portrait and landscape), tablet and a wide PC monitor: no
      sideways scrolling of the page, no odd borders at the edges, rows
      swipe sideways on touch and show arrow buttons on hover with a mouse.
- [ ] Title pages show the picture across the top and a picture for each
      episode.

## Kids accounts, Videos, My List and settings (Nov 17)

After updating, DriveFlix fetches each title's age rating from TMDB once
(this takes a minute or two the first time). Kids accounts use those
ratings: G movies and TV-Y, TV-Y7 and TV-G shows are allowed. Anything
without a rating stays hidden unless it is in Media\Videos\Kids or you
allow it on its page.

Checks:
- [ ] Admin, Settings: the TMDB key shows as saved ("ends in ...").
      Pasting a new key works without restarting.
- [ ] Admin, Accounts: "Add another account", tick "Kids account". Sign in
      as that account on a phone: the logo says Kids, tiles are bigger,
      Videos comes first, and only kid-safe titles appear on Home, Movies,
      Shows, Videos and Search.
- [ ] As the kids account, open a grown up movie's address directly
      (copy /title/123 from your own account): it says not found.
- [ ] On a grown up title's page (as admin), pick "Always allow for
      kids": it appears for the kids account. "Always hide from kids"
      hides a G title.
- [ ] Make Media\Videos\Kids\Some Collection with two MP4s named 001 - ...
      and 002 - ...: after a scan (Admin, Library, Scan now) it shows in
      Videos as one tile, in that order, and for the kids account.
- [ ] A yt-dlp download with its .info.json and .jpg next to it shows the
      video's real title, description and picture.
- [ ] "+ My List" on a title adds it to the My List row on Home and the My
      List page; each account has its own list.
- [ ] Player: change the volume, turn subtitles on, close, open another
      video: same volume and subtitles. Speed menu (1.5x) and picture in
      picture work in Chrome and Edge; picture in picture on iPhone Safari.
- [ ] Settings: turn on LAN access, restart, and open
      http://<PC address>:8484 from a phone on the same Wi-Fi.
- [ ] Video categories: make Media\Videos\Science\Space\001 - Planets.mp4
      and Media\Videos\History\Rome\001 - Founding.mp4, scan: the Videos
      page shows Science and History buttons and headings. Kids\Math\...
      shows a Math button for the kids account.

## Resume, data saver, posters (Nov 17)

- [ ] Watch a movie for a few minutes on the phone, go back, open it again:
      it picks up where you left off, with a "Start over" button at the top.
      Same on the PC.
- [ ] Videos named "Day 1 ... Day 30" list in number order (rescan first).
- [ ] Admin, Settings, Data saver: copies are being made ("x ready, y to
      go"). Let it run; the PC should stay responsive while it works.
- [ ] Away from home (phone on mobile data): the player shows a "Data
      saver" badge. The gear menu switches between Auto, Full quality and
      Data saver without losing your place.
- [ ] Download on a phone offers "Smaller (data saver)" or "Full quality".
- [ ] Movies and shows show their posters; video collections stay wide.
      Recently Added is gone from Home.
- [ ] On a phone the sections are in a tab bar along the bottom.
- [ ] On the phone through the internet address: Admin shows "Admin is
      turned off on this address" with steps, and title pages have no
      Manage section. Through the Tailscale app address (http://driveflix)
      admin works, including "Always allow for kids".

## Intro, profiles and glass look (Nov 17)

- [ ] Opening DriveFlix plays the short DriveFlix title animation once per
      visit (tap to skip), and again right after signing in.
- [ ] After signing in on a device (with "Remember this device"), Sign out
      / Switch profile shows "Who's watching?" with a colored face for each
      account. Tapping one asks only for the password. Manage profiles
      removes a face from this device only.
- [ ] Glass look on iPhone Safari and Android Chrome: frosted header,
      floating tab bar at the bottom, frosted menus and player buttons.
      Scrolling stays smooth on the phone.

## Profiles under one sign in (Nov 17)

After updating, every account becomes one profile with its name; old kids
logins keep working as kids profiles.

- [ ] Sign in once, open the menu, Manage profiles, add a kids profile
      ("Little kids" or "Kids"). Pick it: kids look, only allowed titles.
- [ ] From the kids profile, Switch profile, pick the grown up profile: it
      asks for the account password. Wrong password is refused.
- [ ] Give the grown up profile a PIN; picking it asks for the PIN.
- [ ] From the grown up profile, open a PG movie, Manage this title,
      "Always allow for kids": the kids profile now sees it.
- [ ] Continue Watching and My List are separate for each profile.
- [ ] On the kids profile, typing /admin in the address bar shows nothing
      useful (admin is refused).

## Polish and robustness pass (Nov 29)

Player
- [ ] PC: clicking the picture pauses and plays; Ctrl+F still opens the
      browser's find box; Esc closes the player menus.
- [ ] Phone: double tap the right side skips 10 seconds, the left side
      goes back; a single tap shows or hides the controls.
- [ ] Start an episode in full screen and let it end: the next episode
      plays and full screen stays on.
- [ ] After three episodes in a row without touching anything, "Still
      watching?" appears and nothing more is downloaded.
- [ ] Gear, Sleep timer, 15 minutes: playback stops by itself.
- [ ] Phone lock screen (and Bluetooth headphones): play, pause and skip
      buttons work and show the title.
- [ ] iPhone with the app added to the home screen: the header and the
      player buttons are not hidden under the notch or home bar.

Kids and profiles
- [ ] Give the kids profile a 30 minute daily limit, watch on it: a
      "minutes left" note appears near the end and then "That is all for
      today". Manage profiles, edit, "Give more time today" works.
- [ ] Manage profiles, edit a profile, Show: lists what it watched.
- [ ] From the kids profile, switching to any other profile asks for the
      account password. Six wrong PINs in a row lock the PIN for 5 minutes.
- [ ] Delete a kids profile while a tablet is on it: that tablet is signed
      out.

Hosting
- [ ] Account, Signed in devices: shows your phone and PC; Sign out works.
- [ ] Admin: Library size line, and "Back up now" updates Last backup.
- [ ] Settings, "Away from home, always use the data saver copy": on
      mobile data the player has no Full quality choice.
- [ ] While someone is watching, Settings shows data saver copies
      "waiting while someone is watching".
- [ ] Unplug safety: with DriveFlix running, rename Media\Movies to
      something else, press Scan now, rename it back, Scan now again:
      nothing is lost (watch progress and kids choices are still there).
- [ ] Turn on airplane mode after one visit: DriveFlix still opens to the
      Downloads page, and comes back by itself when the connection returns.

## Several viewers, visuals and motion (Nov 29, second pass)

Several people at once (the part that could not be measured without the
real drive and internet line)
- [ ] Three or four devices playing different movies at home at the same
      time: no stutter, and the drive does not sound like it is working
      hard (streams now read the drive in 1 MB chunks).
- [ ] Two phones on mobile data watching at once: both play without long
      pauses. Streams away from home are sent about 3 times faster than
      they play (after a 12 second head start), so one viewer cannot use
      the whole upload.
- [ ] Away from home, skip to the middle of a movie: it starts within a
      few seconds.

Look and motion
- [ ] Chrome, Edge, Safari: tapping a poster grows it into the title
      page; moving between Home, Shows and Movies cross fades. Firefox
      simply switches pages (that is expected).
- [ ] Home banner changes every 9 seconds, stops while the mouse is over
      it, and the small bars pick a title.
- [ ] PC: pointing at a poster shows its name, rating and year.
- [ ] Rows lower on Home rise into place as you scroll to them.
- [ ] Player seek bar: red for watched, lighter for loaded, and the time
      shows above the pointer.
- [ ] "+ My List" shows a short "Added to My List" message.
- [ ] Phone settings, Reduce Motion on: no intro fly through, no banner
      rotation, pages switch without animation.

## Updates from the Admin page (Nov 29)

One time first: make the GitHub repository public (Settings, Danger Zone,
Change visibility), and put this build's DriveFlix.exe on the drive by hand.
Builds before this one cannot update themselves.

- [ ] Admin shows an Updates card with "You have the latest version".
- [ ] After the next release: Check now shows the new build number, its
      size and the list of changes. Nothing installs by itself.
- [ ] Update now: progress shows, DriveFlix restarts, the page reloads by
      itself within about a minute and Server status shows the new version.
- [ ] You are still signed in, and the tray icon is back.
- [ ] DriveFlix.exe.old sits next to DriveFlix.exe on the drive afterwards.
- [ ] Windows SmartScreen or antivirus does not block the restart. If it
      does, tell Claude what the message said.
- [ ] Over Tailscale from the phone: the same button works.
- [ ] Unplug the internet and press Check now: a plain message, no crash.

## Phone smoothness (Nov 29, from the screen recording)

- [ ] iPhone, opened from the home screen icon: the titles "Shows", "Movies"
      and "Videos" sit clearly below the DriveFlix logo, not under it.
- [ ] Home, then Movies, then Home again: Home is there at once with its
      pictures, no grey fade and no empty boxes.
- [ ] First visit to a page: pictures fade in softly instead of popping.
- [ ] Tapping a poster cross fades to the title page; no huge zoomed picture.
- [ ] A title with a long description shows four lines and "Read more";
      Play is visible without scrolling.
- [ ] Scrolling Home and long episode lists feels smooth.
- [ ] Switch to a kids profile: nothing from the adult profile flashes up.

## Phone polish, second pass (Nov 29)

Check Admin, Server status first: the version must be build 59 or newer. If
it is older, the drive still has an old DriveFlix.exe and none of this shows.

- [ ] Tapping Home, Shows, Movies, Videos, My List: only the page glides in
      from the side of the tab you tapped. The DriveFlix bar at the top and
      the tab bar at the bottom do not move, flicker or double.
- [ ] The first tap on Shows or Movies after opening already has posters.
- [ ] Open a title, then go back (button or edge swipe): you are back at the
      same scroll position, with no second animation after the swipe.
- [ ] Episode lists: the whole episode name shows (up to three lines), the
      length is under it, and the description runs the full width below.
- [ ] Video collections: names no longer repeat their file number.
- [ ] Scroll any page: words passing under the top bar and the tab bar are
      not readable through them.
- [ ] Shows and Movies: the three pickers read "All genres", "Show all" and
      "A to Z" with nothing cut off.

## Player on the phone (Nov 29)

- [ ] Play a video on the iPhone: it stays in the DriveFlix player. Apple's
      own player never takes over, with the phone upright or sideways.
- [ ] Upright: one row of controls (play, time, settings, next). Skip back
      and forward sit either side of the big play button.
- [ ] Tap the gear: the menu is a sheet across the screen, fully visible,
      with Quality, Speed and Sleep timer. Nothing hangs off the left edge.
- [ ] Change quality upright and sideways: the video carries on from the
      same place.
- [ ] Turn the phone sideways: the picture fills the screen with the same
      controls.
- [ ] No strip of grey under the player.

## No zooming (Nov 29)

- [ ] iPhone and iPad: pinching with two fingers does not zoom, anywhere
      (home, a title, the player, the profile picker).
- [ ] Double tapping does not zoom. In the player a double tap on the left
      or right still skips 10 seconds.
- [ ] Tapping a text box (search, sign in, a PIN) does not zoom the page in.
- [ ] Rows still swipe sideways, pages still scroll, and the seek bar still
      drags.
