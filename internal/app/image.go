package app

import (
	"cmp"
	"fmt"
	"math"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/jimyag/mcga/internal/history"
)

func showImage(m *Model, a *history.Attachment, preview *ui.Bitmap) {
	bitmap := ui.NewSignal(preview)
	unavailable := ui.NewSignal(false)
	var w *mygo.Window
	w = mygo.NewWindow(mygo.WindowOptions{
		Title: cmp.Or(a.FileName, m.now("图片", "Image")), Width: 960, Height: 720, MinWidth: 360, MinHeight: 260,
		Content: ui.View(func() { imageViewer(m, bitmap, unavailable, func() { w.Close() }) }),
	})
	path := cmp.Or(a.OriginalAssetPath, a.FilePath)
	if path == "" {
		return
	}
	go func() {
		img, err := history.ReadImage(path)
		mygo.RunOnMain(func() {
			if w.IsDestroyed() {
				return
			}
			if err != nil {
				unavailable.Set(true)
				return
			}
			bitmap.Set(ui.NewBitmap(img))
		})
	}()
}

func imageViewer(m *Model, bitmap *ui.Signal[*ui.Bitmap], unavailable *ui.Signal[bool], closeView func()) {
	useTheme()
	fit := s.Transform{Scale: 1}
	pose := ui.NewSignal(fit)
	zoom := func(f float32) {
		p := pose.Peek()
		p.Scale = min(16, max(1, p.Scale*f))
		if p.Scale == 1 {
			p = fit
		}
		pose.Set(p)
	}
	var x, y float32
	drag := func(e ui.PointerEvent) {
		if e.Button != 0 {
			return
		}
		p := pose.Peek()
		switch e.Kind {
		case ui.PointerPress:
			if e.Clicks == 2 {
				pose.Set(fit)
			}
		case ui.PointerMove:
			if p.Scale > 1 {
				p.X += e.X - x
				p.Y += e.Y - y
				pose.Set(p)
			}
		}
		x, y = e.X, e.Y
	}
	ui.Column().Focusable().AutoFocus().OnKey(func(e ui.KeyEvent) bool {
		if e.Key != ui.KeyEscape {
			return false
		}
		closeView()
		return true
	}).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.Overflow(s.Clip)).OnPointer(drag).
			OnScroll(func(e ui.ScrollEvent) bool { zoom(float32(math.Exp(-float64(e.DY) / 240))); return true }).
			OnPinch(func(p ui.Pinch) { zoom(p.Scale) }).Children(func() {
			ui.Dynamic(func() { ui.Image(bitmap.Get()).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill), s.Pose(pose)) })
		})
		ui.Show(unavailable.Get, func() {
			ui.Text(m.tr("原图不可用，正在显示预览", "Original unavailable. Showing preview."))
		})
		ui.Row().Style(s.Padding(8), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			smallButton(m.tr("缩小", "Zoom out"), func() { zoom(0.8) })
			ui.Text(func() string { return fmt.Sprintf("%.0f%%", pose.Get().Scale*100) })
			smallButton(m.tr("放大", "Zoom in"), func() { zoom(1.25) })
			smallButton(m.tr("适应窗口", "Fit"), func() { pose.Set(fit) })
			smallButton(m.tr("关闭", "Close"), closeView)
		})
	})
}
