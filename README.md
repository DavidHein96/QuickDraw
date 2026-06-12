# QuickDraw

Are you tired of screen shotting a white screen and drawing it on preview? Do you want a dead simple app that you probably could have vibe coded yourself in 5 min, but instead want to download a pre-built unsigned Mac app from a random GitHub repo? Then QuickDraw is for you!

A dead-simple Mac drawing app. White canvas, black lines, get out of the way.

Built with [Fyne](https://fyne.io).

## Features

- Freehand drawing with smooth round strokes
- **Shape tools:** square, circle, and straight arrow — drag a box (or, for the
  arrow, drag start→end) and a live preview follows your cursor until you release
- **Text tool:** pick the Text tool and click where you want it, type, and the
  text is rendered centered on that point — handy for labeling a shape
- Color picker (advanced: hex / RGB / HSL) — applies to brush, shapes, and text
- Eraser with its own remembered size
- Size slider (1–120 px) — sets stroke thickness, and doubles as the text size
- Undo / Redo (up to 30 steps) — one step per shape, stroke, or text
- Clear canvas
- Save as PNG
- Hover cursor shows current brush size

## Shortcuts

| Key            | Action                   |
| -------------- | ------------------------ |
| `Cmd+Z`        | Undo                     |
| `Cmd+Shift+Z`  | Redo                     |
| `Cmd+S`        | Save PNG                 |
| `B`            | Brush                    |
| `E`            | Eraser                   |
| `R`            | Square (rectangle)       |
| `O`            | Circle (ellipse)         |
| `A`            | Arrow                    |
| `T`            | Text                     |
| `C`            | Clear canvas             |
| `[` / `]`      | Decrease / increase size |

## Running

```sh
make run
```

## Building a Mac app

You need a square PNG at `./icon.png` (any size, 512×512+ recommended).

```sh
make package            # builds QuickDraw.app in the project dir
make install            # builds + moves to ~/Applications
```

After install, launch with Spotlight (`Cmd+Space` → "QuickDraw") or pin to the Dock from `~/Applications`.

If you update the app and Spotlight still launches the old version, run `killall Finder` to refresh Launch Services.

## Make targets

| Target     | What it does                                 |
| ---------- | -------------------------------------------- |
| `run`      | `go run .`                                   |
| `build`    | Build the `quickdraw` binary                 |
| `package`  | Build `QuickDraw.app` bundle with icon       |
| `install`  | Package and move to `~/Applications`         |
| `tidy`     | `go mod tidy`                                |
| `clean`    | Remove build artifacts                       |
