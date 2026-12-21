package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ankerlinker/internal/anker"
	"ankerlinker/internal/store"
)

type coverTile struct {
	cover store.Cover
	image *ui.Bitmap
}

func (a *App) screensaverPage(c *ui.Context) {
	device := a.cur()
	hasImage := a.coverDevice == device.ID && a.coverImage != nil && len(a.coverData) > 0
	working := device.Cover.Busy || a.coverPicking || a.coverLoading
	selectedKey := ""
	if hasImage {
		selectedKey = (store.Cover{Data: a.coverData}).Key()
	}
	ui.Column(c).Fill().Children(func() {
		a.header(c, "屏保设置", nil)
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(16).Gap(16).Children(func() {
				a.card(c, func() {
					ui.Row(c).FillWidth().Children(func() {
						ui.Text(c, "屏幕预览").Grow(1).FontSize(15).FontWeight(600)
						ui.Badge(c, "预览").Background(colSoft).TextColor(colDeep)
					})
					ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Box(c).Size(212, 212).Padding(10).Radius(26).Background(colInk).Children(func() {
							if hasImage {
								ui.Image(c, a.coverImage).Fill().Fit(ui.Contain).Radius(17)
							} else {
								ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
									ui.Text(c, "+").FontSize(32).TextColor(colAccent)
									ui.Text(c, "让屏幕更像你").FontSize(14).TextColor(colSurface)
								})
							}
						})
						label := "添加喜欢的图片，制作专属屏保"
						if hasImage {
							label = a.coverFilename
						}
						ui.Text(c, label).FillWidth().TextAlign(ui.Center).Ellipsis("…").FontSize(13).TextColor(colInkSoft)
						ui.Text(c, "图片将居中裁剪为正方形").FontSize(12).TextColor(colSub)
					})
				})
				ui.Row(c).FillWidth().Children(func() {
					ui.Text(c, "我的图片").Grow(1).FontSize(15).FontWeight(600)
					ui.Text(c, fmt.Sprintf("%d / %d", len(a.coverLibraries[device.ID]), store.CoverLimit)).FontSize(12).TextColor(colSub)
				})
				ui.Grid(c).Columns(3).Gap(10).Children(func() {
					for _, tile := range a.coverLibraries[device.ID] {
						key := tile.cover.Key()
						border := colLine
						if key == selectedKey {
							border = colAccent
						}
						c.Key(key)
						ui.Button(c, "").Label("选择图片："+tile.cover.Name).Tooltip(tile.cover.Name).
							FillWidth().AspectRatio(1).Padding(4).Radius(14).Border(2, border).Disabled(working).
							Children(func() { ui.Image(c, tile.image).Fill().Fit(ui.Contain).Radius(9) }).
							OnClick(func() { a.selectCover(device.ID, tile) })
					}
					if len(a.coverLibraries[device.ID]) < store.CoverLimit {
						c.Key("add-cover")
						ui.Button(c, "").Label("添加图片").FillWidth().AspectRatio(1).Radius(14).
							Background(colSurface).Disabled(working || a.coverLoadError).Children(func() {
							ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(4).Children(func() {
								ui.Text(c, "+").FontSize(26).TextColor(colDeep)
								ui.Text(c, "添加图片").FontSize(12).TextColor(colInkSoft)
							})
						}).OnClick(a.chooseCover)
					}
				})
				ui.Text(c, "仅保存在本机 · 支持 JPG、PNG").FontSize(12).TextColor(colSub)
				if hasImage {
					ui.Button(c, "从本机移除").Disabled(working).OnClick(func() { a.coverRemove = true })
				}
				if a.coverPicking || a.coverLoading {
					ui.Progress(c, -1).Label("正在读取图片")
				}
				if a.coverError != "" {
					ui.Text(c, a.coverError).FillWidth().Wrap().FontSize(13).TextColor(colDanger)
				}
				if a.coverLoadError {
					ui.Button(c, "重新读取图库").Disabled(working).OnClick(a.loadCoverLibrary)
				}
			})
		})
		ui.Column(c).FillWidth().Padding(16).Gap(10).Background(colSurface).Children(func() {
			switch {
			case device.Cover.Busy:
				progress := float64(0)
				if device.Cover.Total > 0 {
					progress = float64(device.Cover.Sent) / float64(device.Cover.Total)
				}
				label := fmt.Sprintf("正在同步 · %.0f%%", progress*100)
				if progress >= 1 {
					label = "正在确认设备屏保…"
				}
				ui.Text(c, label).FontSize(13).TextColor(colDeep)
				ui.Progress(c, progress).Label(label)
				ui.Button(c, "停止同步").FillWidth().OnClick(func() { a.dev.CancelCover(device.ID) })
			default:
				if device.Cover.Message != "" {
					message, color := device.Cover.Message, colInkSoft
					if device.Cover.Verified {
						message, color = "最近一次同步成功", colSuccess
						if selectedKey != "" && selectedKey == device.Cover.ImageKey {
							message = "此图片已同步 · 设备已确认"
						}
					}
					ui.Text(c, message).FillWidth().Wrap().FontSize(12).TextColor(color)
				}
				if !device.SessionReady {
					ui.Text(c, "连接充电器后，即可应用屏保").FontSize(12).TextColor(colSub)
				}
				ui.PrimaryButton(c, "应用到设备").FillWidth().Height(42).
					Disabled(!hasImage || !device.SessionReady || working).
					OnClick(func() { a.coverConfirm = true })
			}
		})
	})
	if ui.AlertDialog(c, &a.coverConfirm, "应用这张屏保？", "将图片同步到 "+device.DisplayName+"。设备空间不足时可能替换旧屏保；停止同步不会删除已写入的数据。", "取消", "应用") == 1 {
		if !hasImage || working || !device.SessionReady || !a.dev.UploadCover(device.ID, a.coverData) {
			a.coverError = "未能开始同步，请确认设备已连接且空闲后重试"
		} else {
			a.coverError = ""
		}
	}
	if ui.AlertDialog(c, &a.coverRemove, "从本机图库移除？", "充电器上已经应用的屏保会保留。你随时可以重新添加这张图片。", "取消", "移除") == 1 && !working {
		a.removeCover()
	}
}

func (a *App) selectCover(deviceID string, tile coverTile) {
	a.coverImage, a.coverData = tile.image, tile.cover.Data
	a.coverDevice, a.coverFilename = deviceID, tile.cover.Name
	a.coverError = ""
}

func decodeCoverTiles(covers []store.Cover) ([]coverTile, error) {
	tiles := make([]coverTile, 0, len(covers))
	for _, cover := range covers {
		bitmap, err := ui.DecodeBitmap(cover.Data)
		if err != nil {
			return nil, fmt.Errorf("无法读取图库图片 %s：%w", cover.Name, err)
		}
		tiles = append(tiles, coverTile{cover: cover, image: bitmap})
	}
	return tiles, nil
}

func (a *App) setCoverLibrary(deviceID string, tiles []coverTile) {
	if a.coverLibraries == nil {
		a.coverLibraries = make(map[string][]coverTile)
		a.coverLoaded = make(map[string]bool)
	}
	a.coverLibraries[deviceID], a.coverLoaded[deviceID] = tiles, true
}

func (a *App) loadCoverLibrary() {
	window, deviceID, st := a.buildWin, a.selID, a.st
	a.coverConfirm, a.coverRemove = false, false
	if a.coverLoaded[deviceID] {
		if a.coverDevice != deviceID {
			a.coverImage, a.coverData, a.coverFilename = nil, nil, ""
			a.coverDevice = deviceID
			if tiles := a.coverLibraries[deviceID]; len(tiles) > 0 {
				a.selectCover(deviceID, tiles[0])
			}
		}
		a.coverError, a.coverLoadError = "", false
		return
	}
	if window == nil || st == nil || deviceID == "" || a.coverLoading {
		return
	}
	a.coverLoading, a.coverLoadError, a.coverError = true, false, ""
	go func() {
		covers, err := st.LoadCovers(deviceID)
		var tiles []coverTile
		if err == nil {
			tiles, err = decodeCoverTiles(covers)
		}
		window.Update(func() {
			a.coverLoading = false
			if err == nil {
				a.setCoverLibrary(deviceID, tiles)
			}
			if a.selID != deviceID {
				if a.page == pageScreensaver {
					a.loadCoverLibrary()
				}
				return
			}
			if err != nil {
				a.coverError, a.coverLoadError = "本机图库读取失败："+err.Error(), true
				return
			}
			a.coverImage, a.coverData, a.coverFilename = nil, nil, ""
			a.coverDevice = deviceID
			if len(tiles) > 0 {
				a.selectCover(deviceID, tiles[0])
			}
		})
	}()
}

func (a *App) chooseCover() {
	window, deviceID, st := a.buildWin, a.selID, a.st
	if window == nil || st == nil || a.coverPicking || a.coverLoading || a.coverLoadError {
		return
	}
	current := append([]coverTile(nil), a.coverLibraries[deviceID]...)
	a.coverPicking, a.coverError = true, ""
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: window, Title: "添加屏保图片",
			Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg"}}},
		})
		var selected coverTile
		if err == nil && len(paths) > 0 {
			var data []byte
			data, err = loadCoverImage(paths[0])
			if err == nil {
				selected.cover = store.Cover{Name: filepath.Base(paths[0]), Data: data}
				selected.image, err = ui.DecodeBitmap(data)
			}
			if err == nil {
				found := false
				for _, tile := range current {
					if tile.cover.Key() == selected.cover.Key() {
						selected, found = tile, true
						break
					}
				}
				if !found {
					current = append(current, selected)
				}
				err = saveCoverTiles(st, deviceID, current)
			}
		}
		window.Update(func() {
			defer func() { a.coverPicking = false }()
			if err == nil && selected.image != nil {
				a.setCoverLibrary(deviceID, current)
			}
			if a.selID != deviceID {
				return
			}
			if err != nil {
				a.coverError = "添加失败：" + err.Error()
				return
			}
			if selected.image != nil {
				a.selectCover(deviceID, selected)
			}
		})
	}()
}

func saveCoverTiles(st *store.Store, deviceID string, tiles []coverTile) error {
	covers := make([]store.Cover, len(tiles))
	for i, tile := range tiles {
		covers[i] = tile.cover
	}
	return st.SaveCovers(deviceID, covers)
}

func (a *App) removeCover() {
	window, deviceID, st := a.buildWin, a.selID, a.st
	if window == nil || st == nil || a.coverPicking || a.coverDevice != deviceID {
		return
	}
	key := (store.Cover{Data: a.coverData}).Key()
	var remaining []coverTile
	for _, tile := range a.coverLibraries[deviceID] {
		if tile.cover.Key() != key {
			remaining = append(remaining, tile)
		}
	}
	a.coverPicking = true
	go func() {
		err := saveCoverTiles(st, deviceID, remaining)
		window.Update(func() {
			a.coverPicking = false
			if err == nil {
				a.setCoverLibrary(deviceID, remaining)
			}
			if a.selID != deviceID {
				return
			}
			if err != nil {
				a.coverError = "移除失败：" + err.Error()
				return
			}
			a.coverImage, a.coverData, a.coverFilename, a.coverError = nil, nil, "", ""
			if len(remaining) > 0 {
				a.selectCover(deviceID, remaining[0])
			}
		})
	}()
}

func loadCoverImage(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (20<<20)+1))
	if err != nil {
		return nil, err
	}
	return anker.PrepareCover(data)
}
