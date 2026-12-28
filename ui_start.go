//go:build fluidui && !server && !android

package main

import (
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
)

func (n *NativeUI) buildStartPage(tab *uiTab) fluidui.Element {
	p := n.palette

	n.mu.RLock()
	conns := append([]session.ConnectionConfig(nil), n.connections...)
	groups := append([]session.ConnectionGroup(nil), n.groups...)
	favs := make(map[string]bool, len(n.favorites))
	for k, v := range n.favorites {
		favs[k] = v
	}
	recents := append([]string(nil), n.recents...)
	shells := append([]string(nil), n.shells...)
	n.mu.RUnlock()

	connByID := make(map[string]session.ConnectionConfig, len(conns))
	for _, c := range conns {
		connByID[c.ID] = c
	}

	var sections []fluidui.Element

	// 1. Brand header — centered blue "uniTerm" wordmark matching original 1:1
	if strings.TrimSpace(n.startSearch) == "" && tab.StartGroupID == "" {
		sections = append(sections,
			fluidui.FlexRow(
				fluidui.Text("uniTerm").FontSize(38).Weight(600).Color(p.Accent),
			).Justify(fluidui.JustifyCenter).Padding(56, 0, 28, 0).NoShrink(),
		)
	}

	// 2. Search + Filter bar (left-aligned with cards container)
	filterOpts := []fluidui.SelectOption{
		{Value: "all", Label: n.T("sidebar.filterAll")},
		{Value: "ssh", Label: "SSH"},
		{Value: "sftp", Label: "SFTP"},
		{Value: "database", Label: n.T("db.database")},
		{Value: "redis", Label: "Redis"},
		{Value: "rdp", Label: "RDP"},
		{Value: "vnc", Label: "VNC"},
		{Value: "web", Label: "Web"},
		{Value: "docker", Label: "Docker"},
		{Value: "k8s", Label: "Kubernetes"},
	}

	searchRow := fluidui.FlexRow(
		fluidui.NewSelect(fluidui.SelectProps{
			Value:   n.startTypeFilter,
			Options: filterOpts,
			OnChange: func(v string) {
				n.startTypeFilter = v
				n.renderActiveTab()
			},
		}).ID("start-type-filter").Width(fluidui.Px(104)).Height(fluidui.Px(38)).NoShrink(),
		fluidui.NewInput(fluidui.InputProps{
			Value:       n.startSearch,
			Placeholder: n.T("sidebar.searchPlaceholder"),
			OnChange: func(v string) {
				n.startSearch = v
				n.renderActiveTab()
			},
		}).ID("start-search-input").Grow(1).Height(fluidui.Px(38)),
	).Gap(10).Align(fluidui.AlignCenter).NoShrink()
	sections = append(sections, searchRow)

	// 3. Action buttons row — LEFT-aligned matching original uniTerm 1:1
	var shellOpts []fluidui.SelectOption
	for _, sh := range shells {
		shellOpts = append(shellOpts, fluidui.SelectOption{
			Value: sh,
			Label: shortShellName(sh),
			Icons: fluidui.IconSlots{Leading: lucide.SquareTerminal},
		})
	}

	actionChildren := []fluidui.Element{
		fluidui.NewButton(n.T("header.newConnection"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			Icons:   fluidui.IconSlots{Leading: lucide.Plus, Options: fluidui.IconOptions{}},
			OnClick: func() { n.showConnectionFormDialog(nil, tab.StartGroupID) },
		}).ID("start-btn-new-conn").Height(fluidui.Px(36)),
		fluidui.NewButton(n.T("workspace.newWorkspace"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			Icons:   fluidui.IconSlots{Leading: lucide.LayoutGrid, Options: fluidui.IconOptions{}},
			OnClick: func() { n.openWorkspaceTab(nil) },
		}).ID("start-btn-new-ws").Height(fluidui.Px(36)),
		fluidui.NewButton(n.T("conn.startLocalTerminal"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			Icons:   fluidui.IconSlots{Leading: lucide.SquareTerminal, Options: fluidui.IconOptions{}},
			OnClick: func() { n.openLocalTerminal("") },
		}).ID("start-btn-local-term").Height(fluidui.Px(36)),
	}
	if len(shellOpts) > 0 {
		actionChildren = append(actionChildren,
			fluidui.NewDropdownMenu("▾", fluidui.DropdownMenuProps{
				Variant: fluidui.Secondary,
				Options: shellOpts,
				OnAction: func(sh string) {
					n.openLocalTerminal(sh)
				},
			}).ID("start-btn-shell-menu").Height(fluidui.Px(36)),
		)
	}

	sections = append(sections,
		fluidui.FlexRow(actionChildren...).Gap(8).Align(fluidui.AlignCenter).NoShrink(),
	)

	query := strings.ToLower(strings.TrimSpace(n.startSearch))
	matches := func(c session.ConnectionConfig) bool {
		if n.startTypeFilter != "" && n.startTypeFilter != "all" && c.Type != n.startTypeFilter {
			return false
		}
		if query == "" {
			return true
		}
		return strings.Contains(strings.ToLower(c.Name), query) ||
			strings.Contains(strings.ToLower(c.Host), query) ||
			strings.Contains(strings.ToLower(c.User), query) ||
			strings.Contains(strings.ToLower(c.Type), query)
	}

	// Group drill-down view
	if tab.StartGroupID != "" {
		grpName := n.T("conn.noGroup")
		if tab.StartGroupID != "__ungrouped__" {
			for _, g := range groups {
				if g.ID == tab.StartGroupID {
					grpName = g.Name
					break
				}
			}
		}
		sections = append(sections,
			fluidui.FlexRow(
				fluidui.NewButton(n.T("startTab.backToStart"), fluidui.ButtonProps{
					Variant: fluidui.Ghost,
					Icons:   fluidui.IconSlots{Leading: lucide.ArrowLeft, Options: fluidui.IconOptions{}},
					OnClick: func() {
						tab.StartGroupID = ""
						n.renderActiveTab()
					},
				}).ID("start-back-home").Height(fluidui.Px(26)),
				fluidui.Text("/").Color(p.TextDisabled),
				fluidui.Text(grpName).FontSize(13).Weight(600).Color(p.TextPrimary),
			).Gap(6).Align(fluidui.AlignCenter).NoShrink(),
		)

		var grpConns []session.ConnectionConfig
		for _, c := range conns {
			gid := connGroupID(c)
			if (tab.StartGroupID == "__ungrouped__" && gid == "") || gid == tab.StartGroupID {
				if matches(c) {
					grpConns = append(grpConns, c)
				}
			}
		}
		sections = append(sections, n.buildStartCardsGrid("grp", grpConns, favs))
	} else {
		// Home view: Favorites, Recent (up to 12), Groups (+ Ungrouped)
		var favConns []session.ConnectionConfig
		for _, c := range conns {
			if favs[c.ID] && matches(c) {
				favConns = append(favConns, c)
			}
		}
		if len(favConns) > 0 {
			sections = append(sections,
				fluidui.Text(n.T("startTab.favorites")).FontSize(12).Color(p.TextMuted).Padding(6, 0, 0, 0).NoShrink(),
				n.buildStartCardsGrid("fav", favConns, favs),
			)
		}

		var recentConns []session.ConnectionConfig
		for _, id := range recents {
			if c, ok := connByID[id]; ok && matches(c) {
				recentConns = append(recentConns, c)
				if len(recentConns) >= 12 {
					break
				}
			}
		}
		if len(recentConns) > 0 {
			sections = append(sections,
				fluidui.Text(n.T("startTab.recentConnections")).FontSize(12).Color(p.TextMuted).Padding(6, 0, 0, 0).NoShrink(),
				n.buildStartCardsGrid("recent", recentConns, favs),
			)
		}

		if len(groups) > 0 && query == "" {
			sections = append(sections,
				fluidui.FlexRow(
					fluidui.Text(n.T("startTab.groups")).FontSize(12).Color(p.TextMuted),
					fluidui.NewButton("", fluidui.ButtonProps{
						Variant:  fluidui.Ghost,
						IconOnly: true,
						Icons:    fluidui.IconSlots{Leading: lucide.Plus, Options: fluidui.IconOptions{}},
						OnClick:  func() { n.showGroupDialog(nil) },
					}).ID("start-add-group").Width(fluidui.Px(20)).Height(fluidui.Px(20)),
				).Gap(4).Align(fluidui.AlignCenter).Padding(8, 0, 0, 0).NoShrink(),
				n.buildStartGroupsGrid(tab, groups, conns),
			)
		}

		if query != "" || (len(favConns) == 0 && len(recentConns) == 0) {
			var filtered []session.ConnectionConfig
			for _, c := range conns {
				if matches(c) {
					filtered = append(filtered, c)
				}
			}
			if len(filtered) > 0 {
				sections = append(sections,
					fluidui.Text(n.T("startTab.allConnections")).FontSize(12).Color(p.TextMuted).Padding(6, 0, 0, 0).NoShrink(),
					n.buildStartCardsGrid("all", filtered, favs),
				)
			}
		}
	}

	// Top-right settings gear button matching original StartTabContent
	topBar := fluidui.FlexRow(
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(n.T("settings.title"), fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.Settings, Options: fluidui.IconOptions{Color: p.TextMuted}},
			OnClick:  n.openSettingsTab,
		}).ID("start-corner-settings").Width(fluidui.Px(26)).Height(fluidui.Px(26)),
	).Padding(8, 12, 0, 12).NoShrink()

	// 4 equal columns: 4 * 276px + 3 * 14px gap = 1146px inner + 48px side padding = 1194px
	centerBox := fluidui.FlexColumn(sections...).
		ID("start-page-content").
		Gap(14).
		Padding(0, 24, 40, 24).
		Width(fluidui.Px(1194)).
		NoShrink()

	return fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(
			topBar,
			fluidui.FlexRow(centerBox).Justify(fluidui.JustifyCenter).Width(fluidui.Percent(100)).NoShrink(),
		).Width(fluidui.Percent(100)),
	).ID("start-page-scroll").Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

func (n *NativeUI) buildStartCardsGrid(prefix string, conns []session.ConnectionConfig, favs map[string]bool) fluidui.Element {
	p := n.palette
	var rows []fluidui.Element
	const cols = 4
	const cardW = 276.0
	for i := 0; i < len(conns); i += cols {
		var rowCards []fluidui.Element
		for j := i; j < i+cols && j < len(conns); j++ {
			c := conns[j]
			name := c.Name
			if len([]rune(name)) > 20 {
				name = string([]rune(name)[:19]) + "…"
			}
			sub := connectionSubtitle(c)
			if len([]rune(sub)) > 26 {
				sub = string([]rune(sub)[:25]) + "…"
			}
			card := clickable(fluidui.FlexRow(
				n.connectionIconEl(&c, "", 24),
				fluidui.FlexColumn(
					fluidui.Text(name).FontSize(14).Weight(600).Color(p.TextPrimary),
					fluidui.Text(sub).FontSize(12).Color(p.TextMuted),
				).Gap(4).Justify(fluidui.JustifyCenter).Grow(1).ClipContent(true),
			).ID("start-card-"+prefix+"-"+c.ID).
				Gap(12).
				Padding(10, 14, 10, 14).
				Width(fluidui.Px(cardW)).
				Height(fluidui.Px(68)).
				Align(fluidui.AlignCenter).
				NoShrink().
				ClipContent(true).
				Radius(8).
				Background(fluidui.Solid(p.BgElevated)).
				Border(1, fluidui.Solid(p.BorderSubtle)), func() { n.openConnection(c) })
			menu := fluidui.NewContextMenu(n.connectionMenu(c, favs[c.ID]), card).ID("start-context-" + prefix + "-" + c.ID).Width(fluidui.Px(cardW)).Height(fluidui.Px(68)).NoShrink()
			rowCards = append(rowCards, menu)
		}
		rows = append(rows, fluidui.FlexRow(rowCards...).Gap(14).Height(fluidui.Px(68)).NoShrink())
	}
	return fluidui.FlexColumn(rows...).Gap(12).NoShrink()
}

func (n *NativeUI) buildStartGroupsGrid(tab *uiTab, groups []session.ConnectionGroup, conns []session.ConnectionConfig) fluidui.Element {
	p := n.palette
	counts := make(map[string]int)
	ungroupedCount := 0
	validGroup := make(map[string]bool, len(groups))
	for _, g := range groups {
		validGroup[g.ID] = true
	}
	for _, c := range conns {
		gid := connGroupID(c)
		if gid != "" && validGroup[gid] {
			counts[gid]++
		} else {
			ungroupedCount++
		}
	}

	type groupCardItem struct {
		ID    string
		Name  string
		Count int
		Group *session.ConnectionGroup
	}
	var all []groupCardItem
	for i := range groups {
		gCopy := groups[i]
		all = append(all, groupCardItem{ID: gCopy.ID, Name: gCopy.Name, Count: counts[gCopy.ID], Group: &gCopy})
	}
	if ungroupedCount > 0 {
		all = append(all, groupCardItem{ID: "__ungrouped__", Name: n.T("conn.noGroup"), Count: ungroupedCount})
	}

	var rows []fluidui.Element
	const cols = 4
	const cardW = 276.0
	for i := 0; i < len(all); i += cols {
		var rowCards []fluidui.Element
		for j := i; j < i+cols && j < len(all); j++ {
			g := all[j]
			countText := n.T("startTab.connectionsCount", "count", fmt.Sprintf("%d", g.Count))
			card := clickable(fluidui.FlexRow(
				n.groupIconEl(g.Group, false, 22),
				fluidui.FlexColumn(
					fluidui.Text(g.Name).FontSize(14).Weight(600).Color(p.TextPrimary),
					fluidui.Text(countText).FontSize(12).Color(p.TextMuted),
				).Gap(4).Justify(fluidui.JustifyCenter).Grow(1).ClipContent(true),
			).ID("start-grp-"+g.ID).
				Gap(12).
				Padding(10, 14, 10, 14).
				Width(fluidui.Px(cardW)).
				Height(fluidui.Px(66)).
				Align(fluidui.AlignCenter).
				NoShrink().
				ClipContent(true).
				Radius(8).
				Background(fluidui.Solid(p.BgElevated)).
				Border(1, fluidui.Solid(p.BorderSubtle)), func() {
				tab.StartGroupID = g.ID
				n.renderActiveTab()
			})
			rowCards = append(rowCards, card)
		}
		rows = append(rows, fluidui.FlexRow(rowCards...).Gap(14).Height(fluidui.Px(66)).NoShrink())
	}
	return fluidui.FlexColumn(rows...).Gap(12).NoShrink()
}
