# Local RTSP test streams

## How the test setup works

FFmpeg generates a short synthetic test pattern and loops it in real time. Each of three FFmpeg publisher processes encodes that video as low-resolution H.264 and publishes it over RTSP/TCP to MediaMTX. MediaMTX serves the independent paths for viewing in VLC or probing with FFprobe.

```text
Synthetic MP4 -> FFmpeg publisher -> MediaMTX -> RTSP/TCP -> VLC or FFprobe
```

MediaMTX binds only to `127.0.0.1:8554`; these test streams are available on this Mac only and are not exposed to the LAN or internet. The configuration disables RTSPS, RTMP, HLS, WebRTC, SRT, MoQ, and the optional management/metrics services.

The sample is produced by FFmpeg's built-in `testsrc2` generator. It is synthetic and uses no downloaded footage or third-party video, so there is no external video license to attribute. It is not intended to look like real CCTV footage.

## Start and stop

From the repository root:

```sh
./scripts/start-test-streams.sh
./scripts/stop-test-streams.sh
```

The start script generates `media/sample-cctv.mp4` on first run if it is missing. It starts MediaMTX and all three publishers, then uses FFprobe to confirm each video is readable. To start only one publisher after MediaMTX is running:

```sh
./scripts/publish-stream.sh camera1
```

## Available streams

- `rtsp://localhost:8554/camera1`
- `rtsp://localhost:8554/camera2`
- `rtsp://localhost:8554/camera3`

Each path is an independent RTSP session and publisher process. All three currently reuse the same synthetic source video.

## Requirements

- MediaMTX
- FFmpeg with the `libx264` encoder
- FFprobe (normally installed with FFmpeg)
- macOS command-line tools `lsof` and `ps`

The scripts resolve paths from their own locations, so they can be run from any working directory. They store project-owned PIDs under `.runtime/` and logs under `logs/`; both are ignored by Git.

## Troubleshooting

- **Port 8554 is already in use:** inspect the reported PID and stop the conflicting service yourself. The scripts intentionally do not terminate an untracked process.
- **MediaMTX rejects its configuration:** run `mediamtx --validate-conf test-streams/config/mediamtx.yml` and compare the installed MediaMTX version with the one used for validation.
- **FFmpeg cannot publish:** inspect `test-streams/logs/camera1.log` (or the relevant camera log) and `test-streams/logs/mediamtx.log`.
- **FFprobe cannot read the stream:** confirm MediaMTX and the publisher are running with `./scripts/start-test-streams.sh`, and use RTSP over TCP.
- **A PID file is stale:** the stop/start scripts validate both the PID and its command line. A PID that no longer belongs to the expected project process is left untouched and its stale PID file is discarded.
- **The video is missing or corrupt:** run `./scripts/generate-sample-video.sh`; it creates the synthetic file without downloading anything.
