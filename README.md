# QuickDraw

A dead-simple Mac drawing app. White canvas, black lines, get out of the way.

Built with [Fyne](https://fyne.io).

## Features

- Freehand drawing with smooth round strokes
- Color picker (advanced: hex / RGB / HSL)
- Eraser toggle with its own remembered size
- Brush size slider (1–120 px)
- Undo / Redo (up to 30 steps)
- Clear canvas
- Save as PNG
- Hover cursor shows current brush size

## Shortcuts

| Key            | Action              |
| -------------- | ------------------- |
| `Cmd+Z`        | Undo                |
| `Cmd+Shift+Z`  | Redo                |
| `Cmd+S`        | Save PNG            |
| `C`            | Clear canvas        |
| `E`            | Toggle eraser       |
| `B`            | Switch to brush     |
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
