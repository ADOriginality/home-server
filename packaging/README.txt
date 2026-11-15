DriveFlix
=========

Your personal movie and show server, running entirely from this drive.

Starting it
-----------
1. Double click "Start DriveFlix.bat" (or DriveFlix.exe).
2. The first time on a new PC, Windows may show two prompts:
   - SmartScreen ("Windows protected your PC"): click "More info", then "Run anyway".
     DriveFlix is not code signed yet, so Windows does not recognize it.
   - Windows Firewall: click "Allow". This only matters if you turn on LAN access.
3. Your browser opens http://127.0.0.1:8484/

To stop DriveFlix, close its window.

Folders
-------
DriveFlix.exe   the server (the web interface is built in)
bin\            ffmpeg and ffprobe, used for playback and scanning
config\         settings (created on first start: driveflix.yaml)
data\           database, posters, logs (created on first start)
Media\Movies\   movies:  Title (Year)\Title (Year).mp4
Media\Shows\    shows:   Show (Year)\Season 01\Show (Year) - S01E01.mp4
Rips\           raw rips waiting to be converted
Tools\          HandBrake portable and other helpers

Everything stays on this drive. Nothing is installed on the computer, so the
drive works the same under any drive letter on any Windows 10 or 11 PC.

Updating
--------
Replace DriveFlix.exe with the new one. Your data, config and Media folders
are never touched by an update.
