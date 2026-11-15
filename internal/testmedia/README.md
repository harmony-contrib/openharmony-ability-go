`video.mp4` is a generated two-second 64×48 H.264 / YUV420P fixture, red then
blue, with no audio. It exercises AVPlayer memory/file sources and paused seek.

```sh
ffmpeg -f lavfi -i 'color=c=red:s=64x48:r=10:d=1' \
  -f lavfi -i 'color=c=blue:s=64x48:r=10:d=1' \
  -filter_complex '[0:v][1:v]concat=n=2:v=1:a=0[out]' -map '[out]' \
  -c:v libx264 -pix_fmt yuv420p -g 10 -movflags +faststart video.mp4
```

The probe uses decoded pixel checks, not screenshots or mocked frames. It does
not validate streaming protocols, audio/video sync, HDR, or every codec.
