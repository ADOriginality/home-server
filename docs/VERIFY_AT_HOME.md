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
