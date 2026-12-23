# Local RTSP test scripts

The scripts manage only processes they start and record under `test-streams/.runtime/`. They check the process command before stopping a PID, and they do not kill processes that do not match the project's MediaMTX config or FFmpeg stream URL.

From the repository root:

```sh
./scripts/start-test-streams.sh
./scripts/stop-test-streams.sh
```

`start-test-streams.sh` creates the synthetic MP4 if it is missing, starts MediaMTX, starts the three FFmpeg publishers, and probes each RTSP URL with FFprobe. Logs and PID files are stored under `test-streams/` and ignored by Git.

Individual helpers:

- `generate-sample-video.sh` creates the synthetic test pattern.
- `start-mediamtx.sh` starts the local RTSP server.
- `publish-stream.sh camera1|camera2|camera3` starts one publisher.
- `stop-test-streams.sh` stops the three publishers before MediaMTX.
