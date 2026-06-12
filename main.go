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
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	maxUndo      = 30
	minCanvasDim = 100
)

// tool is the active drawing mode.
type tool int

const (
	toolBrush tool = iota
	toolEraser
	toolRect
	toolEllipse
	toolArrow
	toolText
)

// appFont is the typeface used by the text tool, parsed once at startup.
var appFont *opentype.Font

func init() {
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		panic(err)
	}
	appFont = f
}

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
	tool       tool

	start    fyne.Position // anchor for the in-progress shape drag
	dragBase *image.RGBA   // raster snapshot used to redraw shape previews
	win      fyne.Window   // owner window, for the text-entry dialog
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
	if d.tool == toolEraser {
		return color.RGBA{255, 255, 255, 255}
	}
	r, g, b, a := d.brushColor.RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
}

func (d *drawCanvas) activeSize() float32 {
	if d.tool == toolEraser {
		return d.eraserSize
	}
	return d.brushSize
}

type drawRenderer struct {
	d           *drawCanvas
	cursorLayer *fyne.Container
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

// strokeLine stamps overlapping discs of radius r along p1→p2, giving a
// round-capped line of thickness 2r.
func (d *drawCanvas) strokeLine(p1, p2 fyne.Position, r float64, c color.RGBA) {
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

func (d *drawCanvas) paintSegment(p1, p2 fyne.Position) {
	r := float64(d.activeSize()) / 2
	if r < 0.5 {
		r = 0.5
	}
	d.strokeLine(p1, p2, r, d.activeColor())
}

// drawShape renders the active shape tool into the raster, using a→b as the
// drag's anchor and current point.
func (d *drawCanvas) drawShape(a, b fyne.Position) {
	r := float64(d.activeSize()) / 2
	if r < 0.5 {
		r = 0.5
	}
	c := d.activeColor()
	switch d.tool {
	case toolRect:
		d.drawRect(a, b, r, c)
	case toolEllipse:
		d.drawEllipse(a, b, r, c)
	case toolArrow:
		d.drawArrow(a, b, r, c)
	}
}

// drawRect strokes the outline of the box bounded by a and b.
func (d *drawCanvas) drawRect(a, b fyne.Position, r float64, c color.RGBA) {
	x0, y0 := minF(a.X, b.X), minF(a.Y, b.Y)
	x1, y1 := maxF(a.X, b.X), maxF(a.Y, b.Y)
	tl, tr := fyne.NewPos(x0, y0), fyne.NewPos(x1, y0)
	br, bl := fyne.NewPos(x1, y1), fyne.NewPos(x0, y1)
	d.strokeLine(tl, tr, r, c)
	d.strokeLine(tr, br, r, c)
	d.strokeLine(br, bl, r, c)
	d.strokeLine(bl, tl, r, c)
}

// drawEllipse strokes the ellipse inscribed in the box bounded by a and b.
func (d *drawCanvas) drawEllipse(a, b fyne.Position, r float64, c color.RGBA) {
	cx := float64(a.X+b.X) / 2
	cy := float64(a.Y+b.Y) / 2
	rx := math.Abs(float64(b.X-a.X)) / 2
	ry := math.Abs(float64(b.Y-a.Y)) / 2
	if rx < 0.5 && ry < 0.5 {
		d.stamp(int(cx), int(cy), r, c)
		return
	}
	// Ramanujan's perimeter approximation, used to pick a sample count dense
	// enough that consecutive stamps overlap into a continuous outline.
	peri := math.Pi * (3*(rx+ry) - math.Sqrt((3*rx+ry)*(rx+3*ry)))
	step := r / 2
	if step < 1 {
		step = 1
	}
	n := int(peri/step) + 8
	for i := 0; i <= n; i++ {
		ang := 2 * math.Pi * float64(i) / float64(n)
		d.stamp(int(math.Round(cx+rx*math.Cos(ang))), int(math.Round(cy+ry*math.Sin(ang))), r, c)
	}
}

// drawArrow strokes a straight shaft a→b capped with an arrowhead at b.
func (d *drawCanvas) drawArrow(a, b fyne.Position, r float64, c color.RGBA) {
	d.strokeLine(a, b, r, c)
	dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
	length := math.Hypot(dx, dy)
	if length < 1 {
		return
	}
	ang := math.Atan2(dy, dx)
	head := math.Max(12, r*4) // scale the head with stroke thickness
	if head > length {
		head = length
	}
	const spread = math.Pi / 7 // ~26° between shaft and each barb
	for _, s := range []float64{ang + math.Pi - spread, ang + math.Pi + spread} {
		tip := fyne.NewPos(float32(float64(b.X)+head*math.Cos(s)), float32(float64(b.Y)+head*math.Sin(s)))
		d.strokeLine(b, tip, r, c)
	}
}

// drawText renders s into the raster, centered on the point at.
func (d *drawCanvas) drawText(s string, at fyne.Position) {
	size := math.Max(12, float64(d.brushSize)*6) // brush slider doubles as font size
	face, err := opentype.NewFace(appFont, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return
	}
	drawer := &font.Drawer{
		Dst:  d.raster,
		Src:  image.NewUniform(d.activeColor()),
		Face: face,
	}
	adv := font.MeasureString(face, s)
	m := face.Metrics()
	drawer.Dot = fixed.Point26_6{
		X: fixed.I(int(at.X)) - adv/2,
		Y: fixed.I(int(at.Y)) + (m.Ascent-m.Descent)/2,
	}
	drawer.DrawString(s)
	d.img.Refresh()
}

func minF(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func maxF(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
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
	switch d.tool {
	case toolBrush, toolEraser:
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
	case toolRect, toolEllipse, toolArrow:
		if !d.dragging {
			d.pushUndo()
			d.start = pos
			d.dragBase = d.snapshot()
			d.dragging = true
		} else {
			d.restoreBase()
		}
		d.drawShape(d.start, pos)
		d.img.Refresh()
		d.updateCursor(pos)
	default: // toolText is placed by tapping, not dragging
		return
	}
}

// restoreBase resets the raster to the pre-shape snapshot so the next preview
// frame draws from a clean slate.
func (d *drawCanvas) restoreBase() {
	if d.dragBase == nil {
		return
	}
	if d.dragBase.Bounds() == d.raster.Bounds() {
		copy(d.raster.Pix, d.dragBase.Pix)
	} else {
		d.restore(d.dragBase) // canvas was resized mid-drag
	}
}

func (d *drawCanvas) DragEnd() {
	d.dragging = false
	d.dragBase = nil
}

func (d *drawCanvas) Tapped(e *fyne.PointEvent) {
	if d.tool != toolText || d.win == nil {
		return
	}
	pos := e.Position
	entry := widget.NewEntry()
	entry.SetPlaceHolder("Type text…")
	items := []*widget.FormItem{widget.NewFormItem("", entry)}
	dialog.ShowForm("Add text", "Place", "Cancel", items, func(ok bool) {
		if !ok || entry.Text == "" {
			return
		}
		d.pushUndo()
		d.drawText(entry.Text, pos)
	}, d.win)
}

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
	dc.win = w

	var setTool func(t tool)

	colorSwatch := canvas.NewRectangle(color.Black)
	colorSwatch.SetMinSize(fyne.NewSize(24, 24))
	colorBtn := widget.NewButton("Color", func() {
		picker := dialog.NewColorPicker("Pick a color", "", func(c color.Color) {
			if c == nil {
				return
			}
			dc.brushColor = c
			colorSwatch.FillColor = c
			colorSwatch.Refresh()
			if dc.tool == toolEraser {
				setTool(toolBrush)
			}
		}, w)
		picker.Advanced = true
		picker.Show()
	})

	sizeLabel := widget.NewLabel("Size: 3")
	sizeSlider := widget.NewSlider(1, 120)
	sizeSlider.Value = 3
	sizeSlider.OnChanged = func(v float64) {
		if dc.tool == toolEraser {
			dc.eraserSize = float32(v)
		} else {
			dc.brushSize = float32(v)
		}
		sizeLabel.SetText(fmt.Sprintf("Size: %.0f", v))
	}
	sizeBox := container.NewGridWrap(fyne.NewSize(160, 30), sizeSlider)

	brushBtn := widget.NewButton("Brush", func() { setTool(toolBrush) })
	eraserBtn := widget.NewButton("Eraser", func() { setTool(toolEraser) })
	rectBtn := widget.NewButton("Square", func() { setTool(toolRect) })
	circleBtn := widget.NewButton("Circle", func() { setTool(toolEllipse) })
	arrowBtn := widget.NewButton("Arrow", func() { setTool(toolArrow) })
	textBtn := widget.NewButton("Text", func() { setTool(toolText) })

	toolButtons := map[tool]*widget.Button{
		toolBrush:   brushBtn,
		toolEraser:  eraserBtn,
		toolRect:    rectBtn,
		toolEllipse: circleBtn,
		toolArrow:   arrowBtn,
		toolText:    textBtn,
	}
	// setTool switches the active tool, highlights its button, and points the
	// size slider at that tool's remembered size (eraser keeps its own).
	setTool = func(t tool) {
		dc.tool = t
		for bt, btn := range toolButtons {
			if bt == t {
				btn.Importance = widget.HighImportance
			} else {
				btn.Importance = widget.MediumImportance
			}
			btn.Refresh()
		}
		if t == toolEraser {
			sizeSlider.SetValue(float64(dc.eraserSize))
		} else {
			sizeSlider.SetValue(float64(dc.brushSize))
		}
	}
	setTool(toolBrush)

	undoBtn := widget.NewButton("Undo", dc.Undo)
	redoBtn := widget.NewButton("Redo", dc.Redo)
	clearBtn := widget.NewButton("Clear", dc.Clear)
	saveBtn := widget.NewButton("Save", func() { saveDialog(w, dc) })

	toolbar := container.NewHBox(
		colorBtn, colorSwatch,
		widget.NewSeparator(),
		brushBtn, eraserBtn, rectBtn, circleBtn, arrowBtn, textBtn,
		widget.NewSeparator(), sizeLabel, sizeBox,
		widget.NewSeparator(), undoBtn, redoBtn,
		widget.NewSeparator(), clearBtn, saveBtn,
	)

	w.SetContent(container.NewBorder(toolbar, nil, nil, nil, dc))
	w.Resize(fyne.NewSize(1100, 700))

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
			setTool(toolEraser)
		case 'b', 'B':
			setTool(toolBrush)
		case 'r', 'R':
			setTool(toolRect)
		case 'o', 'O':
			setTool(toolEllipse)
		case 'a', 'A':
			setTool(toolArrow)
		case 't', 'T':
			setTool(toolText)
		case '[':
			sizeSlider.SetValue(math.Max(1, sizeSlider.Value-1))
		case ']':
			sizeSlider.SetValue(math.Min(120, sizeSlider.Value+1))
		}
	})

	w.ShowAndRun()
}
