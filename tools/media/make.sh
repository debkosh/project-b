#!/bin/bash
# Makes the clips drive_first_app.py's codecs part plays (codec_checks), one codec to a file
# so a failure names its codec: two seconds of ffmpeg's test pattern or a tone, small and
# low, kept in git. Run it again only to change a clip:
#   tools/media/make.sh      (needs an ffmpeg with libx264, libvpx, libaom, libopus,
#                             libvorbis and libmp3lame)
set -euo pipefail
cd "$(dirname "$0")"
v=(-f lavfi -i testsrc=size=96x64:rate=15:duration=2 -pix_fmt yuv420p -an)
a=(-f lavfi -i sine=frequency=440:sample_rate=48000:duration=2 -ac 1 -vn)
ff() { ffmpeg -hide_banner -loglevel error -y "$@"; }
ff "${v[@]}" -c:v libx264 -profile:v baseline -movflags +faststart h264.mp4
ff "${v[@]}" -c:v libvpx -b:v 64k vp8.webm
ff "${v[@]}" -c:v libvpx-vp9 -b:v 64k vp9.webm
ff "${v[@]}" -c:v libaom-av1 -cpu-used 8 -b:v 64k -movflags +faststart av1.mp4
ff "${a[@]}" -c:a aac -b:a 32k -movflags +faststart aac.m4a
ff "${a[@]}" -c:a libmp3lame -b:a 32k mp3.mp3
ff "${a[@]}" -c:a libopus -b:a 24k opus.webm
ff "${a[@]}" -c:a libvorbis -q:a 0 vorbis.ogg
ff "${a[@]}" -ar 16000 -c:a flac flac.flac
# The one with both, long enough to float: Chromium floats nothing of five seconds or less
# (drive_android.py's video_as_the_app_is_left).
ff -f lavfi -i testsrc=size=320x180:rate=10:duration=8 -f lavfi -i sine=frequency=440:sample_rate=48000:duration=8 \
  -pix_fmt yuv420p -c:v libvpx -b:v 48k -ac 1 -c:a libopus -b:a 16k film.webm
ls -l film.webm h264.mp4 vp8.webm vp9.webm av1.mp4 aac.m4a mp3.mp3 opus.webm vorbis.ogg flac.flac
