Put other videos here, such as lessons or clips.

Categories and collections
--------------------------
The first folder is the category (History, Math, Science, Nature, Fitness
and so on). Folders inside a category are collections, and each collection
shows up as one tile. Videos play in name order.

  Science\Space\001 - The Planets.mp4
  Science\Space\002 - The Moon.mp4
  Science\Volcanoes.mp4                (loose videos make a "Science" tile)
  Fitness\Morning Stretch\001 - Day 1.mp4

The Videos page has a button for each category.

Kids
----
Anything inside the Kids folder is safe for kids accounts. Inside Kids the
same rule applies, first folder is the category:

  Kids\Math\Counting\001 - One to Ten.mp4
  Kids\Sign Language\Colors\001 - Red.mp4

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
