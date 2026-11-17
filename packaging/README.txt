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

Kids accounts
-------------
In Admin, Accounts, choose "Add another account" and tick "Kids account".
A kids account only sees G movies, TV-Y, TV-Y7 and TV-G shows, videos in
Media\Videos\Kids, and titles you set to "Always allow for kids". Anything
without a rating stays hidden. The server enforces this, so a copied link
does not get around it.

Data saver
----------
DriveFlix makes a smaller 480p copy of each video in the background (about
450 MB an hour instead of 1.5 GB or more) and keeps them in data\saver.
Away from home it plays those automatically to save mobile data; the gear
button in the player switches quality. Turn this off or delete the copies
in Admin, Settings.

Updating
--------
Replace DriveFlix.exe with the new one. Your data, config and Media folders
are never touched by an update.
