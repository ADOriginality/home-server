DriveFlix
=========

Your personal movie and show server, running entirely from this drive.

Starting it
-----------
1. Double click DriveFlix.exe (or "Start DriveFlix.bat").
2. The first time on a new PC, Windows may show two prompts:
   - SmartScreen ("Windows protected your PC"): click "More info", then "Run anyway".
     DriveFlix is not code signed yet, so Windows does not recognize it.
   - Windows Firewall: click "Allow". This only matters if you turn on LAN access.
3. Your browser opens http://127.0.0.1:8484/ . The first time, it asks you
   to create the admin account.

Stopping and unplugging
-----------------------
DriveFlix runs in the background with a red play icon next to the clock
(click the ^ arrow if you do not see it). Right click it for Open DriveFlix,
the remote address, Safe to unplug and Quit.

Before unplugging the drive, choose "Safe to unplug" from that icon (or
from Admin in DriveFlix). This saves everything.
If the drive is ever pulled out while DriveFlix runs, it restores its
database from the nightly backup in data\backups the next time it starts.

Folders
-------
DriveFlix.exe   the server (the web interface is built in)
bin\            ffmpeg and ffprobe, used for playback and scanning
config\         settings (created on first start: driveflix.yaml)
data\           database, posters, logs (created on first start)
Media\Movies\   movies:  Title (Year)\Title (Year).mp4  (MP4, H.264 + AAC)
Media\Shows\    shows:   Show (Year)\Season 01\Show (Year) - S01E01.mp4
Media\Videos\   other videos: Category\Collection\video.mp4 (Kids\ for kids accounts)
Rips\           raw rips waiting to be converted
Tools\          HandBrake portable and other helpers

Everything stays on this drive. Nothing is installed on the computer, so the
drive works the same under any drive letter on any Windows 10 or 11 PC.

Profiles and kids
-----------------
One sign in covers the whole family. After signing in, "Who's watching?"
shows the account's profiles (up to 6). Each profile has its own Continue
Watching and My List.

Add a kids profile with Manage profiles and pick what it can watch:
  Little kids   G movies and TV-Y shows
  Kids          adds TV-Y7 and TV-G
  Older kids    adds PG movies and TV-PG shows
  Teens         adds PG-13 movies and TV-14 shows
Videos in Media\Videos\Kids are always allowed, and anything without a
rating stays hidden. To allow or hide one title, open it from a grown up
profile and use Manage this title. Leaving a kids profile needs the
account password, and grown up profiles can be locked with a 4 digit PIN.
The server enforces all of this, so a copied link does not get around it.

Screen time: a kids profile can have a daily limit (Manage profiles, edit
the profile). When it is used up the video stops with "That is all for
today". A grown up can give more time, and can see what each profile has
watched, from the same screen.

Player
------
Tap or move the mouse to show the controls. On a phone, double tap the
left or right side to skip 10 seconds. The gear button has picture
quality, a sleep timer and whether the next episode plays by itself.
After three episodes in a row with nobody touching the player it asks
"Still watching?" so a forgotten phone does not use data all night.

Looking after it
----------------
Admin shows who is watching, drive space, the size of each part of the
library and a "Back up now" button (a backup is also made every day).
Account lists every device that is signed in, with a Sign out button for
each. In Settings, "Away from home, always use the data saver copy" keeps
full quality streams off your internet connection.
If the drive is bumped or a folder cannot be read during a scan, DriveFlix
keeps what it knew about those videos and looks again next time.

Data saver
----------
DriveFlix makes a smaller 480p copy of each video in the background (about
450 MB an hour instead of 1.5 GB or more) and keeps them in data\saver.
Away from home it plays those automatically to save mobile data; the gear
button in the player switches quality. Turn this off or delete the copies
in Admin, Settings.

Updating
--------
Open Admin on the PC (or over Tailscale) and look at Updates. DriveFlix
checks once a day whether a newer version exists and shows what changed.
Nothing installs until you press "Update now". It then downloads the new
DriveFlix.exe, checks it, restarts (about a minute; anyone watching is
paused) and the page reloads by itself.

If the new version does not start, DriveFlix puts the previous one back by
itself and tells you in Admin. The previous version is also kept on the
drive as DriveFlix.exe.old.

By hand: replace DriveFlix.exe with the one from the GitHub release. Your
data, config and Media folders are never touched by an update.

To stop the daily check, set update: auto_check: false in
config\driveflix.yaml. The button still works.
