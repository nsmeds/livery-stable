# Livery Stable — Roadmap

Private file-sharing for musicians and producers to exchange works-in-progress and reference audio with a small group of collaborators. Built with a Go backend and server-rendered pages.

**First-version goal:** text a collaborator a link. They tap it, press play, and can send a file back, with no account, app install, or instructions needed.

---

## Product Principles

- **The link is the login.** Collaborators never create an account or password. Only the owner logs in.
- **Essential functionality only.** Each page has one obvious purpose and clearly labelled controls. New features must earn their place.
- **Fast by default.** Pages are useful before any JavaScript runs. Avoid client frameworks, web fonts, and third-party scripts; never load audio until it's needed.
- **Phone first.** Most links will be opened from a text message.
- **Accessible.** Semantic HTML, keyboard operation, visible focus, readable contrast, and large tap targets.

---

## Design Decisions

### Frontend: server-rendered HTML ✓

**Decision: Go `html/template` with small amounts of plain JavaScript.** Templates and assets are embedded in the binary, with no frontend build step. JavaScript is reserved for things HTML can't do, such as direct-to-storage uploads with progress. Playback starts with the browser's native `<audio>` element.

Revisit a framework such as Svelte only if the player becomes complex enough to need one.

### Object Storage: Cloudflare R2 ✓

**Decision: Cloudflare R2** through its S3-compatible API, using `minio-go`. It has no egress fees, which matters for repeated streaming of large files. `storage.R2Store` has integration tests against a local MinIO server, which stands in for R2 in development and CI only, but hasn't been verified against a real R2 bucket (Phase 3).

### Deployment: Fly.io ✓

**Decision: Fly.io for the app and Postgres, with R2 for audio.** Expected cost is about $8–10/month at pilot scale: a small machine (~$4), Managed Postgres Developer plan ($4), and R2 (10 GB free, then $0.015/GB-month). Prices checked December 2026.

The app runs in San Jose (`sjc`), the closest Fly region to Portland. The Developer database plan allows 5 GB and 20 connections, pauses when idle, and keeps daily backups for only one day, so take separate `pg_dump` copies. Move to the Basic plan ($38/month, 10 days of backups) if that becomes a burden. Neon is the fallback. Keep the app portable: a standard container, environment-based config, and no hard dependency on Fly-specific services.

### Audio Transfer: direct between browser and R2 ✓

**Decision: short-lived presigned URLs for playback, download, and upload.** Audio doesn't pass through the app, so a small machine can handle 2 GB files. A presigned URL keeps working until it expires, even if the project link is revoked, so expiry should be kept as short as practical for long listening sessions.

Local development needs an equivalent path: use MinIO, or serve files through the app when using the filesystem store.

### Owner Authentication: self-hosted ✓

**Decision: email/password login with JWTs in `HttpOnly` cookies**, backed by revocable database sessions. Public registration will be closed (Phase 3).

### Collaborator Access: private project links ✓

**Decision: long, random, revocable links scoped to one project.** Anyone holding a link can use it, which is an accepted tradeoff for ease of use. The mitigations are separate links per person, easy revocation, a 180-day default expiry, limited permissions, and storage caps. Guest names are labels, not verified identities.

---

## File Constraints

- **Supported formats:** MP3, AAC (ADTS), WAV, AIFF, and M4A (AAC or Apple Lossless), the typical export format of iPhone Voice Memos
- **Maximum file size:** 2 GB, enough for a 45-minute stereo WAV at 24-bit/96kHz (~1.5 GB)
- **Playback:** AIFF and Apple Lossless generally don't play in Chrome or Firefox. Compressed listening copies (Phase 4) solve this.

---

## Phases

### Phase 0 — Skeleton ✓

Basic Go HTTP server with graceful shutdown.

---

### Phase 1 — Data Layer & Authentication ✓

- PostgreSQL via Docker Compose, with embedded migrations that run on startup
- `users` and `sessions` tables
- Register, login, logout, and `/auth/me` endpoints
- bcrypt password hashing and revocable JWT sessions
- Integration tests against a real database; no mocks

---

### Phase 2 — File Upload & Storage ✓

- `Store` interface with filesystem and R2 implementations
- Server-side format detection, duration parsing, and 2 GB limit
- `files` table, with upload, list, and delete endpoints scoped to the owner
- Soft delete with asynchronous storage cleanup

---

### Phase 3 — Foundation & First Deploy

**Goal:** The existing backend runs safely on Fly.io with real R2 storage.

- ✓ Close public registration; provide a command for creating the owner account
- ✓ Accept M4A: format detection, duration parsing, and database constraint
- ✓ Fix the Dockerfile: current Go version, no missing `vendor/` dependency, consistent binary path, non-root user
- ✓ Mark session cookies `Secure` when running behind an HTTPS proxy
- ✓ Fix graceful shutdown so active requests get up to 30 seconds to finish
- ✓ Add a health check endpoint (`/healthz`)
- ✓ Add Fly.io configuration and a deploy guide
- Deploy to Fly.io, with secrets kept out of the repository and `kill_timeout` set above the app's 30-second shutdown limit
- Verify upload and delete against a real R2 bucket
- Confirm database backups and test a restore
- ✓ Correct the Go version in the README

**Done when:** the owner can log in and upload to the deployed app over HTTPS.

---

### Phase 4 — Projects & Listening

**Goal:** A collaborator can open a link on their phone and listen. This is the first version worth sharing.

- Schema: `projects`, `project_links` (token, label, permission, expires_at, revoked_at), and a project reference on `files`
- Owner pages: log in, create a project, upload files, and create, copy, or revoke links
- Collaborator page at `/p/{token}`: project name, track list, play, and download
- Playback and download through presigned URLs, with correct content types and seeking
- Compressed listening copies of WAV, AIFF, and Apple Lossless files, generated in the background after upload, for faster starts and playback in every browser; originals remain downloadable
- Show a clear "preparing" state until a listening copy is ready, and keep the original downloadable if conversion fails
- Links expire after 180 days by default; expired or revoked links show a plain-language message
- Keep private links out of search engines, referrer headers, and application logs

**Done when:** one or two collaborators can play a track from a texted link without help.

---

### Phase 5 — Sending Files Back

**Goal:** Collaborators can add files to a project without an account.

- Link permissions: listen-only, or listen and upload
- Ask for a name on first upload, remember it on that device, and show it beside the file
- Upload directly to R2 with progress, clear errors, and retry
- After upload, verify the file's format and actual size before it appears in the project
- Clean up abandoned and rejected uploads
- Storage cap per project and rate limits on guest actions
- Guests can't delete files; the owner can delete any file in their projects

**Done when:** a collaborator can send a file back from a phone and the owner can play it.

---

### Phase 6 — Polish

**Goal:** Improve the experience based on what collaborators actually struggle with.

- Timestamped comments
- Waveforms, using peak data generated ahead of time, if they prove worth the extra page weight
- Automated deploy on merge to `main`

---

## Later

Not planned for the first version, but avoid data model decisions that block them.

| Feature | Notes |
|---|---|
| File versioning | Group revisions of the same track while preserving earlier ones |
| Notifications | Tell the owner when a collaborator adds a file |
| Timestamp links | Link to a specific playback position |
| Playlists | Custom track ordering within or across projects |
| Additional owners | Invite-only accounts, user administration, and per-user storage usage |
| Account settings | Change email or password |
| Analytics | Play counts and link activity |
| Consumer launch | Self-serve registration, OAuth login, and billing |
