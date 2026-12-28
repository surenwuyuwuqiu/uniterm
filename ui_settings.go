//go:build fluidui && !server && !android

package main

import (
	"fmt"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
)

type uiSettingsTab struct {
	nui     *NativeUI
	section string
}

func newUISettingsTab(nui *NativeUI) *uiSettingsTab {
	return &uiSettingsTab{
		nui:     nui,
		section: "general",
	}
}

func (st *uiSettingsTab) build() fluidui.Element {
	p := st.nui.palette

	sections := []struct {
		ID    string
		Label string
		Icon  lucide.Icon
	}{
		{"general", st.nui.T("settings.basic"), lucide.SlidersHorizontal},
		{"appearance", st.nui.T("settings.appearance"), lucide.Palette},
		{"terminal", st.nui.T("settings.terminal"), lucide.Terminal},
		{"fileTransfer", st.nui.T("settings.fileTransferSection"), lucide.FolderSync},
		{"shortcuts", st.nui.T("shortcut.globalHotkeys"), lucide.Keyboard},
		{"identities", st.nui.T("settings.identities"), lucide.KeyRound},
		{"proxies", st.nui.T("settings.proxies"), lucide.Globe},
		{"tunnels", st.nui.T("settings.tunnels"), lucide.ArrowLeftRight},
		{"ai", st.nui.T("settings.modelList"), lucide.Bot},
		{"skills", st.nui.T("settings.skills"), lucide.Sparkles},
		{"mcp", st.nui.T("settings.mcpSection"), lucide.Plug},
		{"sync", st.nui.T("settings.sync"), lucide.Cloud},
		{"about", st.nui.T("settings.about"), lucide.Info},
	}

	var navBtns []fluidui.Element
	for _, s := range sections {
		sec := s
		active := st.section == sec.ID
		bg := p.BgTitlebar
		fg := p.TextSecondary
		icCol := p.TextMuted
		if active {
			bg = p.BgSurface
			fg = p.TextPrimary
			icCol = p.Accent
		}
		navBtns = append(navBtns, clickable(
			fluidui.FlexRow(
				fluidui.NewIcon(sec.Icon, fluidui.IconOptions{Color: icCol}).Width(fluidui.Px(15)).Height(fluidui.Px(15)).NoShrink(),
				fluidui.Text(sec.Label).FontSize(13).Color(fg).Grow(1),
			).ID("set-nav-"+sec.ID).Gap(8).Height(fluidui.Px(34)).Padding(0, 10, 0, 10).Align(fluidui.AlignCenter).Radius(6).Background(fluidui.Solid(bg)).Width(fluidui.Percent(100)),
			func() {
				st.section = sec.ID
				st.nui.renderActiveTab()
			},
		))
	}

	leftNav := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(navBtns...).Gap(3).Padding(12).Width(fluidui.Percent(100)),
	).ID("settings-nav-scroll").Width(fluidui.Px(210)).NoShrink().Background(fluidui.Solid(p.BgTitlebar))

	var content fluidui.Element
	switch st.section {
	case "appearance":
		content = st.buildAppearance()
	case "terminal":
		content = st.buildTerminal()
	case "fileTransfer":
		content = st.buildFileTransfer()
	case "shortcuts":
		content = st.buildShortcuts()
	case "identities":
		content = st.buildIdentities()
	case "proxies":
		content = st.buildProxies()
	case "tunnels":
		content = st.buildTunnels()
	case "ai":
		content = st.buildAI()
	case "skills":
		content = st.buildSkills()
	case "mcp":
		content = st.buildMCP()
	case "sync":
		content = st.buildSync()
	case "about":
		content = st.buildAbout()
	default:
		content = st.buildGeneral()
	}

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(content).Padding(24).MaxWidth(fluidui.Px(780)).Width(fluidui.Percent(100)),
	).ID("settings-scroll").Grow(1).Fill()

	return fluidui.FlexRow(
		leftNav,
		fluidui.FlexColumn().Width(fluidui.Px(1)).NoShrink().Background(fluidui.Solid(p.BorderHairline)),
		scroll,
	).ID("settings-tab-root").Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

func (st *uiSettingsTab) buildGeneral() fluidui.Element {
	p := st.nui.palette
	var langOpts []fluidui.SelectOption
	for _, l := range uiSupportedLocales {
		langOpts = append(langOpts, fluidui.SelectOption{Value: l.Code, Label: l.Label})
	}
	curLang := st.nui.settings.Language
	if curLang == "" {
		curLang = "system"
	}
	return fluidui.FlexColumn(
		fluidui.Text(st.nui.T("settings.basic")).FontSize(18).Weight(700).Color(p.TextPrimary),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.language")},
			fluidui.NewSelect(fluidui.SelectProps{
				Value:   curLang,
				Options: langOpts,
				OnChange: func(v string) {
					st.nui.settings.Language = v
					st.nui.i18n.SetLanguage(v)
					st.nui.saveAndApplySettings()
				},
			}).ID("set-lang-select").Width(fluidui.Px(220)).Height(fluidui.Px(32)),
		),
		fluidui.FlexRow(
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: st.nui.settings.CloseToTray,
				OnChange: func(v bool) {
					st.nui.settings.CloseToTray = v
					st.nui.saveAndApplySettings()
				},
			}).ID("set-close-tray"),
			fluidui.Text(st.nui.T("settings.closeToTray")).FontSize(13).Color(p.TextPrimary),
		).Gap(10).Align(fluidui.AlignCenter),
		fluidui.FlexRow(
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: st.nui.settings.ShowTrayIcon == nil || *st.nui.settings.ShowTrayIcon,
				OnChange: func(v bool) {
					val := v
					st.nui.settings.ShowTrayIcon = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-show-tray"),
			fluidui.Text(st.nui.T("settings.traySection")).FontSize(13).Color(p.TextPrimary),
		).Gap(10).Align(fluidui.AlignCenter),
	).Gap(16).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildAppearance() fluidui.Element {
	p := st.nui.palette
	themeMode := st.nui.settings.Theme
	if themeMode == "" {
		themeMode = "system"
	}
	accent := st.nui.settings.ThemeColorPreset
	if accent == "" {
		accent = "default"
	}
	var accentOpts []fluidui.SelectOption
	for _, ap := range uiAccentPresets {
		accentOpts = append(accentOpts, fluidui.SelectOption{Value: ap.ID, Label: st.nui.T(ap.LabelKey)})
	}
	radiusProp := fluidui.NewProperty(strconv.Itoa(int(st.nui.controlRadius())))
	return fluidui.FlexColumn(
		fluidui.Text(st.nui.T("settings.appearance")).FontSize(18).Weight(700).Color(p.TextPrimary),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.theme")},
			fluidui.NewSelect(fluidui.SelectProps{
				Value: themeMode,
				Options: []fluidui.SelectOption{
					{Value: "system", Label: st.nui.T("settings.themeSystem")},
					{Value: "dark", Label: st.nui.T("settings.themeDark")},
					{Value: "light", Label: st.nui.T("settings.themeLight")},
				},
				OnChange: func(v string) {
					st.nui.settings.Theme = v
					st.nui.saveAndApplySettings()
				},
			}).ID("set-theme-mode").Width(fluidui.Px(220)).Height(fluidui.Px(32)),
		),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.themeColor")},
			fluidui.NewSelect(fluidui.SelectProps{
				Value:   accent,
				Options: accentOpts,
				OnChange: func(v string) {
					st.nui.settings.ThemeColorPreset = v
					st.nui.saveAndApplySettings()
				},
			}).ID("set-theme-accent").Width(fluidui.Px(220)).Height(fluidui.Px(32)),
		),
		fluidui.NewField(fluidui.FieldProps{Label: "Control Radius (px)"},
			fluidui.NewInput(fluidui.InputProps{
				Value: radiusProp.Get(),
				OnCommit: func(v string) {
					if r, err := strconv.Atoi(v); err == nil && r >= 0 && r <= 16 {
						st.nui.settings.UiControlRadius = &r
						st.nui.saveAndApplySettings()
					}
				},
			}).ID("set-radius-input").BindValue(radiusProp).Width(fluidui.Px(100)).Height(fluidui.Px(30)),
		),
	).Gap(16).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildTerminal() fluidui.Element {
	p := st.nui.palette
	fontSize := st.nui.settings.Terminal.FontSize
	if fontSize <= 0 {
		fontSize = 14
	}
	scrollback := st.nui.settings.Terminal.MaxHistoryLines
	if scrollback <= 0 {
		scrollback = 5000
	}
	fontProp := fluidui.NewProperty(strconv.Itoa(fontSize))
	sbProp := fluidui.NewProperty(strconv.Itoa(scrollback))
	logDirProp := fluidui.NewProperty(st.nui.settings.Terminal.SessionLogDir)

	termTheme := st.nui.settings.Terminal.Theme
	if termTheme == "" {
		termTheme = "follow-app"
	}
	cursorStyle := st.nui.settings.Terminal.CursorStyle
	if cursorStyle == "" {
		cursorStyle = "block"
	}

	return fluidui.FlexColumn(
		fluidui.Text(st.nui.T("settings.terminal")).FontSize(18).Weight(700).Color(p.TextPrimary),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.terminalTheme")},
			fluidui.NewSelect(fluidui.SelectProps{
				Value: termTheme,
				Options: []fluidui.SelectOption{
					{Value: "follow-app", Label: st.nui.T("settings.followAppTheme")},
					{Value: "dracula", Label: "Dracula"},
					{Value: "nord", Label: "Nord"},
					{Value: "tokyo-night", Label: "Tokyo Night"},
					{Value: "monokai", Label: "Monokai"},
					{Value: "solarized-dark", Label: "Solarized Dark"},
					{Value: "light", Label: "Light"},
				},
				OnChange: func(v string) {
					st.nui.settings.Terminal.Theme = v
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-theme").Width(fluidui.Px(220)).Height(fluidui.Px(32)),
		),
		fluidui.FlexRow(
			fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.fontSize")},
				fluidui.Input().ID("set-term-fontsize").BindValue(fontProp).Width(fluidui.Px(110)).Height(fluidui.Px(30)),
			),
			fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.maxHistory")},
				fluidui.Input().ID("set-term-scrollback").BindValue(sbProp).Width(fluidui.Px(140)).Height(fluidui.Px(30)),
			),
			fluidui.NewField(fluidui.FieldProps{Label: "Cursor"},
				fluidui.NewSelect(fluidui.SelectProps{
					Value: cursorStyle,
					Options: []fluidui.SelectOption{
						{Value: "block", Label: "Block"},
						{Value: "underline", Label: "Underline"},
						{Value: "bar", Label: "Bar"},
					},
					OnChange: func(v string) {
						st.nui.settings.Terminal.CursorStyle = v
						st.nui.saveAndApplySettings()
					},
				}).ID("set-term-cursor").Width(fluidui.Px(130)).Height(fluidui.Px(30)),
			),
		).Gap(12),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.sessionLogSection")},
			fluidui.Input().ID("set-term-logdir").BindValue(logDirProp).Placeholder(st.nui.app.DefaultSessionLogDir()).Width(fluidui.Px(420)).Height(fluidui.Px(30)),
		),
		fluidui.NewButton(st.nui.T("common.save"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: func() {
				if v, err := strconv.Atoi(fontProp.Get()); err == nil && v >= 8 && v <= 40 {
					st.nui.settings.Terminal.FontSize = v
				}
				if v, err := strconv.Atoi(sbProp.Get()); err == nil && v >= 100 {
					st.nui.settings.Terminal.MaxHistoryLines = v
				}
				st.nui.settings.Terminal.SessionLogDir = logDirProp.Get()
				st.nui.saveAndApplySettings()
				st.nui.toast(st.nui.T("common.save"), "", fluidui.Default)
			},
		}).ID("set-term-save").Width(fluidui.Px(120)).Height(fluidui.Px(32)),
	).Gap(16).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildFileTransfer() fluidui.Element {
	p := st.nui.palette
	sftpDirProp := fluidui.NewProperty(st.nui.settings.Terminal.SftpDownloadDir)
	zmodemDirProp := fluidui.NewProperty(st.nui.settings.Terminal.ZmodemDownloadDir)
	return fluidui.FlexColumn(
		fluidui.Text(st.nui.T("settings.fileTransferSection")).FontSize(18).Weight(700).Color(p.TextPrimary),
		fluidui.NewField(fluidui.FieldProps{Label: "SFTP Download Dir"},
			fluidui.Input().ID("set-sftp-dir").BindValue(sftpDirProp).Placeholder("~/Downloads").Width(fluidui.Px(420)).Height(fluidui.Px(30)),
		),
		fluidui.NewField(fluidui.FieldProps{Label: "Zmodem Download Dir"},
			fluidui.Input().ID("set-zmodem-dir").BindValue(zmodemDirProp).Placeholder("~/Downloads").Width(fluidui.Px(420)).Height(fluidui.Px(30)),
		),
		fluidui.NewButton(st.nui.T("common.save"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: func() {
				st.nui.settings.Terminal.SftpDownloadDir = sftpDirProp.Get()
				st.nui.settings.Terminal.ZmodemDownloadDir = zmodemDirProp.Get()
				st.nui.saveAndApplySettings()
				st.nui.toast(st.nui.T("common.save"), "", fluidui.Default)
			},
		}).Width(fluidui.Px(120)).Height(fluidui.Px(32)),
	).Gap(16).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildShortcuts() fluidui.Element {
	p := st.nui.palette
	rows := []fluidui.Element{
		fluidui.Text(st.nui.T("shortcut.globalHotkeys")).FontSize(18).Weight(700).Color(p.TextPrimary),
	}
	bindings := [][2]string{
		{"⌘1 ~ ⌘9", "Switch Tab 1–9"},
		{"⌘T", st.nui.T("conn.startLocalTerminal")},
		{"⌘N", st.nui.T("header.newConnection")},
		{"⌘W", st.nui.T("common.close")},
		{"⌘K", st.nui.T("sidebar.searchPlaceholder")},
		{"⌘B", st.nui.T("sidebar.locSidebar")},
		{"⌘J", st.nui.T("sidebar.locBottom")},
		{"⌘I", st.nui.T("sidebar.locRight")},
		{"⌘,", st.nui.T("settings.title")},
	}
	for _, b := range bindings {
		rows = append(rows, fluidui.FlexRow(
			fluidui.Text(b[1]).FontSize(13).Color(p.TextPrimary).Grow(1),
			fluidui.Text(b[0]).FontSize(12).Weight(600).Color(p.Accent),
		).Padding(8, 12, 8, 12).Radius(6).Background(fluidui.Solid(p.BgElevated)).Width(fluidui.Percent(100)))
	}
	return fluidui.FlexColumn(rows...).Gap(6).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildIdentities() fluidui.Element {
	p := st.nui.palette
	data, _ := st.nui.app.LoadIdentities()
	var rows []fluidui.Element
	rows = append(rows, fluidui.Text(st.nui.T("settings.identities")).FontSize(18).Weight(700).Color(p.TextPrimary))
	if len(data.Identities) == 0 {
		rows = append(rows, fluidui.Text(st.nui.T("sidebar.noSearchResults")).Color(p.TextMuted))
	} else {
		for _, id := range data.Identities {
			rows = append(rows, fluidui.FlexRow(
				fluidui.NewIcon(lucide.KeyRound, fluidui.IconOptions{Color: p.Accent}).Width(fluidui.Px(15)).Height(fluidui.Px(15)),
				fluidui.Text(id.Name).FontSize(13).Weight(600).Color(p.TextPrimary).Grow(1),
				fluidui.Text(id.Username).FontSize(12).Color(p.TextMuted),
				fluidui.Text(id.AuthType).FontSize(11).Color(p.TextDisabled),
			).Gap(8).Padding(10).Radius(6).Background(fluidui.Solid(p.BgElevated)).Border(1, fluidui.Solid(p.BorderSubtle)).Width(fluidui.Percent(100)))
		}
	}
	return fluidui.FlexColumn(rows...).Gap(10).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildProxies() fluidui.Element {
	p := st.nui.palette
	data, _ := st.nui.app.LoadProxies()
	var rows []fluidui.Element
	rows = append(rows, fluidui.Text(st.nui.T("settings.proxies")).FontSize(18).Weight(700).Color(p.TextPrimary))
	if len(data.Proxies) == 0 {
		rows = append(rows, fluidui.Text(st.nui.T("sidebar.noSearchResults")).Color(p.TextMuted))
	} else {
		for _, px := range data.Proxies {
			rows = append(rows, fluidui.FlexRow(
				fluidui.NewIcon(lucide.Globe, fluidui.IconOptions{Color: p.Info}).Width(fluidui.Px(15)).Height(fluidui.Px(15)),
				fluidui.Text(px.Name).FontSize(13).Weight(600).Color(p.TextPrimary).Grow(1),
				fluidui.Text(fmt.Sprintf("%s://%s:%d", px.Kind, px.Host, px.Port)).FontSize(12).Color(p.TextMuted),
			).Gap(8).Padding(10).Radius(6).Background(fluidui.Solid(p.BgElevated)).Border(1, fluidui.Solid(p.BorderSubtle)).Width(fluidui.Percent(100)))
		}
	}
	return fluidui.FlexColumn(rows...).Gap(10).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildTunnels() fluidui.Element {
	p := st.nui.palette
	data, _ := st.nui.app.LoadTunnels()
	var rows []fluidui.Element
	rows = append(rows, fluidui.Text(st.nui.T("settings.tunnels")).FontSize(18).Weight(700).Color(p.TextPrimary))
	if len(data.Tunnels) == 0 {
		rows = append(rows, fluidui.Text(st.nui.T("tunnels.empty")).Color(p.TextMuted))
	} else {
		for _, tun := range data.Tunnels {
			t := tun
			rows = append(rows, fluidui.FlexRow(
				fluidui.NewIcon(lucide.ArrowLeftRight, fluidui.IconOptions{Color: p.Accent}).Width(fluidui.Px(15)).Height(fluidui.Px(15)),
				fluidui.Text(t.Name).FontSize(13).Weight(600).Color(p.TextPrimary).Grow(1),
				fluidui.Text(fmt.Sprintf("%s:%d -> %s:%d", t.ListenHost, t.ListenPort, t.TargetHost, t.TargetPort)).FontSize(12).Color(p.TextMuted),
			).Gap(8).Padding(10).Radius(6).Background(fluidui.Solid(p.BgElevated)).Border(1, fluidui.Solid(p.BorderSubtle)).Width(fluidui.Percent(100)))
		}
	}
	return fluidui.FlexColumn(rows...).Gap(10).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildAI() fluidui.Element {
	p := st.nui.palette
	cfg, _ := st.nui.app.LoadAIModels()
	var rows []fluidui.Element
	rows = append(rows, fluidui.Text(st.nui.T("settings.modelList")).FontSize(18).Weight(700).Color(p.TextPrimary))
	if len(cfg.Models) == 0 {
		rows = append(rows, fluidui.Text(st.nui.T("sidebar.noSearchResults")).Color(p.TextMuted))
	} else {
		for _, m := range cfg.Models {
			rows = append(rows, fluidui.FlexRow(
				fluidui.NewIcon(lucide.Bot, fluidui.IconOptions{Color: p.Accent}).Width(fluidui.Px(15)).Height(fluidui.Px(15)),
				fluidui.Text(m.Name).FontSize(13).Weight(600).Color(p.TextPrimary).Grow(1),
				fluidui.Text(m.Protocol).FontSize(11).Color(p.TextDisabled),
				fluidui.Text(m.Model).FontSize(12).Color(p.TextMuted),
			).Gap(8).Padding(10).Radius(6).Background(fluidui.Solid(p.BgElevated)).Border(1, fluidui.Solid(p.BorderSubtle)).Width(fluidui.Percent(100)))
		}
	}
	return fluidui.FlexColumn(rows...).Gap(10).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildSkills() fluidui.Element {
	p := st.nui.palette
	skills, _ := st.nui.app.ListSkills()
	var rows []fluidui.Element
	rows = append(rows, fluidui.Text(st.nui.T("settings.skills")).FontSize(18).Weight(700).Color(p.TextPrimary))
	if len(skills) == 0 {
		rows = append(rows, fluidui.Text(st.nui.T("sidebar.noSearchResults")).Color(p.TextMuted))
	} else {
		for _, sk := range skills {
			rows = append(rows, fluidui.FlexRow(
				fluidui.NewIcon(lucide.Sparkles, fluidui.IconOptions{Color: p.Accent}).Width(fluidui.Px(15)).Height(fluidui.Px(15)),
				fluidui.Text(sk.Name).FontSize(13).Weight(600).Color(p.TextPrimary).Grow(1),
				fluidui.Text(sk.Description).FontSize(11).Color(p.TextMuted),
			).Gap(8).Padding(10).Radius(6).Background(fluidui.Solid(p.BgElevated)).Border(1, fluidui.Solid(p.BorderSubtle)).Width(fluidui.Percent(100)))
		}
	}
	return fluidui.FlexColumn(rows...).Gap(10).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildMCP() fluidui.Element {
	p := st.nui.palette
	return fluidui.FlexColumn(
		fluidui.Text(st.nui.T("settings.mcpSection")).FontSize(18).Weight(700).Color(p.TextPrimary),
		fluidui.Text(st.nui.T("settings.mcpSectionDesc")).FontSize(13).Color(p.TextMuted),
	).Gap(10).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildSync() fluidui.Element {
	p := st.nui.palette
	statusProp := fluidui.NewProperty("")
	return fluidui.FlexColumn(
		fluidui.Text(st.nui.T("settings.sync")).FontSize(18).Weight(700).Color(p.TextPrimary),
		fluidui.NewButton("Test Sync Connection", fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			OnClick: func() {
				statusProp.Set("Testing...")
				go func() {
					if err := st.nui.app.SyncTestConnection(); err != nil {
						st.nui.post(func() { statusProp.Set("Error: " + err.Error()) })
					} else {
						st.nui.post(func() { statusProp.Set("Sync connection OK") })
					}
				}()
			},
		}).Width(fluidui.Px(180)).Height(fluidui.Px(32)),
		fluidui.Text("").BindText(statusProp).FontSize(12).Color(p.Accent),
	).Gap(12).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildAbout() fluidui.Element {
	p := st.nui.palette
	return fluidui.FlexColumn(
		fluidui.Text("uniTerm").FontSize(22).Weight(700).Color(p.TextPrimary),
		fluidui.Text(fmt.Sprintf("Version: %s", Version)).FontSize(13).Color(p.TextSecondary),
		fluidui.Text("UI Engine: Wails v3.2 FluidUI (GPU-rendered native UI; WebView used only for RDP / VNC / SPICE / Built-in Web Browser).").FontSize(13).Color(p.TextMuted),
	).Gap(10).Width(fluidui.Percent(100))
}
