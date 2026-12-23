# Technical audit

**Review date:** 2026-12-23
**Scope:** Repository/Docker preparation, local container verification, free-tier deployment, hosted browser verification, and comparison with the Skylark Labs assessment. This is not a production security certification.

## Assessment compliance

| Requirement | Status | Implementation / evidence |
| --- | --- | --- |
| React, TypeScript, Vite, Tailwind, Go, FFmpeg and WebSockets | Implemented | `frontend/`, `backend/`, and the tested MPEG-TS/MPEG-1 WebSocket path. |
| Add RTSP URLs and view multiple streams in-browser | Implemented | React dashboard and Go stream API; three containerized feeds reached **Live** at once in browser testing. |
| Independent play/pause, reconnect, removal and errors | Implemented | Per-card players and WebSockets; browser-tested pause/resume, reconnect, remove/re-add, and source-loss behavior. |
| Responsive grid | Implemented | Browser tested at 1280px and 390px widths; mobile cards formed one column without horizontal overflow. |
| Graceful handling of a publisher stopping during playback | Verified | Stopping only the Docker camera2 publisher made camera2 **Disconnected** within a 20-second browser wait; cameras1 and 3 stayed **Live**. |
| Recovery after a publisher returns | Verified | Restarting camera2 and selecting **Reconnect** returned it to **Live**, with cameras1 and 3 unaffected. |
| RTSP URL validation and destination restrictions | Implemented / locally verified | UI rejected a malformed URL. The production-shaped container returned HTTP 403 for an unlisted endpoint/path, credentials, query strings, and an unapproved origin; duplicate normalized URLs returned HTTP 409. |
| Docker-based local development | Implemented / verified | `docker compose config -q` passed; MediaMTX, three publishers, backend, and frontend all reached healthy status. The browser displayed moving synthetic video. |
| Public demo and GitHub repository | Deployed / verified | Public source: [GitHub](https://github.com/varun1605/rtsp-stream-viewer). Frontend: [GitHub Pages](https://varun1605.github.io/rtsp-stream-viewer/). Backend health: [Render](https://rtsp-stream-viewer-api-rm3d.onrender.com/health). |

## Stage A/B implementation and verification

Stage A (repository/Docker preparation) and Stage B (local container verification) are complete. A production-shaped, combined Render image has also been built and exercised locally:

- Added a multi-stage Go build image with FFmpeg in the runtime image. The backend runs as the non-root `app` user, binds to the platform's `PORT` in production, and retains the existing health endpoint and graceful shutdown.
- Added a co-located deployment image for Go, MediaMTX, and three synthetic RTSP publishers. The RTSP listener and MediaMTX control API bind to container loopback; the only public listener is the Go HTTP/WebSocket service. A publisher wrapper retries an exited demo publisher after two seconds so a single test feed failure does not terminate the combined service.
- Added a Render Blueprint configured for the Free web plan, a three-stream limit, exact RTSP endpoints and paths, and explicit HTTP/WebSocket origin allowlists. Added an initial long health-check timeout in the frontend so it can wait through Render's documented cold start.
- Added a frontend build image and Nginx configuration. Nginx serves the Vite build and proxies HTTP and WebSocket requests to Go on the same origin.
- Added a custom MediaMTX image, three independent FFmpeg publisher services, a Docker-only MediaMTX configuration, health checks, and a private Compose network. Each publisher generates a distinct synthetic FFmpeg `testsrc2` pattern; no footage is downloaded.
- The backend allowlists only the fixed private MediaMTX IP and port in Compose. RTSP is bound to loopback on host port 18554 for local probing; the RTSP server and publisher services are not exposed publicly. The frontend is bound to loopback on 5174. These ports were selected because the existing native development stack already occupied 5173, 8080, and 8554.
- Added `HTTP_ALLOWED_ORIGINS` with exact-origin CORS handling and preflight support; WebSocket origins remain a separate exact allowlist. Wildcard origins and credentialed CORS are not enabled.
- Added the stream-manager regression fix and test for a race when a new viewer reconnects while the previous FFmpeg process is stopping. A new viewer now waits for the old process to finish before starting a replacement.
- Earlier local Compose image sizes were: backend 53,769,091 bytes, frontend 25,957,167 bytes, and MediaMTX 38,273,689 bytes. These are image sizes, not runtime CPU/memory benchmarks.

Commands and results from this stage:

| Check | Result |
| --- | --- |
| `docker compose config -q` | Passed. |
| `docker compose up --build -d` | Built all images and started all six services; all health checks reported healthy. |
| Browser dashboard at `http://127.0.0.1:5174/` | Three cards reached **Live** concurrently. Captured synthetic timecode advanced between successive screenshots. |
| Play/pause, immediate resume, reconnect, removal and re-add | Passed. Pausing camera2 left cameras1 and 3 live; resuming after the stream-manager race fix returned camera2 to live. |
| Publisher interruption/recovery | Passed. Stopped only camera2; camera2 became **Disconnected** while cameras1 and 3 stayed live. Restarted camera2 and used **Reconnect**; all three returned live. |
| Invalid URL / unlisted production source | Malformed URL showed a validation error. An unlisted RTSP endpoint was rejected by the backend with HTTP 403. |
| CORS preflight | An allowed local origin received HTTP 204. A disallowed origin is covered by the Go handler test and receives HTTP 403. |
| Responsive layout | At 390px, the three cards formed one column with 350px card widths and no horizontal overflow. Fullscreen was removed later as an optional control to keep the dashboard simple. |
| Removal cleanup | After removing all cards, `GET /api/streams` returned an empty list and the backend process table contained no FFmpeg processes. |
| Go validation | `cd backend && go test -race ./... && go vet ./...` passed. |
| Frontend validation | `cd frontend && npm run lint && npm run build` passed; TypeScript build and Vite production build completed. |
| Combined deployment image | `docker build -f deployment/Dockerfile -t rtsp-stream-viewer-demo:local .` passed; `sh -n deployment/run-demo-publisher.sh` and `bash -n deployment/demo-entrypoint.sh` passed. |
| Combined image health | Container health check passed and `GET /health` returned `{"data":{"status":"ok"}}`. MediaMTX, three synthetic publishers, and Go started in the same container. |
| Three-stream browser playback | Frontend and combined backend images were run locally. All three stream cards reached **Live** with three canvases; sequential canvas screenshots changed for all three feeds, confirming moving frames. |
| Controls and recovery | Independent pause/resume, remove/re-add, and client-side invalid URL validation passed. Terminating only camera2's publisher produced **Disconnected** for camera2 while cameras1/3 stayed **Live**; the wrapper restarted camera2 and manual **Reconnect** restored all three. |
| Production policy | Local combined service returned 403 for unlisted RTSP endpoints, credential-bearing URLs, RTSP query strings, and an unapproved HTTP origin; an equivalent URL with padded port/escaped path was canonicalized and rejected as duplicate (409). |
| Cleanup | Removing all three cards left `/api/streams` empty and no backend transcoder FFmpeg processes. The container remained healthy with only its three demo publishers running. |
| Image/runtime observation | Combined image 88,080,513 bytes; frontend image 25,957,077 bytes. One local sample with three streams used 216.1 MiB and showed 35.6% CPU; this is a single Docker Desktop/Apple Silicon observation, not a hosted performance benchmark. |

The Compose stack was stopped after verification with `docker compose down`; the existing native test-stream processes were left untouched and their backend health endpoint remained available. The separate deployment-image test containers were also stopped after verification. Start and stop the Compose stack with the commands in [README.md](../README.md).

## Hosted deployment verification

The public frontend is built and deployed by [`.github/workflows/deploy-frontend.yml`](../.github/workflows/deploy-frontend.yml) from the existing repository. The Go backend, FFmpeg, MediaMTX, and three synthetic publishers run in the Render Free service. Render environment allowlists are restricted to the GitHub Pages origin and the three loopback demo paths.

| Check | Result |
| --- | --- |
| GitHub Pages deployment | Passed. Workflow run [51210374681](https://github.com/varun1605/rtsp-stream-viewer/actions/runs/51210374681) completed successfully. |
| Public frontend load | Passed. The page title and dashboard rendered over HTTPS; the backend indicator showed **Backend online**. |
| Backend health | Passed. `GET /health` returned HTTP 200 and `{"data":{"status":"ok"}}`. |
| Browser video / WebSockets | Passed. Camera 1, 2, and 3 displayed changing synthetic test-pattern frames simultaneously over secure WebSockets. Camera 3 initially reported no frames; manual **Reconnect** restored it while the other two continued. |
| Hosted controls | Passed. Camera 1 paused and resumed independently; removing streams removed their cards and closed their player canvases. |
| Cleanup | Passed. After removing all cards, `GET /api/streams` returned `{"data":{"streams":[]}}`. |
| RTSP source restriction | Passed. A request to register an unapproved `rtsp://example.com:554/camera` source returned HTTP 403 with `source_not_allowed`. |
| Browser-origin restriction | Passed. The allowed `https://varun1605.github.io` origin received the expected CORS header; an unapproved origin received HTTP 403 with `origin_not_allowed`. |
| Hosted performance | Not load-tested. Three synthetic feeds worked in this browser session, but no sustained duration, CPU, memory, bandwidth, or concurrent-viewer benchmark was performed. |

## Assessment and production limitations

- **Automatic retry:** Not implemented; optional for the assessment. Manual reconnect is available and verified.
- **Persistent registrations:** Not implemented; in-memory registrations are lost on backend restart. Persistence is not an assessment requirement.
- **Authentication:** Not implemented; not an assessment MVP requirement. The proposed public demo limits streams and destinations but still has no login or per-user quotas; it is for synthetic demo sources only, not private cameras.
- **Live source interruption:** Verified in the local browser as described above. A separate post-start frame-silence watchdog is not implemented; the app relies on FFmpeg exiting after its RTSP I/O timeout and the WebSocket closing.
- **Credential handling:** Credentials are redacted from FFmpeg diagnostics and omitted from API responses, but FFmpeg receives its input URL as a process argument. Do not send untrusted or credential-bearing streams to a shared public service until this is addressed.
- **Network policy:** The production URL allowlist is application-level policy, not an outbound firewall. Add egress restrictions and review redirects before accepting trusted camera sources in production.
- **Performance:** Three low-resolution synthetic streams played concurrently in the browser. No CPU, memory, bandwidth, latency, or maximum-stream benchmark was performed; image sizes above are the only measured resource observations.

**Phase 6 production hardening is not complete.** Authentication/access control, production credential handling, egress enforcement, broader load/failure testing, and observability remain future work. Authentication and persistence are not required to pass the assessment MVP, but public exposure requires a deliberate abuse/resource-control decision.

## Cloud platform findings (checked 2026-12-23)

| Platform | Current official information | Implication |
| --- | --- | --- |
| Vercel | Hobby is listed at $0/month; Vite static builds are supported. [Pricing](https://vercel.com/pricing) | Suitable for the static frontend. It still needs the backend HTTPS URL, WSS URL, and exact backend HTTP/WebSocket origin allowlists. |
| Railway | Free is $0 with $5 monthly usage credits, up to 1 vCPU/0.5 GB per service, and services sleep after 5–10 minutes without outbound traffic. Hobby is $5/month with $5 included usage, always-on services, and metered usage beyond included credits. [Pricing](https://railway.com/pricing) | A sleeping free backend is not a reliable always-available live demo. A continuously running multi-process video service can incur metered costs; set a usage cap before creating services. |
| Railway private networking | Service-to-service traffic uses encrypted private networking and names such as `<service>.railway.internal`. [Networking docs](https://docs.railway.com/networking/private-networking) | The proposed separate RTSP service cannot be used with the current backend URL policy unchanged: it rejects DNS names and requires literal IP:port entries. Do not weaken that policy with a wildcard or broad private range. |
| Render | Free web services use 0.1 CPU / 512 MB, spin down after 15 minutes without inbound traffic, and take about a minute to wake. Render supports inbound WebSockets, though service restarts can interrupt them. The Hobby workspace tier lists 5 GB of included bandwidth. [Blueprint plans](https://render.com/docs/blueprint-spec), [free-instance limits](https://render.com/docs/free), [pricing](https://render.com/pricing), [WebSockets](https://render.com/docs/websocket) | Suitable for a no-cost preview, but likely CPU-constrained for three software transcodes. The local 35.6% CPU sample is not a hosted benchmark and cannot establish that Render Free can keep up. A hosted three-stream test is mandatory before claiming success. |

The deployed $0 topology co-locates Go, MediaMTX, and the synthetic publishers in one Render web service. RTSP stays on container loopback, preserving the literal-IP and exact-path policy; no RTSP publishing or control port is public. The static React build is hosted on GitHub Pages. Production endpoints are configured as `127.0.0.1:8554` with only `/camera1`, `/camera2`, and `/camera3`; HTTP and WebSocket origin allowlists contain the exact `https://varun1605.github.io` origin.

Render's Free service limits, bandwidth allowance, cold starts, and restart behavior make this a best-effort assessment demo, not reliable production hosting. The hosted browser test confirms the demo can play three synthetic streams, but does not establish sustained capacity. No paid plan or payment method was used. Vercel was not used because its identity challenge required access to an unavailable account email; GitHub Pages was selected instead.

## Repository publication status

The public repository is [varun1605/rtsp-stream-viewer](https://github.com/varun1605/rtsp-stream-viewer). Commit `dc56407` adds the Pages deployment workflow. The worktree was clean after the deployment workflow was pushed; the deployment configuration contains public endpoint values only, not credentials. The frontend deploys automatically when files under `frontend/` or the Pages workflow change on `main`.
