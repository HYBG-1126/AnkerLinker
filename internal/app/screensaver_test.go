package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"ankerlinker/internal/anker"
	"ankerlinker/internal/assets"
	"ankerlinker/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestScreensaverAndProtocolsRoutes(t *testing.T) {
	for _, desktop := range []bool{false, true} {
		application, _ := newTestApp(t, connectedSnap())
		view := application.view
		width := 380
		if desktop {
			view, width = application.desktopView, 1080
		}
		tester := ui.NewTester(view, width, 780)
		for _, target := range []struct {
			page  pageID
			title string
		}{
			{pageScreensaver, "屏保设置"}, {pageProtocols, "协议管理"},
		} {
			application.page = target.page
			tester.Frame()
			if !tester.HasText(target.title) {
				t.Fatalf("desktop=%v: missing %s", desktop, target.title)
			}
		}
		if !tester.HasText("未读取") {
			t.Fatal("protocol state must not be fabricated")
		}
	}
}

func TestScreensaverGalleryStates(t *testing.T) {
	application, controller := newTestApp(t, connectedSnap())
	data, err := anker.PrepareCover(assets.Device)
	if err != nil {
		t.Fatal(err)
	}
	tiles, err := decodeCoverTiles([]store.Cover{{Name: "我的屏保.jpg", Data: data}})
	if err != nil {
		t.Fatal(err)
	}
	application.setCoverLibrary("dev-1", tiles)
	application.selectCover("dev-1", tiles[0])
	application.page = pageScreensaver
	tester := ui.NewTester(application.view, 380, 660)
	tester.Frame()
	if button, ok := tester.Find("应用到设备"); !ok || button.Y+button.H > 660 {
		t.Fatal("primary action outside panel")
	}
	if err := tester.Click("选择图片：我的屏保.jpg"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if controller.coverUploads != 0 {
		t.Fatal("preview wrote to device")
	}
	if dir := os.Getenv("ANKER_UI_SNAPSHOTS"); dir != "" {
		file, err := os.Create(filepath.Join(dir, "screensaver.png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(file, tester.Image())
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
		desktop := ui.NewTester(application.desktopView, 1080, 700)
		desktop.Frame()
		file, err = os.Create(filepath.Join(dir, "screensaver-desktop.png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(file, desktop.Image())
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	application.snap.Devices[0].Cover = anker.CoverStatus{Verified: true, ImageKey: tiles[0].cover.Key(), Message: "ok"}
	tester.Frame()
	if !tester.HasText("此图片已同步 · 设备已确认") {
		t.Fatal("missing verified result")
	}
	application.snap.Devices[0].Cover.ImageKey = "different-image"
	tester.Frame()
	if tester.HasText("此图片已同步 · 设备已确认") {
		t.Fatal("marked unrelated image as applied")
	}
	application.snap.Devices[0].SessionReady = false
	if err := tester.Click("应用到设备"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if application.coverConfirm {
		t.Fatal("offline apply was enabled")
	}
	application.setCoverLibrary("dev-2", nil)
	application.selID = "dev-2"
	application.loadCoverLibrary()
	if application.coverImage != nil {
		t.Fatal("device switch retained another device's image")
	}
}

func TestScreensaverConfirmationAndIsolation(t *testing.T) {
	application, controller := newTestApp(t, connectedSnap())
	data, err := anker.PrepareCover(assets.Device)
	if err != nil {
		t.Fatal(err)
	}
	application.coverImage, err = ui.DecodeBitmap(data)
	if err != nil {
		t.Fatal(err)
	}
	application.coverDevice = "dev-1"
	application.coverData = data
	application.page = pageScreensaver
	tester := ui.NewTester(application.view, 380, 780)
	tester.Frame()
	button, ok := tester.Find("应用到设备")
	if !ok {
		t.Fatal("upload button missing")
	}
	tester.ClickAt(button.X+button.W/2, button.Y+button.H/2)
	tester.Frame()
	if !application.coverConfirm || controller.coverUploads != 0 {
		t.Fatal("upload skipped confirmation")
	}
	confirm, ok := tester.Find("应用")
	if !ok {
		t.Fatal("confirmation button missing")
	}
	tester.ClickAt(confirm.X+confirm.W/2, confirm.Y+confirm.H/2)
	tester.Frame()
	if controller.coverUploads != 1 {
		t.Fatal("confirmation did not start upload")
	}
	application.snap.Devices[0].Cover = anker.CoverStatus{Busy: true, Message: "正在上传 10 / 20"}
	tester.Frame()
	if !tester.HasText("停止同步") || tester.HasText("应用到设备") {
		t.Fatal("busy controls incorrect")
	}
	application.snap.Devices[0].Cover = anker.CoverStatus{}
	application.coverDevice = "another-device"
	tester.Frame()
	if err := tester.Click("应用到设备"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if application.coverConfirm {
		t.Fatal("another device's draft can be uploaded")
	}
}
