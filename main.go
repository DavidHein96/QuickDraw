package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
)

const (
	maxUndo      = 30
	minCanvasDim = 100
)

type drawCanvas struct {
	widget.BaseWidget
	raster   *image.RGBA
	img      *canvas.Image
	cursor   *canvas.Circle
	last     fyne.Position
	dragging bool
	undo     []*image.RGBA
	redo     []*image.RGBA

	brushColor color.Color
	brushSize  float32
	eraserSize float32
	eraser     bool
}

func newDrawCanvas() *drawCanvas {
	d := &drawCanvas{brushColor: color.Black, brushSize: 3, eraserSize: 40}
	d.raster = newWhite(800, 600)
	d.img = canvas.NewImageFromImage(d.raster)
	d.img.FillMode = canvas.ImageFillStretch
	d.img.ScaleMode = canvas.ImageScalePixels
	d.cursor = canvas.NewCircle(color.Transparent)
	d.cursor.StrokeColor = color.Gray{Y: 128}
	d.cursor.StrokeWidth = 1
	d.cursor.Hide()
	d.ExtendBaseWidget(d)
	return d
}

func newWhite(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	return img
}

func (d *drawCanvas) activeColor() color.RGBA {
	if d.eraser {
		return color.RGBA{255, 255, 255, 255}
	}
	r, g, b, a := d.brushColor.RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
}

func (d *drawCanvas) activeSize() float32 {
	if d.eraser {
		return d.eraserSize
	}
	return d.brushSize
}

type drawRenderer struct {
	d              *drawCanvas
	cursorLayer    *fyne.Container
}

func (r *drawRenderer) Layout(size fyne.Size) {
	r.d.img.Resize(size)
	r.cursorLayer.Resize(size)
	w, h := int(size.Width), int(size.Height)
	if w < minCanvasDim {
		w = minCanvasDim
	}
	if h < minCanvasDim {
		h = minCanvasDim
	}
	b := r.d.raster.Bounds()
	if b.Dx() != w || b.Dy() != h {
		grown := newWhite(w, h)
		draw.Draw(grown, r.d.raster.Bounds(), r.d.raster, image.Point{}, draw.Src)
		r.d.raster = grown
		r.d.img.Image = grown
		r.d.img.Refresh()
	}
}
func (r *drawRenderer) MinSize() fyne.Size { return fyne.NewSize(minCanvasDim, minCanvasDim) }
func (r *drawRenderer) Refresh()           { r.d.img.Refresh() }
func (r *drawRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.d.img, r.cursorLayer}
}
func (r *drawRenderer) Destroy() {}

func (d *drawCanvas) CreateRenderer() fyne.WidgetRenderer {
	return &drawRenderer{d: d, cursorLayer: container.NewWithoutLayout(d.cursor)}
}

func (d *drawCanvas) stamp(cx, cy int, r float64, c color.RGBA) {
	b := d.raster.Bounds()
	ir := int(math.Ceil(r))
	r2 := r * r
	stride := d.raster.Stride
	pix := d.raster.Pix
	for dy := -ir; dy <= ir; dy++ {
		y := cy + dy
		if y < 0 || y >= b.Dy() {
			continue
		}
		for dx := -ir; dx <= ir; dx++ {
			x := cx + dx
			if x < 0 || x >= b.Dx() {
				continue
			}
			if float64(dx*dx+dy*dy) <= r2 {
				i := y*stride + x*4
				pix[i] = c.R
				pix[i+1] = c.G
				pix[i+2] = c.B
				pix[i+3] = c.A
			}
		}
	}
}

func (d *drawCanvas) paintSegment(p1, p2 fyne.Position) {
	r := float64(d.activeSize()) / 2
	if r < 0.5 {
		r = 0.5
	}
	c := d.activeColor()
	dx, dy := float64(p2.X-p1.X), float64(p2.Y-p1.Y)
	dist := math.Hypot(dx, dy)
	step := r / 2
	if step < 1 {
		step = 1
	}
	n := int(dist/step) + 1
	for i := 0; i <= n; i++ {
		t := 0.0
		if n > 0 {
			t = float64(i) / float64(n)
		}
		d.stamp(int(float64(p1.X)+t*dx), int(float64(p1.Y)+t*dy), r, c)
	}
}

func (d *drawCanvas) snapshot() *image.RGBA {
	cp := image.NewRGBA(d.raster.Bounds())
	copy(cp.Pix, d.raster.Pix)
	return cp
}

func (d *drawCanvas) pushUndo() {
	d.undo = append(d.undo, d.snapshot())
	if len(d.undo) > maxUndo {
		d.undo = d.undo[len(d.undo)-maxUndo:]
	}
	d.redo = nil
}

func (d *drawCanvas) Dragged(e *fyne.DragEvent) {
	pos := e.Position
	if !d.dragging {
		d.pushUndo()
		d.last = pos
		d.dragging = true
		d.paintSegment(pos, pos)
		d.img.Refresh()
		d.updateCursor(pos)
		return
	}
	d.paintSegment(d.last, pos)
	d.img.Refresh()
	d.last = pos
	d.updateCursor(pos)
}

func (d *drawCanvas) DragEnd() { d.dragging = false }

func (d *drawCanvas) updateCursor(pos fyne.Position) {
	s := d.activeSize()
	if s < 6 {
		s = 6
	}
	d.cursor.Resize(fyne.NewSize(s, s))
	d.cursor.Move(fyne.NewPos(pos.X-s/2, pos.Y-s/2))
	d.cursor.Show()
	canvas.Refresh(d.cursor)
}

func (d *drawCanvas) MouseIn(e *desktop.MouseEvent)    { d.updateCursor(e.Position) }
func (d *drawCanvas) MouseMoved(e *desktop.MouseEvent) { d.updateCursor(e.Position) }
func (d *drawCanvas) MouseOut()                        { d.cursor.Hide(); canvas.Refresh(d.cursor) }

func (d *drawCanvas) Clear() {
	d.pushUndo()
	draw.Draw(d.raster, d.raster.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	d.img.Refresh()
}

func (d *drawCanvas) Undo() {
	if len(d.undo) == 0 {
		return
	}
	d.redo = append(d.redo, d.snapshot())
	prev := d.undo[len(d.undo)-1]
	d.undo = d.undo[:len(d.undo)-1]
	d.restore(prev)
}

func (d *drawCanvas) Redo() {
	if len(d.redo) == 0 {
		return
	}
	d.undo = append(d.undo, d.snapshot())
	next := d.redo[len(d.redo)-1]
	d.redo = d.redo[:len(d.redo)-1]
	d.restore(next)
}

func (d *drawCanvas) restore(snap *image.RGBA) {
	if snap.Bounds() == d.raster.Bounds() {
		copy(d.raster.Pix, snap.Pix)
	} else {
		d.raster = image.NewRGBA(snap.Bounds())
		copy(d.raster.Pix, snap.Pix)
		d.img.Image = d.raster
	}
	d.img.Refresh()
}

func saveDialog(w fyne.Window, dc *drawCanvas) {
	fd := dialog.NewFileSave(func(wr fyne.URIWriteCloser, err error) {
		if err != nil || wr == nil {
			return
		}
		defer wr.Close()
		_ = png.Encode(wr, dc.raster)
	}, w)
	fd.SetFileName("drawing.png")
	fd.SetFilter(storage.NewExtensionFileFilter([]string{".png"}))
	fd.Show()
}

func main() {
	a := app.New()
	w := a.NewWindow("QuickDraw")

	dc := newDrawCanvas()

	colorSwatch := canvas.NewRectangle(color.Black)
	colorSwatch.SetMinSize(fyne.NewSize(24, 24))
	colorBtn := widget.NewButton("Color", func() {
		picker := dialog.NewColorPicker("Pick a color", "", func(c color.Color) {
			if c == nil {
				return
			}
			dc.brushColor = c
			dc.eraser = false
			colorSwatch.FillColor = c
			colorSwatch.Refresh()
		}, w)
		picker.Advanced = true
		picker.Show()
	})

	eraserBtn := widget.NewButton("○ Eraser", nil)
	sizeLabel := widget.NewLabel("Size: 3")
	sizeSlider := widget.NewSlider(1, 120)
	sizeSlider.Value = 3

	setEraser := func(on bool) {
		dc.eraser = on
		if on {
			eraserBtn.SetText("● Eraser ON")
			eraserBtn.Importance = widget.HighImportance
			sizeSlider.SetValue(float64(dc.eraserSize))
		} else {
			eraserBtn.SetText("○ Eraser")
			eraserBtn.Importance = widget.MediumImportance
			sizeSlider.SetValue(float64(dc.brushSize))
		}
		eraserBtn.Refresh()
	}
	eraserBtn.OnTapped = func() { setEraser(!dc.eraser) }

	sizeSlider.OnChanged = func(v float64) {
		if dc.eraser {
			dc.eraserSize = float32(v)
		} else {
			dc.brushSize = float32(v)
		}
		sizeLabel.SetText(fmt.Sprintf("Size: %.0f", v))
	}
	sizeBox := container.NewGridWrap(fyne.NewSize(160, 30), sizeSlider)

	undoBtn := widget.NewButton("Undo", dc.Undo)
	redoBtn := widget.NewButton("Redo", dc.Redo)
	clearBtn := widget.NewButton("Clear", dc.Clear)
	saveBtn := widget.NewButton("Save", func() { saveDialog(w, dc) })

	toolbar := container.NewHBox(
		colorBtn, colorSwatch, eraserBtn,
		widget.NewSeparator(), sizeLabel, sizeBox,
		widget.NewSeparator(), undoBtn, redoBtn,
		widget.NewSeparator(), clearBtn, saveBtn,
	)

	w.SetContent(container.NewBorder(toolbar, nil, nil, nil, dc))
	w.Resize(fyne.NewSize(1000, 700))

	c := w.Canvas()
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyZ, Modifier: fyne.KeyModifierSuper},
		func(fyne.Shortcut) { dc.Undo() })
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyZ, Modifier: fyne.KeyModifierSuper | fyne.KeyModifierShift},
		func(fyne.Shortcut) { dc.Redo() })
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyS, Modifier: fyne.KeyModifierSuper},
		func(fyne.Shortcut) { saveDialog(w, dc) })

	c.SetOnTypedRune(func(r rune) {
		switch r {
		case 'c', 'C':
			dc.Clear()
		case 'e', 'E':
			setEraser(!dc.eraser)
		case 'b', 'B':
			setEraser(false)
		case '[':
			sizeSlider.SetValue(math.Max(1, sizeSlider.Value-1))
		case ']':
			sizeSlider.SetValue(math.Min(120, sizeSlider.Value+1))
		}
	})

	w.ShowAndRun()
}
