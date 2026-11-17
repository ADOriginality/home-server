Put other videos here, such as lessons or clips. Each folder is a
collection and shows up as one tile, with its videos played in name order:

  Woodworking\001 - Sharpening a chisel.mp4
  Woodworking\002 - Dovetails.mp4

Kids
----
Anything inside the Kids folder is safe for kids accounts:

  Kids\Sign Language\001 - Colors.mp4
  Kids\Sign Language\002 - Animals.mp4

Videos outside Kids are hidden from kids accounts unless you choose
"Always allow for kids" on the collection's page in DriveFlix.

Titles and pictures
-------------------
The video's file name is its title. Start names with 001, 002 and so on to
set the order. A picture with the same name (.jpg, .png or .webp) is used as
its tile, and a .description or .info.json file next to it gives the title and
description. yt-dlp writes these when run with:

  --write-info-json --write-description --write-thumbnail

Only download videos you have the right to keep. MP4 (H.264 + AAC) plays
everywhere; convert anything else with HandBrake first.
