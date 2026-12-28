//go:build fluidui && !server && !android

package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
)

type uiSFTPTab struct {
	remoteGen, localGen uint64
	nui                 *NativeUI
	tab                 *uiTab
	sessionID           string
	cwd                 string
	files               []session.FileItem
	localCwd            string
	localFiles          []session.FileItem
	dualPane            bool
	filter              string
	loading             bool
	errMsg              string
}

func newUISFTPTab(nui *NativeUI, tab *uiTab) *uiSFTPTab {
	home, _ := os.UserHomeDir()
	if home == "" {
		home = "/"
	}
	return &uiSFTPTab{
		nui:      nui,
		tab:      tab,
		cwd:      "/",
		localCwd: home,
		dualPane: true,
		loading:  true,
	}
}

func (st *uiSFTPTab) connect() {
	if st.tab.Conn == nil {
		return
	}
	cfg := *st.tab.Conn
	sessType := cfg.Type
	if sessType == "" {
		sessType = "sftp"
	}
	info, err := st.nui.app.CreateSession(sessType, cfg)
	if err != nil {
		st.nui.post(func() {
			st.loading = false
			st.errMsg = err.Error()
			st.tab.Status = session.StatusError
			st.nui.renderHeader()
			if st.nui.activeTabID == st.tab.ID {
				st.nui.renderActiveTab()
			}
		})
		return
	}
	st.nui.post(func() {
		if !st.nui.attachSession(st.tab, info) {
			return
		}
		st.sessionID = info.ID
		st.nui.renderHeader()
		st.listLocal(st.localCwd)
	})
}

func (st *uiSFTPTab) listLocal(dir string) {
	if st.sessionID == "" || st.tab.closed {
		return
	}
	st.localGen++
	gen := st.localGen
	go func() {
		res, err := st.nui.app.SftpListLocal(st.sessionID, dir)
		st.nui.post(func() {
			if st.tab.closed || gen != st.localGen {
				return
			}
			if err != nil {
				st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
				return
			}
			if res.Dir != "" {
				st.localCwd = res.Dir
			}
			st.localFiles = res.Files
			if st.nui.activeTabID == st.tab.ID {
				st.nui.renderActiveTab()
			}
		})
	}()
}
func (st *uiSFTPTab) listDir(dir string) {
	if st.sessionID == "" || st.tab.closed {
		return
	}
	st.remoteGen++
	gen := st.remoteGen
	st.loading = true
	st.errMsg = ""
	go func() {
		res, err := st.nui.app.SftpListRemote(st.sessionID, dir)
		st.nui.post(func() {
			if st.tab.closed || gen != st.remoteGen {
				return
			}
			st.loading = false
			if err != nil {
				st.errMsg = err.Error()
			} else {
				if res.Dir != "" {
					st.cwd = res.Dir
				}
				st.files = res.Files
			}
			if st.nui.activeTabID == st.tab.ID {
				st.nui.renderActiveTab()
			}
		})
	}()
}

func (st *uiSFTPTab) openFileEditor(item session.FileItem) {
	fullPath := path.Join(st.cwd, item.Name)
	go func() {
		b64, err := st.nui.app.SftpGetContent(st.sessionID, fullPath)
		if err != nil {
			st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
			return
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || !utf8.Valid(raw) || strings.IndexByte(string(raw), 0) >= 0 {
			st.nui.toast(st.nui.T("sftp.error"), "Use Vue to open binary or non-UTF-8 files", fluidui.Destructive)
			return
		}
		contentProp := fluidui.NewProperty(string(raw))
		st.nui.post(func() {
			body := fluidui.FlexColumn(
				fluidui.Textarea().ID("sftp-editor-area").BindValue(contentProp).Height(fluidui.Px(420)).Fill(),
			).Fill()
			footer := fluidui.FlexRow(
				fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{
					Variant: fluidui.Ghost,
					OnClick: st.nui.closeModal,
				}).ID("sftp-ed-cancel"),
				fluidui.FlexRow().Grow(1),
				fluidui.NewButton(st.nui.T("common.save"), fluidui.ButtonProps{
					Variant: fluidui.Default,
					Icons:   fluidui.IconSlots{Leading: lucide.Save, Options: fluidui.IconOptions{}},
					OnClick: func() {
						encoded := base64.StdEncoding.EncodeToString([]byte(contentProp.Get()))
						st.nui.closeModal()
						go func() {
							if err := st.nui.app.SftpPutContent(st.sessionID, fullPath, encoded, "utf-8"); err != nil {
								st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
							} else {
								st.nui.toast(st.nui.T("common.save"), fullPath, fluidui.Default)
							}
						}()
					},
				}).ID("sftp-ed-save"),
			).Gap(8).Fill()
			st.nui.showModal("dlg-sftp-editor", item.Name, fullPath, 720, body, footer)
		})
	}()
}

func (st *uiSFTPTab) showChmodDialog(item session.FileItem) {
	modeProp := fluidui.NewProperty("0644")
	if item.IsDir {
		modeProp.Set("0755")
	}
	fullPath := path.Join(st.cwd, item.Name)
	body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.permission")},
		fluidui.Input().ID("sftp-chmod-input").BindValue(modeProp).Placeholder("0644"),
	).Fill()
	footer := fluidui.FlexRow(
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(st.nui.T("common.confirm"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: func() {
				m := strings.TrimSpace(modeProp.Get())
				st.nui.closeModal()
				go func() {
					if err := st.nui.app.SftpChmod(st.sessionID, fullPath, m); err != nil {
						st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
					} else {
						st.nui.post(func() { st.listDir(st.cwd) })
					}
				}()
			},
		}),
	).Gap(8).Fill()
	st.nui.showModal("dlg-sftp-chmod", "Chmod · "+item.Name, fullPath, 360, body, footer)
}

func (st *uiSFTPTab) buildLocalPane() fluidui.Element {
	p := st.nui.palette
	localProp := fluidui.NewProperty(st.localCwd)

	toolbar := fluidui.FlexRow(
		fluidui.Text(st.nui.T("sftp.local")).FontSize(11).Weight(600).Color(p.Accent).NoShrink(),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.ArrowUp, Options: fluidui.IconOptions{}},
			OnClick:  func() { st.listLocal(filepath.Dir(st.localCwd)) },
		}).ID("sftp-loc-up-"+st.tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
		fluidui.NewInput(fluidui.InputProps{
			Value:    st.localCwd,
			OnCommit: func(v string) { st.listLocal(strings.TrimSpace(v)) },
		}).ID("sftp-loc-path-"+st.tab.ID).BindValue(localProp).Grow(1).Height(fluidui.Px(26)),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
			OnClick:  func() { st.listLocal(st.localCwd) },
		}).ID("sftp-loc-ref-"+st.tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
	).Gap(4).Padding(4, 8, 4, 8).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var rows []fluidui.Element
	for idx, f := range st.localFiles {
		item := f
		ic := lucide.File
		icColor := p.TextSecondary
		if item.IsDir {
			ic = lucide.Folder
			icColor = p.CatGroup
		}
		sizeStr := "-"
		if !item.IsDir {
			sizeStr = formatByteSize(item.Size)
		}
		rows = append(rows, clickable(fluidui.FlexRow(
			fluidui.NewIcon(ic, fluidui.IconOptions{Color: icColor}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
			fluidui.Text(item.Name).FontSize(12).Color(p.TextPrimary).Grow(1),
			fluidui.Text(sizeStr).FontSize(11).Color(p.TextMuted).Width(fluidui.Px(72)),
			fluidui.NewButton(st.nui.T("sftp.sendToRemote"), fluidui.ButtonProps{
				Variant:  fluidui.Ghost,
				IconOnly: true,
				Icons:    fluidui.IconSlots{Leading: lucide.Upload, Options: fluidui.IconOptions{Color: p.Accent}},
				OnClick: func() {
					src := filepath.Join(st.localCwd, item.Name)
					dst := path.Join(st.cwd, item.Name)
					go func() {
						if _, err := st.nui.app.SftpPut(st.sessionID, src, dst, item.IsDir); err != nil {
							st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
						} else {
							st.nui.toast(st.nui.T("sftp.sendToRemote"), item.Name, fluidui.Default)
							st.nui.post(func() { st.listDir(st.cwd) })
						}
					}()
				},
			}).ID(fmt.Sprintf("sftp-up-%s-%d", st.tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
		).ID(fmt.Sprintf("sftp-loc-row-%s-%d", st.tab.ID, idx)).
			Gap(6).Padding(4, 8, 4, 8).Align(fluidui.AlignCenter).Radius(4), func() {
			if item.IsDir {
				st.listLocal(filepath.Join(st.localCwd, item.Name))
			}
		}))
	}

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(1).Padding(4).Fill(),
	).ID("sftp-loc-list-" + st.tab.ID).Grow(1).Fill()

	return fluidui.FlexColumn(toolbar, scroll).ID("sftp-loc-pane-" + st.tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

func (st *uiSFTPTab) buildRemotePane() fluidui.Element {
	p := st.nui.palette
	pathProp := fluidui.NewProperty(st.cwd)

	toolbar := fluidui.FlexRow(
		fluidui.Text(st.nui.T("sftp.remote")).FontSize(11).Weight(600).Color(p.CatFileTransfer).NoShrink(),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.ArrowUp, Options: fluidui.IconOptions{}},
			OnClick:  func() { st.listDir(path.Dir(st.cwd)) },
		}).ID("sftp-up-"+st.tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
		fluidui.NewInput(fluidui.InputProps{
			Value:    st.cwd,
			OnCommit: func(v string) { st.listDir(strings.TrimSpace(v)) },
		}).ID("sftp-path-"+st.tab.ID).BindValue(pathProp).Grow(1).Height(fluidui.Px(26)),
		fluidui.NewInput(fluidui.InputProps{
			Value:       st.filter,
			Placeholder: st.nui.T("sftp.filterByName"),
			OnChange: func(v string) {
				st.filter = v
				st.nui.renderActiveTab()
			},
		}).ID("sftp-filter-"+st.tab.ID).Width(fluidui.Px(120)).Height(fluidui.Px(26)),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
			OnClick:  func() { st.listDir(st.cwd) },
		}).ID("sftp-refresh-"+st.tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.FolderPlus, Options: fluidui.IconOptions{}},
			OnClick: func() {
				nameProp := fluidui.NewProperty("")
				body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.name")},
					fluidui.Input().ID("sftp-mkdir-name").BindValue(nameProp),
				).Fill()
				footer := fluidui.FlexRow(
					fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
					fluidui.FlexRow().Grow(1),
					fluidui.NewButton(st.nui.T("common.confirm"), fluidui.ButtonProps{
						Variant: fluidui.Default,
						OnClick: func() {
							nm := strings.TrimSpace(nameProp.Get())
							if nm == "" {
								return
							}
							st.nui.closeModal()
							target := path.Join(st.cwd, nm)
							go func() {
								if err := st.nui.app.SftpMakeDir(st.sessionID, target); err != nil {
									st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								} else {
									st.nui.post(func() { st.listDir(st.cwd) })
								}
							}()
						},
					}),
				).Gap(8).Fill()
				st.nui.showModal("dlg-sftp-mkdir", st.nui.T("sftp.newDirectory"), "", 380, body, footer)
			},
		}).ID("sftp-mkdir-"+st.tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.Columns2, Options: fluidui.IconOptions{}},
			OnClick: func() {
				st.dualPane = !st.dualPane
				st.nui.renderActiveTab()
			},
		}).ID("sftp-dual-"+st.tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
	).Gap(4).Padding(4, 8, 4, 8).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	header := fluidui.FlexRow(
		fluidui.Text(st.nui.T("sftp.name")).FontSize(11).Weight(600).Color(p.TextMuted).Grow(1),
		fluidui.Text(st.nui.T("sftp.size")).FontSize(11).Weight(600).Color(p.TextMuted).Width(fluidui.Px(75)),
		fluidui.Text(st.nui.T("sftp.permission")).FontSize(11).Weight(600).Color(p.TextMuted).Width(fluidui.Px(85)),
		fluidui.Text("").Width(fluidui.Px(78)),
	).Gap(6).Padding(5, 10, 5, 10).Background(fluidui.Solid(p.BgTitlebar)).NoShrink()

	var rows []fluidui.Element
	if st.errMsg != "" {
		rows = append(rows, fluidui.Text(st.errMsg).Color(p.Error).Padding(16))
	} else if st.loading && len(st.files) == 0 {
		rows = append(rows, fluidui.Text(st.nui.T("companion.connecting")).Color(p.TextMuted).Padding(16))
	} else {
		q := strings.ToLower(strings.TrimSpace(st.filter))
		for idx, f := range st.files {
			item := f
			if q != "" && !strings.Contains(strings.ToLower(item.Name), q) {
				continue
			}
			ic := lucide.File
			icColor := p.TextSecondary
			if item.IsDir {
				ic = lucide.Folder
				icColor = p.CatGroup
			}
			sizeStr := "-"
			if !item.IsDir {
				sizeStr = formatByteSize(item.Size)
			}
			row := clickable(fluidui.FlexRow(
				fluidui.NewIcon(ic, fluidui.IconOptions{Color: icColor}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
				fluidui.Text(item.Name).FontSize(12).Color(p.TextPrimary).Grow(1),
				fluidui.Text(sizeStr).FontSize(11).Color(p.TextMuted).Width(fluidui.Px(75)),
				fluidui.Text(item.Mode).FontSize(11).Color(p.TextMuted).Width(fluidui.Px(85)),
				fluidui.NewButton(st.nui.T("sftp.sendToLocal"), fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Download, Options: fluidui.IconOptions{Color: p.Accent}},
					OnClick: func() {
						src := path.Join(st.cwd, item.Name)
						dst := filepath.Join(st.localCwd, item.Name)
						go func() {
							if _, err := st.nui.app.SftpGet(st.sessionID, src, dst, item.IsDir); err != nil {
								st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
							} else {
								st.nui.toast(st.nui.T("sftp.sendToLocal"), item.Name, fluidui.Default)
								st.nui.post(func() { st.listLocal(st.localCwd) })
							}
						}()
					},
				}).ID(fmt.Sprintf("sftp-dl-%s-%d", st.tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
				fluidui.NewButton("Chmod", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Shield, Options: fluidui.IconOptions{}},
					OnClick:  func() { st.showChmodDialog(item) },
				}).ID(fmt.Sprintf("sftp-chmod-%s-%d", st.tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
				fluidui.NewButton("", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Trash, Options: fluidui.IconOptions{Color: p.Error}},
					OnClick: func() {
						full := path.Join(st.cwd, item.Name)
						st.nui.confirmAction(st.nui.T("common.delete"), full, func() {
							go func() {
								if err := st.nui.app.SftpRemove(st.sessionID, full, item.IsDir); err != nil {
									st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								} else {
									st.nui.post(func() { st.listDir(st.cwd) })
								}
							}()
						})
					},
				}).ID(fmt.Sprintf("sftp-del-%s-%d", st.tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
			).ID(fmt.Sprintf("sftp-row-%s-%d", st.tab.ID, idx)).
				Gap(6).
				Padding(4, 10, 4, 10).
				Align(fluidui.AlignCenter).
				Radius(4), func() {
				if item.IsDir {
					st.listDir(path.Join(st.cwd, item.Name))
				} else {
					st.openFileEditor(item)
				}
			})
			rows = append(rows, row)
		}
	}

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(1).Padding(4).Fill(),
	).ID("sftp-list-" + st.tab.ID).Grow(1).Fill()

	return fluidui.FlexColumn(toolbar, header, scroll).ID("sftp-rem-pane-" + st.tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

func (st *uiSFTPTab) build() fluidui.Element {
	if !st.dualPane {
		return st.buildRemotePane()
	}
	return fluidui.NewResizable(fluidui.ResizableProps{
		Options: fluidui.ResizableOptions{WithHandle: true},
	}, st.buildLocalPane(), st.buildRemotePane()).ID("sftp-dual-split-" + st.tab.ID).Grow(1).Fill()
}

func formatByteSize(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
