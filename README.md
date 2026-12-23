# RTSP Stream Viewer

A responsive web application for adding RTSP camera streams and viewing multiple live feeds in a browser. The repository includes local RTSP test-stream infrastructure, a Go backend that converts RTSP video to MPEG-TS/MPEG-1 over WebSockets, and a React dashboard with independent JSMpeg players.

## Technology stack

- **Frontend:** React, TypeScript, Vite, Tailwind CSS
- **Backend:** Go
- **Video processing:** FFmpeg
- **Video transport:** WebSockets
- **RTSP test server:** MediaMTX
- **Browser video decoding:** JSMpeg with MPEG-TS/MPEG-1 video
- **Containerization and deployment:** Docker, Vercel (static frontend), Render (combined free-tier demo; prepared but not deployed)

## Architecture

The current backend video path is:

```text
Sample MP4 -> FFmpeg publisher -> MediaMTX -> RTSP URL
  -> Go API / FFmpeg processor -> WebSocket (binary MPEG-TS with MPEG-1 video)
  -> React dashboard -> independent WebSocket/JSMpeg player per camera -> HTML canvas
```

The Go API validates RTSP sources and stores stream registrations in memory. The first WebSocket viewer starts one FFmpeg process for that stream; additional viewers share its output through bounded queues. FFmpeg reads RTSP over TCP and writes MPEG-TS/MPEG-1 video to stdout. The backend forwards stdout as binary WebSocket messages. The React dashboard gives each registered camera its own player, socket, status, controls, and cleanup lifecycle; one camera's actions do not unmount the others.

For container-based local development, Docker Compose runs three synthetic FFmpeg publishers, MediaMTX, the Go API, and an Nginx-served React build. Its private Docker network gives MediaMTX a fixed address so the backend can keep its exact-IP RTSP allowlist. Nginx proxies API and WebSocket traffic on the same origin as the frontend.

## Project layout

```text
.
├── backend/                 # Go API, RTSP policy, FFmpeg manager, and backend Dockerfile
├── deployment/              # Combined Render image and supervised MediaMTX demo entrypoint
├── docs/                    # Roadmap and technical audit
├── docker-compose.yml       # Local all-in-one development stack
├── frontend/                # React + TypeScript + Vite app, Nginx proxy, and Dockerfile
├── render.yaml              # Render free web service blueprint
├── scripts/                 # Native local development helpers
└── test-streams/            # MediaMTX config, synthetic publisher image, and test notes
```

## Local development

### Prerequisites

Install Node.js/npm, Go, Git, FFmpeg with `libx264` and FFprobe, and MediaMTX. The local development environment has been checked and these tools are available. VLC is optional for manually viewing the RTSP feeds.

### Frontend

```sh
cd frontend
npm install
[ -f .env.local ] || cp .env.example .env.local
npm run dev
```

Vite prints the local URL, normally `http://localhost:5173`. For local development, API and WebSocket requests use Vite's same-origin proxy to `http://127.0.0.1:8080`; this avoids adding permissive CORS behavior to the Go API. Leave `VITE_API_BASE_URL` and `VITE_WS_BASE_URL` empty in `.env.local`.

To verify a production build:

```sh
cd frontend
npm run build
```

### Backend API

The backend uses Go's standard `net/http`, `log/slog`, `os/exec`, and context packages, plus Gorilla WebSocket. Start the Phase 2 test streams in one terminal:

```sh
./scripts/start-test-streams.sh
```

In another terminal, start the Go server with the example development configuration:

```sh
cd backend
[ -f .env ] || cp .env.example .env
set -a
. ./.env
set +a
go run ./cmd/server
```

The default listener is `127.0.0.1:8080`. Go does not automatically load `.env`; the commands above export its values in the current shell.

#### Run the full local preview

Start the services in three terminals, in this order:

```sh
# Terminal 1, from the repository root
./scripts/start-test-streams.sh
```

```sh
# Terminal 2, from the repository root
cd backend
[ -f .env ] || cp .env.example .env
set -a
. ./.env
set +a
go run ./cmd/server
```

```sh
# Terminal 3, from the repository root
cd frontend
[ -f .env.local ] || cp .env.example .env.local
npm install
npm run dev
```

Open the Vite URL (normally `http://localhost:5173`). In development the **Camera 1**, **Camera 2**, and **Camera 3** presets populate the dashboard directly; alternatively enter any RTSP/RTSPS URL and optional display name. The browser requests the Go API through Vite's `/health`, `/api`, and `/ws` proxies. The backend's WebSocket origin policy still sees the Vite origin and remains restricted to its configured development origins.

#### Run with Docker Compose

Docker Desktop and the Compose plugin are required. From the repository root:

```sh
docker compose up --build -d
docker compose ps
```

Open [http://127.0.0.1:5174](http://127.0.0.1:5174) and select the three demo presets. The RTSP server is published to `127.0.0.1:18554` for optional VLC/FFprobe checks; the browser presets use the private Docker address and do not send RTSP traffic directly. The backend, MediaMTX control API, and RTSP publishers are not exposed on public interfaces. These alternate host ports avoid common conflicts with native development services on 5173/8080/8554.

```sh
curl -fsS http://127.0.0.1:5174/health
ffprobe -v error -rtsp_transport tcp -select_streams v:0 \
  -show_entries stream=codec_name,width,height \
  -of default=noprint_wrappers=1 rtsp://127.0.0.1:18554/camera1
docker compose logs -f backend
docker compose down
```

The three Docker publishers generate distinct FFmpeg `testsrc2` patterns in real time; no video file is downloaded or required. Compose health checks gate the startup of dependent services. The Docker backend runs as a non-root user and its `RTSP_ALLOWED_ENDPOINTS` permits only the private MediaMTX IP and port. To use a different Docker subnet, update that address, the allowlist, and the frontend demo URLs together in `docker-compose.yml`.

## Free hosted demo (prepared, not deployed)

The prepared no-cost topology is a Vercel Hobby static frontend plus one Render Free Docker web service. That single backend container runs Go, MediaMTX, and three local synthetic publishers; RTSP remains bound to container loopback and is not exposed publicly. Production accepts only the three configured camera paths. The publisher supervisor retries an exited synthetic publisher after two seconds, while the browser still requires a manual **Reconnect** after its WebSocket closes.

There is **no live URL yet**: no GitHub remote or cloud service has been created. The Render blueprint is [`render.yaml`](render.yaml); its Docker context is the repository root and its image is [`deployment/Dockerfile`](deployment/Dockerfile). After publishing the repository:

1. Import it in Render using the Blueprint flow and keep the service on the `free` plan. Set `HTTP_ALLOWED_ORIGINS` and `WS_ALLOWED_ORIGINS` to the exact Vercel origin (for example, `https://your-project.vercel.app`); do not use `*`.
2. Import the same repository in Vercel with `frontend/` as the root, `npm run build` as the build command, and `dist` as the output directory.
3. Set Vercel build environment variables: `VITE_API_BASE_URL=https://YOUR-RENDER-SERVICE.onrender.com`, `VITE_WS_BASE_URL=wss://YOUR-RENDER-SERVICE.onrender.com`, and `VITE_DEMO_STREAM_URLS=rtsp://127.0.0.1:8554/camera1,rtsp://127.0.0.1:8554/camera2,rtsp://127.0.0.1:8554/camera3`. Those loopback RTSP URLs are resolved by Go inside the combined service, not by the visitor's computer.
4. Once Vercel assigns the final domain, update both Render origin allowlists to that exact origin, redeploy, then verify the public `/health` endpoint and all three video canvases.

This is a best-effort assessment demo, not a dependable production service. Render Free currently provides 0.1 CPU and 512 MB RAM, spins down after 15 minutes without inbound traffic, and may take about a minute to wake. Render also documents a 5 GB included bandwidth allowance; streaming multiple feeds can consume it quickly. A local Apple Silicon Docker sample with three active feeds measured 216.1 MiB and 35.6% CPU at one observation, so that measurement does **not** establish that the 0.1-CPU hosted plan can deliver smooth three-stream playback. Verify hosted performance and usage before sharing the demo. Do not add a payment method or upgrade under the current $0 budget; the free service may be suspended if included quotas are exhausted.

Frontend environment values:

| Variable | Local default | Description |
| --- | --- | --- |
| `VITE_API_BASE_URL` | empty | HTTP API origin. Empty uses same-origin paths and the Vite development proxy. Set an `https://` origin when the deployed frontend calls a separate backend. |
| `VITE_WS_BASE_URL` | empty | WebSocket origin. Empty derives `ws://` or `wss://` from the API origin/current page. Set `wss://` when using a separate HTTPS backend. |
| `VITE_DEMO_STREAM_URLS` | empty | Optional comma-separated demo RTSP URLs. Defaults to the three local test URLs only in development; production shows no local presets unless configured. |

When deploying the frontend and backend on different origins, configure `HTTP_ALLOWED_ORIGINS` and `WS_ALLOWED_ORIGINS` with the exact deployed frontend origin. The backend supports explicit-origin HTTP CORS preflights and does not allow wildcard origins or credentials. The local Docker Nginx proxy instead keeps browser API and WebSocket traffic same-origin.

#### HTTP endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/health` | Return backend health. |
| `POST` | `/api/streams` | Register an allowed RTSP URL; does not start FFmpeg yet. |
| `GET` | `/api/streams` | List registered stream IDs and statuses. URLs and credentials are not returned. |
| `DELETE` | `/api/streams/{id}` | Remove the stream and stop its FFmpeg process, if running. |
| `GET` | `/ws/streams/{id}` | Start/reuse FFmpeg and stream binary video messages. |

Example requests (run from another terminal):

```sh
curl -sS http://127.0.0.1:8080/health

curl -sS -X POST http://127.0.0.1:8080/api/streams \
  -H 'Content-Type: application/json' \
  -d '{"url":"rtsp://127.0.0.1:8554/camera1"}'

curl -sS http://127.0.0.1:8080/api/streams
curl -sS -X DELETE http://127.0.0.1:8080/api/streams/STREAM_ID
```

Successful responses wrap their payload in `data`; errors contain `error.code` and a user-safe `error.message`. The POST response returns the ID to use in the WebSocket path. In a browser served from Vite, connect to `ws://127.0.0.1:8080/ws/streams/STREAM_ID`; the browser's `Origin` must be allowed by `WS_ALLOWED_ORIGINS`.

The end-to-end integration test uses the local MediaMTX server and verifies the WebSocket payload with FFprobe:

```sh
cd backend
RTSP_INTEGRATION_URL=rtsp://127.0.0.1:8554/camera1 \
  go test -run TestWebSocketMPEGTSIntegration -count=1 -v ./internal/httpapi
```

#### Backend configuration

Copy [`backend/.env.example`](backend/.env.example) to `backend/.env`. Main settings:

| Variable | Default | Description |
| --- | --- | --- |
| `HTTP_ADDR` | empty | Optional listener override. Defaults to `127.0.0.1:8080` in development; production binds to `:$PORT`. |
| `PORT` | `8080` | Hosting platform listener port; production binds on all interfaces. |
| `APP_ENV` | `development` | Development permits only the known local camera paths; production requires the RTSP allowlist. |
| `FFMPEG_PATH` | `ffmpeg` | FFmpeg executable name or path. |
| `MAX_ACTIVE_STREAMS` | `8` | Maximum registered streams and concurrent FFmpeg processes. |
| `MAX_VIEWERS_PER_STREAM` | `4` | Maximum WebSocket viewers sharing one process. |
| `HTTP_ALLOWED_ORIGINS` | local Vite origins in development | Exact browser origins permitted to call the HTTP API; configure explicitly in production. |
| `WS_ALLOWED_ORIGINS` | `http://localhost:5173,http://127.0.0.1:5173` in development | Exact browser origins permitted to open WebSockets. |
| `RTSP_ALLOWED_ENDPOINTS` | empty | Production-only, comma-separated literal `IP:port` endpoints, such as `192.168.1.50:554`. |
| `RTSP_ALLOWED_PATHS` | empty | Optional comma-separated exact paths, e.g. `/camera1,/camera2,/camera3`; production rejects credentials and query strings when this allowlist is configured. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error`; logs are structured JSON. |

#### FFmpeg conversion

The backend starts FFmpeg directly with `os/exec` (no shell) using RTSP/TCP, a five-second socket I/O timeout, no audio, a 640×360/25 fps output, MPEG-1 video, and an MPEG-TS container on stdout. In simplified form:

```sh
ffmpeg -rtsp_transport tcp -timeout 5000000 -i INPUT_RTSP_URL \
  -an -vf 'scale=640:360,fps=25' -c:v mpeg1video -pix_fmt yuv420p \
  -r 25 -b:v 800k -bf 0 -f mpegts pipe:1
```

Stderr is drained separately and credentials in RTSP URLs are redacted before diagnostic lines are logged. The URL itself is not returned by the API or written to application logs.

The important flags are: `-rtsp_transport tcp` keeps RTSP media on one reliable TCP connection; `-timeout 5000000` bounds RTSP socket I/O at five seconds; `-an` removes audio; the video filter normalizes dimensions and frame rate; `mpeg1video` plus `mpegts` produces the container/codec combination JSMpeg expects; and `pipe:1` sends the binary container to Go's stdout reader. FFmpeg stderr is a separate pipe.

#### Backend checks

```sh
cd backend
go test ./...
go vet ./...
go test -race ./...
go build ./...
```

The integration test is skipped unless `RTSP_INTEGRATION_URL` is set. Run the test-stream server before enabling it. From `frontend/`, run `npm run lint` and `npm run build`.
The FFmpeg failure-path integration test uses a briefly reserved, then closed, loopback port:

```sh
cd backend
RTSP_UNREACHABLE_INTEGRATION=1 \
  go test -run TestUnreachableRTSPSourceIntegration -count=1 -v ./internal/stream
```

#### Live publisher interruption check

The local dashboard was verified with all three streams active. Stopping only camera2's managed publisher changed its card to **Disconnected** within the 30-second browser-test deadline; camera1 and camera3 remained live and continued rendering changing frames. After camera2 was restarted, its **Reconnect** control restored live playback without affecting the other cards.

To repeat this check, start the test infrastructure and both application servers as above, add all three local presets in the browser, then stop and restart only camera2:

```sh
bash -c 'source scripts/test-streams-common.sh; stop_managed_process "$(pid_file_for_stream camera2)" publisher "camera2 publisher" camera2'
./scripts/publish-stream.sh camera2
```

Select **Reconnect** on Camera 2 after its publisher is back. Remove all three cards at the end to close their WebSockets and backend FFmpeg processors. Verify the backend registry is empty with `curl -fsS http://127.0.0.1:8080/api/streams`; the project-managed RTSP publishers can remain running.

#### Security and current limitations

- Development accepts only `rtsp://localhost:8554/camera1`, `camera2`, or `camera3` (loopback IP variants are also accepted). Production requires an exact allowlisted literal IP and port; DNS hostnames are rejected to avoid DNS rebinding. When `RTSP_ALLOWED_PATHS` is set, the path must also match exactly, and credentials/query strings are rejected. A private camera endpoint is usable only if explicitly added to both allowlists.
- HTTP and WebSocket origins are matched against separate exact allowlists; production has no default allowed origins. The restricted demo allows only three loopback camera paths and caps registrations at three, but its API has no authentication. Do not use it to expose private camera feeds or sensitive video.
- RTSP credentials are never logged or returned, but FFmpeg receives its input URL as a process argument, which may be visible to local users through process inspection. Avoid putting the service on a shared host until credential handling is hardened.
- The allowlist validates the URL passed to FFmpeg; it is not a network firewall. Enforce outbound network restrictions in production as defense in depth, including against a trusted RTSP server that might redirect FFmpeg to another destination.
- Registrations are in-memory and disappear on restart. One FFmpeg process is shared per stream; a slow viewer is disconnected when its bounded output queue fills. Limits are configurable.
- The frontend bundles `@cycjimmy/jsmpeg-player` version 7.0.0 (MIT license), based on the original JSMpeg project. It decodes MPEG-TS containing MPEG-1 video; video is delivered over WebSockets, not HLS or WebRTC.
- Pausing destroys the JSMpeg instance and closes its WebSocket. The backend stops FFmpeg when the last viewer disconnects. Resuming opens a fresh WebSocket and returns to the live feed instead of decoding old buffered data.
- Each camera card is keyed by its backend registration ID. Updating another card does not recreate its player. The stream source label strips user information so RTSP credentials are not displayed.
- A stream is marked live only after JSMpeg decodes its first video frame. The player has a bounded 15-second first-frame deadline and does not automatically retry. If the RTSP publisher stops during playback, FFmpeg exits on its RTSP I/O timeout, the WebSocket closes, and the card becomes **Disconnected**; after the source returns, **Reconnect** starts a fresh live session. This path was verified locally for camera2 while cameras1 and 3 continued playing.
- The dashboard supports independent play/pause, reconnect, removal, and browser fullscreen. Removing a card closes its player/socket and calls the backend DELETE endpoint; removal failures keep the card visible with an error so the user can retry.
- The statistics are derived from card state only; no latency, frame-rate, or bandwidth metrics are fabricated. Backend health is checked on page load and after relevant failures, without continuous polling.
- The backend currently limits registrations to eight streams and four viewers per stream by default; the hosted blueprint limits registrations to three. The dashboard does not hard-code that value; it presents the backend's resource-limit response and asks the user to remove a stream.
- Pausing unmounts the JSMpeg instance and closes the WebSocket, releasing the viewer slot (and FFmpeg process if it was the last viewer). Resuming starts a new live connection rather than replaying buffered video.
- Each active camera consumes a browser WebSocket/decoder and backend stream capacity. There is no automatic reconnect loop, cross-tab coordination, persistence, or authentication; registrations disappear when the Go process restarts. These are not requirements for the assessment MVP. Before public production use, choose access/rate controls and harden credential handling rather than exposing unrestricted source registration.

### Local RTSP test environment

The test architecture is:

```text
FFmpeg-generated synthetic MP4
  -> three FFmpeg H.264 publishers (real-time, looped, RTSP/TCP)
  -> MediaMTX (RTSP/TCP on 127.0.0.1:8554)
  -> VLC or FFprobe
```

MediaMTX receives each publisher on its own path and makes the path readable as an RTSP stream. The server binds to loopback only, so the URLs are not available to other computers. RTSPS, RTMP, HLS, WebRTC, SRT, MoQ, and optional MediaMTX services are disabled. The generated clip uses FFmpeg's `testsrc2`; it contains no downloaded footage and has no external video license.

Start and stop the whole local environment from the repository root:

```sh
./scripts/start-test-streams.sh
./scripts/stop-test-streams.sh
```

The start script generates the ignored sample video on first run, validates the MediaMTX config, starts the server and three publishers, and confirms each stream with FFprobe. Detailed instructions and troubleshooting are in [test-streams/README.md](test-streams/README.md).

Available RTSP URLs:

- `rtsp://localhost:8554/camera1`
- `rtsp://localhost:8554/camera2`
- `rtsp://localhost:8554/camera3`

To view one manually in VLC, open **Media → Open Network Stream** (or press **Cmd+N**), enter one URL, and select **Play**. Repeat in another VLC window to view more than one camera simultaneously. Use **Stop** in each window before stopping the test environment.

Common issues:

- If port 8554 is occupied, the start script reports the listener and exits without stopping it. Resolve the conflict yourself, then retry.
- If a stream is unavailable, inspect `test-streams/logs/mediamtx.log` and the matching `cameraN.log`.
- Use `rtsp://127.0.0.1:8554/camera1` if a client has trouble resolving `localhost`; both refer to this machine.

The scripts keep PID files in ignored `test-streams/.runtime/` and logs under ignored `test-streams/logs/`. The stop script verifies process command lines before sending signals; it will not intentionally stop unrelated processes.

## Configuration and test media

- Copy `frontend/.env.example` to `frontend/.env.local` for frontend backend-origin settings. Leave the values empty for the local Vite proxy.
- Copy `backend/.env.example` to `backend/.env` for future backend settings.
- `test-streams/config/mediamtx.yml` contains the local-only MediaMTX configuration.
- `test-streams/media/sample-cctv.mp4` is generated locally when needed and excluded from Git.
- No external footage is downloaded.

## Development roadmap

See [docs/ROADMAP.md](docs/ROADMAP.md) and the [technical audit](docs/TECHNICAL_AUDIT.md) for project status and verification evidence. Local Docker and production-shaped container verification are complete, but there is no public deployment yet. Phase 6 production hardening remains **incomplete**; authentication/access controls, production credential handling, broader load testing, and observability remain open.

## Deployment

The local Docker stack is verified, but no GitHub repository or cloud services have been created and no deployment has been performed. Vercel can host the static Vite build; Railway and Render support long-running container services and WebSockets, but the cloud RTSP topology is not finalized. The current production RTSP policy accepts only literal IP:port allowlist entries, while Railway private networking connects services using private DNS names. A safe topology decision and budget approval are required before cloud-specific changes or resource creation. See [docs/TECHNICAL_AUDIT.md](docs/TECHNICAL_AUDIT.md) for current platform findings.

## Current scope

This project currently includes local RTSP test infrastructure, a backend streaming MVP, a multi-stream browser dashboard, and a verified local Docker configuration. It does not include authentication, persistence, or cloud deployment configuration.
