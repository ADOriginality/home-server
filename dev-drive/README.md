# dev-drive

Stand-in for the real `X:\DriveFlix\` folder while DriveFlix is built in the
cloud. Run the server against it with:

```
(cd web && npm run build)
go run ./cmd/driveflix --root ./dev-drive
```

The first run creates `config/`, `data/`, `Media/` and the rest of the drive
layout here. Everything except this README is gitignored, so test media,
the database and any API keys in `config/driveflix.yaml` never reach git.

To give the dev server ffmpeg, link the system binaries into `bin/`:

```
mkdir -p dev-drive/bin
ln -sf "$(command -v ffmpeg)" dev-drive/bin/ffmpeg
ln -sf "$(command -v ffprobe)" dev-drive/bin/ffprobe
```
