# Development roadmap

The project scaffold, local RTSP test-stream environment, Go streaming backend, multi-stream dashboard, local Docker stack, GitHub publication, and free-tier deployment are complete. The frontend is on GitHub Pages and the Go/FFmpeg/MediaMTX demo backend is on Render Free.

1. **Project scaffold** — Set up the React/TypeScript/Vite frontend, Tailwind CSS, Go module, documentation, and local development directories. *(Complete.)*
2. **Local stream test environment** — Add a documented MediaMTX configuration and scripts for publishing a local sample MP4 through FFmpeg. *(Complete: a synthetic test pattern is generated locally and published on three loopback-only RTSP paths.)*
3. **Core Go backend and WebSocket pipeline** — Add the REST API, development/production RTSP policy, managed FFmpeg processes, MPEG-TS/MPEG-1 conversion, bounded multi-viewer WebSocket delivery, cleanup, and focused tests. *(Complete for the backend MVP.)*
4. **Frontend stream playback** — Connect the React app to the API, add a modular JSMpeg decoder, and build stream entry, loading/error states, and single-stream video playback. *(Complete.)*
5. **Multi-stream monitoring dashboard** — Add independent per-camera players and connections, responsive cards, per-stream play/pause, reconnect, and removal. *(Complete; local three-stream playback and one publisher interruption/recovery verified. Optional statistics and fullscreen controls were omitted to keep the app minimal.)*
6. **Operational hardening** — Review production authentication and credential handling, load-test stream/viewer limits, improve observability, and test failure recovery. *(Not complete: authentication, production credential handling, broader load testing, and production observability remain open.)*
7. **Containerization and deployment** — Add a multi-stage Go backend image, synthetic RTSP demo publishers, and local Docker Compose stack. Support hosting `PORT`, explicit HTTP CORS and WebSocket origin allowlists. *(Complete: the public repository is [varun1605/rtsp-stream-viewer](https://github.com/varun1605/rtsp-stream-viewer), the frontend is on [GitHub Pages](https://varun1605.github.io/rtsp-stream-viewer/), and the backend is on Render Free. Hosted browser testing showed three moving feeds simultaneously after manually reconnecting Camera 3; pause/resume, removal, source restrictions, health, and cleanup were verified. Render Free cold starts and limited resources remain.)*

Each milestone preserves the explicit WebSocket transport requirement. HLS and WebRTC are not planned replacements.

The assessment MVP does not require persistent registrations, authentication, or automatic reconnect. Manual reconnect is available and verified locally and in the hosted browser test. See [TECHNICAL_AUDIT.md](./TECHNICAL_AUDIT.md) for evidence and remaining gaps.
