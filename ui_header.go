//go:build fluidui && !server && !android

package main

import (
	"fmt"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
)

func (n *NativeUI) renderHeader() {
	p := n.palette
	var items []fluidui.Element

	// 1. macOS: reserve 74px on the left for native AppKit traffic lights
	if runtime.GOOS == "darwin" {
		items = append(items,
			fluidui.FlexRow().ID("mac-traffic-light-spacer").Width(fluidui.Px(78)).Height(fluidui.Px(32)).NoShrink().WindowDrag(),
		)
	} else {
		items = append(items,
			iconBtn("header-brand", lucide.Terminal, 18, 32, p.Accent, n.openStartTab),
		)
	}

	// 2. Tab Strip (crisp 15px icons + 14px close button)
	var tabEls []fluidui.Element
	for i, t := range n.tabs {
		tab := t
		active := tab.ID == n.activeTabID
		bg := p.BgTitlebar
		fg := p.TextMuted
		if active {
			bg = p.BgSurface
			fg = p.TextPrimary
		}
		var tabParts []fluidui.Element
		if tab.Conn != nil && tab.Type != tabTypeMonitor {
			tabParts = append(tabParts, n.connectionIconEl(tab.Conn, tab.RemoteDistro, 16))
		} else {
			iconColor := p.TextMuted
			if tab.Type == tabTypeMonitor {
				iconColor = p.CatOther
			} else if active {
				iconColor = p.TextSecondary
			}
			tabParts = append(tabParts,
				fluidui.NewIcon(tabIconForType(tab.Type, tab.Conn), fluidui.IconOptions{
					Color: iconColor,
				}).Width(fluidui.Px(16)).Height(fluidui.Px(16)).NoShrink(),
			)
		}

		if tab.SessionID != "" || tab.Status == session.StatusConnecting || tab.Status == session.StatusError {
			dotColor := p.TextDisabled
			switch tab.Status {
			case session.StatusConnected:
				dotColor = p.Success
			case session.StatusConnecting:
				dotColor = p.Warning
			case session.StatusError:
				dotColor = p.Error
			}
			tabParts = append(tabParts,
				fluidui.FlexRow().Width(fluidui.Px(7)).Height(fluidui.Px(7)).Radius(4).Background(fluidui.Solid(dotColor)).NoShrink(),
			)
		}

		title := tab.Title
		if len([]rune(title)) > 18 {
			title = string([]rune(title)[:17]) + "…"
		}
		tabParts = append(tabParts,
			fluidui.Text(title).FontSize(14).Color(fg).NoShrink(),
		)

		if i < 9 {
			hint := fmt.Sprintf("⌘%d", i+1)
			if runtime.GOOS != "darwin" {
				hint = fmt.Sprintf("^%d", i+1)
			}
			tabParts = append(tabParts,
				fluidui.Text(hint).FontSize(12).Color(p.TextDisabled).NoShrink(),
			)
		}

		if len(n.tabs) > 1 || tab.Type != tabTypeStart {
			tabParts = append(tabParts,
				iconBtn("tab-close-"+tab.ID, lucide.X, 14, 22, p.TextMuted, func() { n.closeTab(tab.ID) }),
			)
		}

		tabItem := clickable(fluidui.FlexRow(tabParts...).
			ID("tab-pill-"+tab.ID).
			Gap(7).
			Padding(0, 10, 0, 12).
			Height(fluidui.Px(32)).
			Align(fluidui.AlignCenter).
			Radius(7).
			Background(fluidui.Solid(bg)).
			NoShrink(), func() { n.activateTab(tab.ID) })
		if active {
			tabItem = tabItem.Border(1, fluidui.Solid(p.BorderSubtle))
		}
		tabEls = append(tabEls, tabItem)
	}

	// Put WindowDrag() ONLY on the trailing empty drag spacer so every tab pill,
	// close icon, "+" button, and dock toggle receives clicks cleanly on macOS!
	tabEls = append(tabEls,
		iconBtn("header-new-tab", lucide.Plus, 18, 30, p.TextSecondary, n.openStartTab),
		fluidui.FlexRow().ID("header-drag-spacer").Height(fluidui.Px(32)).Grow(1).WindowDrag(),
	)

	items = append(items,
		fluidui.FlexRow(tabEls...).ID("header-tab-strip").Gap(4).Align(fluidui.AlignCenter).Grow(1),
	)

	// 3. Dock panel toggles (crisp 17px icons matching macOS original!)
	leftCol := p.TextMuted
	if n.sidebarVisible {
		leftCol = p.TextPrimary
	}
	botCol := p.TextMuted
	if n.bottomPanelVisible {
		botCol = p.TextPrimary
	}
	rightCol := p.TextMuted
	if n.rightPanelVisible {
		rightCol = p.TextPrimary
	}

	items = append(items, fluidui.FlexRow(
		iconBtn("toggle-left-dock", lucide.PanelLeft, 19, 32, leftCol, n.toggleSidebar),
		iconBtn("toggle-bottom-dock", lucide.PanelBottom, 19, 32, botCol, n.toggleBottomDock),
		iconBtn("toggle-right-dock", lucide.PanelRight, 19, 32, rightCol, n.toggleRightDock),
	).Gap(2).Align(fluidui.AlignCenter).NoShrink())

	// 4. Main Menu Dropdown (1:1 matching original uniTerm ☰ menu)
	items = append(items, n.buildHeaderMainMenu())

	// 5. Windows/Linux frameless window controls
	if n.frameless && runtime.GOOS != "darwin" {
		items = append(items, fluidui.FlexRow(
			iconBtn("win-min", lucide.Minus, 15, 32, p.TextSecondary, func() {
				if n.app.window != nil {
					n.app.window.Minimise()
				}
			}),
			iconBtn("win-max", lucide.Square, 13, 32, p.TextSecondary, func() {
				if n.app.window != nil {
					n.app.window.ToggleMaximise()
				}
			}),
			iconBtn("win-close", lucide.X, 15, 32, p.TextSecondary, func() {
				if n.app.window != nil {
					n.app.window.Close()
				}
			}),
		).Gap(0).Align(fluidui.AlignCenter).NoShrink())
	}

	bar := fluidui.FlexRow(items...).
		ID("app-header-bar").
		Gap(4).
		Padding(0, 10, 0, 4).
		Align(fluidui.AlignCenter).
		Fill().
		Background(fluidui.Solid(p.BgTitlebar))

	n.replaceChildren("app-header-host", bar)
}

func (n *NativeUI) buildHeaderMainMenu() fluidui.Element {
	themeChildren := []fluidui.SelectOption{
		{Value: "theme:system", Label: n.T("settings.themeSystem"), Icons: fluidui.IconSlots{Leading: lucide.Monitor}, Checked: n.settings.Theme == "" || n.settings.Theme == "system"},
		{Value: "theme:dark", Label: n.T("settings.themeDark"), Icons: fluidui.IconSlots{Leading: lucide.Moon}, Checked: n.settings.Theme == "dark"},
		{Value: "theme:light", Label: n.T("settings.themeLight"), Icons: fluidui.IconSlots{Leading: lucide.Sun}, Checked: n.settings.Theme == "light"},
	}
	for _, ap := range uiAccentPresets {
		themeChildren = append(themeChildren, fluidui.SelectOption{
			Value:   "accent:" + ap.ID,
			Label:   n.T(ap.LabelKey),
			Checked: n.settings.ThemeColorPreset == ap.ID,
		})
	}

	termThemeChildren := []fluidui.SelectOption{
		{Value: "tterm:follow-app", Label: n.T("settings.followAppTheme"), Checked: n.settings.Terminal.Theme == "" || n.settings.Terminal.Theme == "follow-app"},
		{Value: "tterm:dracula", Label: "Dracula", Checked: n.settings.Terminal.Theme == "dracula"},
		{Value: "tterm:nord", Label: "Nord", Checked: n.settings.Terminal.Theme == "nord"},
		{Value: "tterm:tokyo-night", Label: "Tokyo Night", Checked: n.settings.Terminal.Theme == "tokyo-night"},
		{Value: "tterm:monokai", Label: "Monokai", Checked: n.settings.Terminal.Theme == "monokai"},
		{Value: "tterm:solarized-dark", Label: "Solarized Dark", Checked: n.settings.Terminal.Theme == "solarized-dark"},
		{Value: "tterm:light", Label: "Light", Checked: n.settings.Terminal.Theme == "light"},
	}

	var langChildren []fluidui.SelectOption
	for _, loc := range uiSupportedLocales {
		langChildren = append(langChildren, fluidui.SelectOption{
			Value:   "lang:" + loc.Code,
			Label:   loc.Label,
			Checked: n.settings.Language == loc.Code || (loc.Code == "system" && n.settings.Language == ""),
		})
	}

	connChildren := []fluidui.SelectOption{
		{Value: "action:new-conn", Label: n.T("header.newConnection"), Icons: fluidui.IconSlots{Leading: lucide.Plus}},
		{Value: "action:new-ws", Label: n.T("workspace.newWorkspace"), Icons: fluidui.IconSlots{Leading: lucide.LayoutGrid}},
		{Value: "set:identities", Label: n.T("settings.identities"), Icons: fluidui.IconSlots{Leading: lucide.KeyRound}},
		{Value: "set:proxies", Label: n.T("settings.proxies"), Icons: fluidui.IconSlots{Leading: lucide.Globe}},
	}

	netChildren := []fluidui.SelectOption{
		{Value: "action:netscan", Label: n.T("netscan.title"), Icons: fluidui.IconSlots{Leading: lucide.Radar}},
		{Value: "action:localsrv", Label: n.T("localsrv.title"), Icons: fluidui.IconSlots{Leading: lucide.Server}},
		{Value: "action:packetcap", Label: n.T("packetcap.title"), Icons: fluidui.IconSlots{Leading: lucide.Activity}},
		{Value: "action:firewall", Label: n.T("firewall.title"), Icons: fluidui.IconSlots{Leading: lucide.Shield}},
		{Value: "set:tunnels", Label: n.T("settings.tunnels"), Icons: fluidui.IconSlots{Leading: lucide.ArrowLeftRight}},
	}

	aiChildren := []fluidui.SelectOption{
		{Value: "set:ai", Label: n.T("settings.modelList"), Icons: fluidui.IconSlots{Leading: lucide.Bot}},
		{Value: "set:skills", Label: n.T("settings.skills"), Icons: fluidui.IconSlots{Leading: lucide.Sparkles}},
		{Value: "set:mcp", Label: n.T("settings.mcpSection"), Icons: fluidui.IconSlots{Leading: lucide.Plug}},
	}

	menuOpts := []fluidui.SelectOption{
		{Value: "action:compat", Label: "Vue · " + n.T("startTab.defaultName"), Icons: fluidui.IconSlots{Leading: lucide.LayoutGrid}},
		{Value: "menu:theme", Label: n.T("settings.theme"), Icons: fluidui.IconSlots{Leading: lucide.Palette}, Children: themeChildren},
		{Value: "menu:tterm", Label: n.T("settings.terminalTheme"), Icons: fluidui.IconSlots{Leading: lucide.Terminal}, Children: termThemeChildren},
		{Value: "menu:lang", Label: n.T("settings.language"), Icons: fluidui.IconSlots{Leading: lucide.Languages}, Children: langChildren},
		{Value: "menu:conn", Label: n.T("header.connections"), Icons: fluidui.IconSlots{Leading: lucide.Plug}, Children: connChildren},
		{Value: "menu:net", Label: n.T("menu.networkToolbox"), Icons: fluidui.IconSlots{Leading: lucide.Network}, Children: netChildren},
		{Value: "action:tools", Label: n.T("tools.title"), Icons: fluidui.IconSlots{Leading: lucide.Wrench}},
		{Value: "menu:ai", Label: n.T("header.ai"), Icons: fluidui.IconSlots{Leading: lucide.Sparkles}, Children: aiChildren},
		{Value: "set:general", Label: n.T("settings.title"), Icons: fluidui.IconSlots{Leading: lucide.Settings}, Shortcut: "⌘,"},
		{Value: "set:sync", Label: n.T("settings.sync"), Icons: fluidui.IconSlots{Leading: lucide.Cloud}},
		{Value: "action:about", Label: n.T("settings.about"), Icons: fluidui.IconSlots{Leading: lucide.Info}},
	}

	return fluidui.NewDropdownMenu("☰", fluidui.DropdownMenuProps{
		Variant: fluidui.Ghost,
		Options: menuOpts,
		OnAction: func(val string) {
			n.handleHeaderMenuAction(val)
		},
	}).ID("header-main-menu").Width(fluidui.Px(30)).Height(fluidui.Px(28)).NoShrink()
}

func (n *NativeUI) handleHeaderMenuAction(val string) {
	switch {
	case val == "action:compat":
		n.openCompanion("", nil)
	case val == "action:new-conn":
		n.showConnectionFormDialog(nil, "")
	case val == "action:new-ws":
		n.openWorkspaceTab(nil)
	case val == "action:tools":
		n.openToolsTab()
	case val == "action:netscan":
		n.showNetscanDialog()
	case val == "action:packetcap":
		n.showPacketCapDialog()
	case val == "action:firewall":
		n.showFirewallDialog()
	case val == "action:localsrv":
		n.showLocalServicesDialog()
	case val == "action:about":
		n.showAboutDialog()
	case len(val) > 4 && val[:4] == "set:":
		n.openSettingsSection(val[4:])
	case len(val) > 6 && val[:6] == "theme:":
		n.settings.Theme = val[6:]
		n.saveAndApplySettings()
	case len(val) > 7 && val[:7] == "accent:":
		n.settings.ThemeColorPreset = val[7:]
		n.saveAndApplySettings()
	case len(val) > 6 && val[:6] == "tterm:":
		n.settings.Terminal.Theme = val[6:]
		n.saveAndApplySettings()
	case len(val) > 5 && val[:5] == "lang:":
		n.settings.Language = val[5:]
		n.i18n.SetLanguage(n.settings.Language)
		n.saveAndApplySettings()
	}
}

func (n *NativeUI) saveAndApplySettings() {
	s := n.settings
	go func() {
		if err := n.app.SaveSettings(s); err != nil {
			n.toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
		}
	}()
	n.applyThemeFromSettings()
	n.renderHeader()
	n.renderSidebar()
	n.renderActiveTab()
	n.renderBottomDock()
	n.renderRightDock()
}
