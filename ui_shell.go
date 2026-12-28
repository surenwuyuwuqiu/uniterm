//go:build fluidui && !server && !android

package main

import (
	"fmt"
	"image/color"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/wailsapp/wails/v3/pkg/fluidui/window"
	"github.com/ys-ll/uniterm/backend/log"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

// Tab types matching frontend/src/App.vue 1:1.
const (
	tabTypeStart         = "start"
	tabTypeTerminal      = "terminal"
	tabTypeWorkspace     = "workspace"
	tabTypeSFTP          = "sftp"
	tabTypeDatabase      = "database"
	tabTypeRedis         = "redis"
	tabTypeMongoDB       = "mongodb"
	tabTypeElasticsearch = "elasticsearch"
	tabTypeContainer     = "container"
	tabTypeK8s           = "k8s"
	tabTypeMonitor       = "monitor"
	tabTypeSettings      = "settings"
	tabTypeTools         = "tools"
	tabTypeRDP           = "rdp"
	tabTypeVNC           = "vnc"
	tabTypeSPICE         = "spice"
	tabTypeX11Desktop    = "x11-desktop"
	tabTypeWeb           = "web"
)

// Dock panel views matching frontend/src/components/Sidebar.vue.
const (
	panelConnections   = "connections"
	panelFiles         = "files"
	panelTunnels       = "tunnels"
	panelQuickCommands = "quickCommands"
	panelMacros        = "macros"
	panelNotes         = "notes"
	panelHistory       = "history"
	panelMonitor       = "monitor"
	panelAI            = "ai"
)

type uiTab struct {
	closed     bool
	generation uint64

	ID           string
	Type         string
	Title        string
	Conn         *session.ConnectionConfig
	SessionID    string
	Status       session.SessionStatus
	StatusErr    string
	RemoteDistro string
	CWD          string
	ProxyAddr    string
	WebProxyID   string
	WebURL       string
	// Start page group navigation
	StartGroupID string

	// Tab-specific retained controllers
	termCtrl     *uiTerminalTab
	sftpCtrl     *uiSFTPTab
	dbCtrl       *uiDBTab
	contCtrl     *uiContainerTab
	k8sCtrl      *uiK8sTab
	monCtrl      *uiMonitorTab
	toolsCtrl    *uiToolsTab
	settingsCtrl *uiSettingsTab
	webviewCtrl  *uiWebViewTab
	wsPanes      []*uiTerminalTab
}

// NativeUI owns the complete FluidUI application state and retained widget tree.
type NativeUI struct {
	app     *App
	w3app   *application.App
	view    *window.View
	ui      *fluidui.UI
	toaster *fluidui.Toaster

	i18n     *uiI18n
	palette  uiPalette
	settings store.AppSettings

	storeWrite sync.Mutex
	// Store snapshots
	mu          sync.RWMutex
	connections []session.ConnectionConfig
	groups      []session.ConnectionGroup
	favorites   map[string]bool
	recents     []string
	shells      []string

	// Tabs & Sessions
	tabs           []*uiTab
	activeTabID    string
	sessionToTab   map[string]*uiTab
	terminalBySess map[string]*uiTerminalTab

	// Layout / Docks (hydrated from local_state.json!)
	sidebarVisible     bool
	sidebarWidth       float64
	sidebarActiveView  string
	bottomPanelVisible bool
	bottomActiveView   string
	rightPanelVisible  bool
	rightPanelWidth    float64
	rightActiveView    string
	frameless          bool

	// Sidebar filter/tree state
	sidebarSearch     string
	sidebarTypeFilter string
	expandedGroups    map[string]bool
	selectedConnID    string

	// Start page state
	startSearch     string
	startTypeFilter string

	// Panel controllers
	aiCtrl *uiAIPanel

	companion        *application.WebviewWindow
	companionReady   bool
	waiting          []*application.CustomEvent
	terminalIDs      sync.Map
	unsubscribe      func()
	releaseCloseHook func()
	// Active modal dialog ID (if any)
	activeDialogID string

	// Debounce rapid double-clicks on connection rows/cards
	lastOpenConnID string
	lastOpenConnAt time.Time

	// Tracks mounted root child IDs per container slot for atomic replacement.
	slotChildren map[string][]string
}

func createMainWindow(
	w3app *application.App,
	app *App,
	savedSettings store.AppSettings,
	winW, winH, savedX, savedY int,
	startPos application.WindowStartPosition,
	startState application.WindowState,
	startHidden, systemTitleBar bool,
) *application.WebviewWindow {
	if dd, err := store.ResolveDataDir(); os.Getenv("UNITERM_UI") == "vue" || err != nil || dd.FirstRun {
		return createVueWindow(w3app, app, savedSettings, winW, winH, savedX, savedY, startPos, startState, startHidden, systemTitleBar)
	}
	// On macOS, use native titled window with MacTitleBarHiddenInset so AppKit
	// preserves native rounded corners, window shadow, and real traffic lights
	// inside our 40px full-size header; on Windows/Linux use frameless.
	frameless := !systemTitleBar
	var macOpts application.MacWindow
	if runtime.GOOS == "darwin" && !systemTitleBar {
		frameless = false
		macOpts = application.MacWindow{
			TitleBar:   application.MacTitleBarHiddenInset,
			CornerType: application.MacWindowCornerTypeRounded,
		}
	}

	nui := newNativeUI(w3app, app, savedSettings, frameless)

	// Wire in-process event delivery from App.emit() directly into FluidUI.
	nui.unsubscribe = w3app.Event.On("fluid:ready", func(e *application.CustomEvent) {
		if e.Sender == "fluid-compat" {
			nui.post(nui.companionMounted)
		}
	})

	return w3app.Window.NewFluidUIWindow(application.FluidUIWindowOptions{
		Title:            "uniTerm",
		Width:            winW,
		Height:           winH,
		X:                savedX,
		Y:                savedY,
		InitialPosition:  startPos,
		StartState:       startState,
		MinWidth:         500,
		MinHeight:        450,
		Hidden:           startHidden,
		Frameless:        frameless,
		BackgroundColour: windowBackgroundColour(savedSettings.Theme),
		EnableFileDrop:   true,
		Mac:              macOpts,
		Content:          window.Retained(nui.buildView),
	})
}

func newNativeUI(w3app *application.App, app *App, savedSettings store.AppSettings, frameless bool) *NativeUI {
	p := resolvePalette(savedSettings)
	n := &NativeUI{
		app:               app,
		w3app:             w3app,
		i18n:              newUII18n(savedSettings.Language),
		palette:           p,
		settings:          savedSettings,
		favorites:         make(map[string]bool),
		sessionToTab:      make(map[string]*uiTab),
		terminalBySess:    make(map[string]*uiTerminalTab),
		sidebarVisible:    true,
		sidebarWidth:      290,
		sidebarActiveView: panelConnections,
		bottomActiveView:  panelQuickCommands,
		rightPanelVisible: true,
		rightPanelWidth:   440,
		rightActiveView:   panelAI,
		frameless:         frameless,
		sidebarTypeFilter: "all",
		startTypeFilter:   "all",
		expandedGroups:    map[string]bool{"__favorites__": true, "__ungrouped__": true},
		slotChildren:      make(map[string][]string),
	}
	n.aiCtrl = newUIAIPanel(n)

	// Initial Start tab
	startTab := &uiTab{
		ID:    "tab-start-" + uuid.NewString()[:8],
		Type:  tabTypeStart,
		Title: n.T("startTab.defaultName"),
	}
	n.tabs = []*uiTab{startTab}
	n.activeTabID = startTab.ID
	return n
}

// clickable makes a FlexRow/FlexColumn container genuinely interactive in
// FluidUI (FlexKind is a decoration by default, so acceptsInput() is false
// unless OnPointer is set) and displays a pointer hand cursor on hover.
func clickable(el fluidui.Element, fn func()) fluidui.Element {
	if el.Widget != nil {
		cur := fluidui.CursorPointer
		el.Widget.CursorOverride = &cur
		el.Widget.OnPointer = func(ev fluidui.PointerEvent) bool {
			if ev.Phase == fluidui.PointerRelease && fn != nil {
				fn()
				return true
			}
			return ev.Phase == fluidui.PointerPress
		}
	}
	return el
}

// iconBtn renders a crisp, un-squished icon button (avoiding FluidUI Button's
// inner horizontal padding that shrinks small IconOnly buttons to tiny specks).
func iconBtn(id string, glyph lucide.Icon, iconPx, boxPx float64, col color.Color, onClick func()) fluidui.Element {
	return clickable(
		fluidui.FlexRow(
			fluidui.NewIcon(glyph, fluidui.IconOptions{Color: col}).
				Width(fluidui.Px(iconPx)).Height(fluidui.Px(iconPx)).NoShrink(),
		).ID(id).
			Width(fluidui.Px(boxPx)).Height(fluidui.Px(boxPx)).
			Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).
			Radius(5).NoShrink(),
		onClick,
	)
}

func (n *NativeUI) T(key string, kv ...any) string {
	return n.i18n.T(key, kv...)
}

func (n *NativeUI) controlRadius() float64 {
	if n.settings.UiControlRadius != nil && *n.settings.UiControlRadius > 0 {
		return float64(*n.settings.UiControlRadius)
	}
	return 6
}

func loadPlatformFonts() (uiFont, monoFont []byte) {
	switch runtime.GOOS {
	case "darwin":
		if b, err := os.ReadFile("/System/Library/Fonts/SFNS.ttf"); err == nil {
			uiFont = b
		}
		if b, err := os.ReadFile("/System/Library/Fonts/SFNSMono.ttf"); err == nil {
			monoFont = b
		}
	case "windows":
		for _, p := range []string{`C:\Windows\Fonts\segoeui.ttf`, `C:\Windows\Fonts\msyh.ttc`} {
			if b, err := os.ReadFile(p); err == nil {
				uiFont = b
				break
			}
		}
		if b, err := os.ReadFile(`C:\Windows\Fonts\consola.ttf`); err == nil {
			monoFont = b
		}
	}
	return uiFont, monoFont
}

func (n *NativeUI) buildView() (*window.View, error) {
	u := fluidui.NewUI()
	n.ui = u

	uiFont, monoFont := loadPlatformFonts()
	v := &window.View{
		UI:           u,
		Theme:        n.palette.toFluidTheme(n.controlRadius()),
		FontData:     uiFont,
		MonoFontData: monoFont,
		Close: func() {
			n.app.setUIEventSink(nil)
			if n.unsubscribe != nil {
				n.unsubscribe()
			}
			if n.companion != nil {
				if n.releaseCloseHook != nil {
					n.releaseCloseHook()
				}
				n.companion.Close()
			}
		},
	}
	if runtime.GOOS == "darwin" {
		v.FontSmoothing = fluidui.FontSmoothingMacOS
	}
	n.view = v

	// Global keyboard shortcuts
	u.OnKey = n.handleGlobalKey

	// Build root retained layout with crisp 1px hairlines between docks.
	// NOTE: Do NOT put WindowDrag() on app-header-host (only on the empty drag
	// spacer inside ui_header.go) so clicks on tabs and icon buttons are never
	// hijacked by macOS AppKit window dragging.
	root := fluidui.FlexColumn(
		// Top custom header / tab bar (46px matching uniTerm's macOS header)
		fluidui.FlexRow().ID("app-header-host").Height(fluidui.Px(46)).NoShrink(),
		// Thin 1px hairline divider
		fluidui.FlexRow().ID("app-header-sep").Height(fluidui.Px(1)).NoShrink().Background(fluidui.Solid(n.palette.BorderHairline)),
		// Main workspace row: Left Sidebar | 1px | Center Column | 1px | Right Dock
		fluidui.FlexRow(
			fluidui.FlexColumn().ID("left-dock-host").Width(fluidui.Px(n.sidebarWidth)).NoShrink(),
			fluidui.FlexColumn().ID("left-dock-sep").Width(fluidui.Px(1)).NoShrink().Background(fluidui.Solid(n.palette.BorderHairline)),
			fluidui.FlexColumn(
				fluidui.FlexColumn().ID("tab-content-host").Grow(1).Fill(),
				fluidui.FlexColumn().ID("bottom-dock-host").NoShrink(),
			).ID("center-column").Grow(1).Fill(),
			fluidui.FlexColumn().ID("right-dock-sep").Width(fluidui.Px(1)).NoShrink().Background(fluidui.Solid(n.palette.BorderHairline)),
			fluidui.FlexColumn().ID("right-dock-host").Width(fluidui.Px(n.rightPanelWidth)).NoShrink(),
		).ID("main-content-row").Grow(1).Fill(),
		// Modal overlay host
		fluidui.FlexColumn().ID("modal-host").Height(fluidui.Px(0)).NoShrink(),
	).ID("app-root").Fill().Background(fluidui.Solid(n.palette.BgBase))

	if err := u.AddTree(root); err != nil {
		return nil, err
	}

	if toaster, err := u.AddToaster(fluidui.ToasterOptions{
		ID:         "app-toaster",
		Position:   fluidui.ToastBottomRight,
		MaxVisible: 4,
	}); err == nil {
		n.toaster = toaster
	}

	// Render initial chrome
	n.renderHeader()
	n.renderSidebar()
	n.renderActiveTab()
	n.renderBottomDock()
	n.renderRightDock()

	// Asynchronously hydrate stores once App.ServiceStartup has completed
	if n.w3app != nil {
		n.app.setUIEventSink(n.routeEvent)
		go n.bootstrapStores()
	}

	return v, nil
}

// bootstrapStores waits briefly for App.ServiceStartup to initialize stores,
// then loads settings, connections, groups, favorites, recents, and shells.
func (n *NativeUI) bootstrapStores() {
	for i := 0; i < 60; i++ {
		if n.app.storesReady.Load() {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !n.credentialsReady() {
		n.post(func() { n.openCompanion("", nil) })
		return
	}
	n.post(n.hydrate)
}
func (n *NativeUI) hydrate() {
	n.reloadStoreData()
	n.applyThemeFromSettings()
	// Refresh Start tab title after locale loads
	for _, t := range n.tabs {
		if t.Type == tabTypeStart {
			t.Title = n.T("startTab.defaultName")
		}
	}
	n.renderHeader()
	n.renderSidebar()
	n.renderActiveTab()
	n.renderRightDock()
	// Notify deep-link queue that the native UI is ready
	n.app.markDeepLinkReady()
}

func (n *NativeUI) reloadStoreData() {
	if s, err := n.app.LoadSettings(); err == nil {
		n.mu.Lock()
		n.settings = s
		n.i18n.SetLanguage(s.Language)
		n.palette = resolvePalette(s)
		n.mu.Unlock()
	}
	if data, err := n.app.LoadConnections(); err == nil {
		n.mu.Lock()
		n.connections = data.Connections
		n.groups = data.Groups
		n.mu.Unlock()
	}
	favs := n.app.GetFavoriteConnections()
	m := make(map[string]bool, len(favs))
	for _, id := range favs {
		m[id] = true
	}
	recents := n.app.GetRecentConnections()
	shells := n.app.GetAvailableShells()
	if n.app.localStateStore != nil {
		if ls, err := n.app.localStateStore.Load(); err == nil {
			n.mu.Lock()
			if ls.SidebarWidth >= 200 && ls.SidebarWidth <= 500 {
				n.sidebarWidth = float64(ls.SidebarWidth)
			}
			if ls.AISidebarWidth >= 280 && ls.AISidebarWidth <= 700 {
				n.rightPanelWidth = float64(ls.AISidebarWidth)
			}
			n.mu.Unlock()
		}
	}
	n.mu.Lock()
	n.favorites = m
	n.recents = recents
	n.shells = shells
	n.mu.Unlock()
}

func (n *NativeUI) post(fn func()) {
	if n.ui == nil || fn == nil {
		return
	}
	n.ui.Post(fn)
}

func (n *NativeUI) toast(title, desc string, variant fluidui.Variant) {
	n.post(func() {
		if n.toaster == nil {
			return
		}
		_, _ = n.toaster.Add(fluidui.ToastOptions{
			Title:       title,
			Description: desc,
			Variant:     variant,
			Duration:    3500 * time.Millisecond,
		})
	})
}

func (n *NativeUI) applyThemeFromSettings() {
	n.palette = resolvePalette(n.settings)
	if n.view != nil {
		n.view.Theme = n.palette.toFluidTheme(n.controlRadius())
	}
	if w, ok := n.ui.Lookup("app-root"); ok && w.Surface != nil {
		w.Surface.Fill = fluidui.Solid(n.palette.BgBase)
	}
	if w, ok := n.ui.Lookup("app-header-sep"); ok && w.Surface != nil {
		w.Surface.Fill = fluidui.Solid(n.palette.BorderHairline)
	}
	if w, ok := n.ui.Lookup("left-dock-sep"); ok && w.Surface != nil {
		w.Surface.Fill = fluidui.Solid(n.palette.BorderHairline)
	}
	if w, ok := n.ui.Lookup("right-dock-sep"); ok && w.Surface != nil {
		w.Surface.Fill = fluidui.Solid(n.palette.BorderHairline)
	}
	// Update all live terminal themes
	termTheme := resolveTerminalTheme(n.settings.Terminal.Theme, n.palette)
	for _, tab := range n.tabs {
		if tab.termCtrl != nil && tab.termCtrl.term != nil {
			_ = tab.termCtrl.term.SetTheme(&termTheme)
		}
	}
}

// replaceChildren atomically clears all direct children of parentID and mounts new ones.
func (n *NativeUI) replaceChildren(parentID string, children ...fluidui.Element) {
	if n.ui == nil {
		return
	}
	for _, cid := range n.slotChildren[parentID] {
		_ = n.ui.RemoveTree(cid)
	}
	n.slotChildren[parentID] = nil
	if len(children) > 0 {
		if err := n.ui.AddChildTree(parentID, children...); err != nil {
			log.Writef("[fluidui] AddChildTree(%s) error: %v", parentID, err)
			return
		}
		var ids []string
		for _, ch := range children {
			if ch.Widget != nil && ch.Widget.ID != "" {
				ids = append(ids, ch.Widget.ID)
			}
		}
		n.slotChildren[parentID] = ids
	}
}

func (n *NativeUI) activeTab() *uiTab {
	for _, t := range n.tabs {
		if t.ID == n.activeTabID {
			return t
		}
	}
	if len(n.tabs) > 0 {
		return n.tabs[0]
	}
	return nil
}

func (n *NativeUI) activateTab(tabID string) {
	if n.activeTabID == tabID {
		return
	}
	n.activeTabID = tabID
	n.renderHeader()
	n.renderActiveTab()
	if n.rightPanelVisible {
		n.renderRightDock()
	}
}

func (n *NativeUI) closeTab(tabID string) {
	idx := -1
	for i, t := range n.tabs {
		if t.ID == tabID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	tab := n.tabs[idx]
	tab.closed = true
	if tab.k8sCtrl != nil && tab.k8sCtrl.connID != "" {
		go n.app.K8sDisconnect(tab.k8sCtrl.connID)
	}
	// Clean up backend sessions
	if tab.SessionID != "" {
		if tab.termCtrl != nil {
			tab.termCtrl.detach()
		}
		delete(n.sessionToTab, tab.SessionID)
		delete(n.terminalBySess, tab.SessionID)
		n.terminalIDs.Delete(tab.SessionID)
		go func(sid string) { _ = n.app.CloseSession(sid) }(tab.SessionID)
	}
	if tab.WebProxyID != "" {
		go func(pid string) { _ = n.app.WebProxyStop(pid) }(tab.WebProxyID)
	}
	for _, pane := range tab.wsPanes {
		pane.tab.closed = true
		pane.detach()
		if pane.sessionID != "" {
			delete(n.sessionToTab, pane.sessionID)
			delete(n.terminalBySess, pane.sessionID)
			n.terminalIDs.Delete(pane.sessionID)
			go func(sid string) { _ = n.app.CloseSession(sid) }(pane.sessionID)
		}
	}

	n.tabs = append(n.tabs[:idx], n.tabs[idx+1:]...)
	if len(n.tabs) == 0 {
		// Always keep a Start tab when last tab closes
		st := &uiTab{
			ID:    "tab-start-" + uuid.NewString()[:8],
			Type:  tabTypeStart,
			Title: n.T("startTab.defaultName"),
		}
		n.tabs = []*uiTab{st}
		n.activeTabID = st.ID
	} else if n.activeTabID == tabID {
		nextIdx := idx
		if nextIdx >= len(n.tabs) {
			nextIdx = len(n.tabs) - 1
		}
		n.activeTabID = n.tabs[nextIdx].ID
	}
	n.renderHeader()
	n.renderActiveTab()
	if n.rightPanelVisible {
		n.renderRightDock()
	}
}

func (n *NativeUI) openStartTab() {
	for _, t := range n.tabs {
		if t.Type == tabTypeStart {
			n.activateTab(t.ID)
			return
		}
	}
	t := &uiTab{
		ID:    "tab-start-" + uuid.NewString()[:8],
		Type:  tabTypeStart,
		Title: n.T("startTab.defaultName"),
	}
	n.tabs = append(n.tabs, t)
	n.activateTab(t.ID)
}

func (n *NativeUI) openSettingsSection(section string) {
	for _, t := range n.tabs {
		if t.Type == tabTypeSettings {
			if t.settingsCtrl != nil && section != "" {
				t.settingsCtrl.section = section
			}
			n.activateTab(t.ID)
			n.renderActiveTab()
			return
		}
	}
	ctrl := newUISettingsTab(n)
	if section != "" {
		ctrl.section = section
	}
	t := &uiTab{
		ID:           "tab-settings-" + uuid.NewString()[:8],
		Type:         tabTypeSettings,
		Title:        n.T("settings.title"),
		settingsCtrl: ctrl,
	}
	n.tabs = append(n.tabs, t)
	n.activateTab(t.ID)
}

func (n *NativeUI) openSettingsTab() {
	n.openSettingsSection("")
}

func (n *NativeUI) openToolsTab() {
	for _, t := range n.tabs {
		if t.Type == tabTypeTools {
			n.activateTab(t.ID)
			return
		}
	}
	t := &uiTab{
		ID:        "tab-tools-" + uuid.NewString()[:8],
		Type:      tabTypeTools,
		Title:     n.T("tools.title"),
		toolsCtrl: newUIToolsTab(n),
	}
	n.tabs = append(n.tabs, t)
	n.activateTab(t.ID)
}

func (n *NativeUI) openLocalTerminal(shellPath string) {
	cfg := session.ConnectionConfig{
		ID:        "local-" + uuid.NewString()[:8],
		Name:      n.T("conn.localTerminal"),
		Type:      "local",
		ShellPath: shellPath,
	}
	if shellPath != "" {
		cfg.Name = shortShellName(shellPath)
	}
	n.openConnection(cfg)
}

func (n *NativeUI) openConnection(cfg session.ConnectionConfig) {
	if n.w3app != nil && !n.credentialsReady() {
		n.openCompanion("fluid:connect", cfg)
		return
	}
	if needsCompatibilityWindow(cfg.Type) || (cfg.Type == "ssh" && cfg.IdentityId == "" && (cfg.User == "" || (cfg.AuthType == "password" && cfg.Password == ""))) {
		n.openCompanion("fluid:connect", cfg)
		return
	}
	// Guard against double-click spawning two identical sessions in <500ms
	if cfg.ID != "" && !strings.HasPrefix(cfg.ID, "local-") {
		if n.lastOpenConnID == cfg.Type+":"+cfg.ID && time.Since(n.lastOpenConnAt) < 500*time.Millisecond {
			return
		}
		n.lastOpenConnID = cfg.Type + ":" + cfg.ID
		n.lastOpenConnAt = time.Now()
		go n.app.RecordRecentConnection(cfg.ID)
	}
	title := cfg.Name
	if title == "" {
		if cfg.Host != "" {
			title = cfg.Host
		} else {
			title = strings.ToUpper(cfg.Type)
		}
	}
	cCopy := cfg

	switch cfg.Type {
	case "sftp", "ftp", "smb", "webdav", "s3", "local-file":
		t := &uiTab{
			ID:     "tab-sftp-" + uuid.NewString()[:8],
			Type:   tabTypeSFTP,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.sftpCtrl = newUISFTPTab(n, t)
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		go t.sftpCtrl.connect()

	case "database", "mysql", "postgres", "postgresql", "sqlite", "mssql", "oracle", "clickhouse":
		t := &uiTab{
			ID:     "tab-db-" + uuid.NewString()[:8],
			Type:   tabTypeDatabase,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.dbCtrl = newUIDBTab(n, t, "sql")
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		go t.dbCtrl.connect()

	case "redis", "valkey":
		t := &uiTab{
			ID:     "tab-redis-" + uuid.NewString()[:8],
			Type:   tabTypeRedis,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.dbCtrl = newUIDBTab(n, t, "redis")
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		go t.dbCtrl.connect()

	case "mongodb":
		t := &uiTab{
			ID:     "tab-mongo-" + uuid.NewString()[:8],
			Type:   tabTypeMongoDB,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.dbCtrl = newUIDBTab(n, t, "mongodb")
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		go t.dbCtrl.connect()

	case "elasticsearch", "opensearch":
		t := &uiTab{
			ID:     "tab-es-" + uuid.NewString()[:8],
			Type:   tabTypeElasticsearch,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.dbCtrl = newUIDBTab(n, t, "elasticsearch")
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		go t.dbCtrl.connect()

	case "docker", "podman", "container":
		t := &uiTab{
			ID:     "tab-cont-" + uuid.NewString()[:8],
			Type:   tabTypeContainer,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnected,
		}
		t.contCtrl = newUIContainerTab(n, t)
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		t.contCtrl.refresh()

	case "k8s", "kubernetes":
		t := &uiTab{
			ID:     "tab-k8s-" + uuid.NewString()[:8],
			Type:   tabTypeK8s,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.k8sCtrl = newUIK8sTab(n, t)
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		t.k8sCtrl.connect()

	case "monitor":
		t := &uiTab{
			ID:     "tab-mon-" + uuid.NewString()[:8],
			Type:   tabTypeMonitor,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.monCtrl = newUIMonitorTab(n, t)
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		go t.monCtrl.connect()

	case "web":
		t := &uiTab{
			ID:     "tab-wv-" + uuid.NewString()[:8],
			Type:   cfg.Type,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.webviewCtrl = newUIWebViewTab(n, t)
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		t.webviewCtrl.connect()

	default:
		// SSH, Local, WSL, Telnet, Serial, Mosh, WinRM -> Native GPU FluidUI Terminal!
		t := &uiTab{
			ID:     "tab-term-" + uuid.NewString()[:8],
			Type:   tabTypeTerminal,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.termCtrl = newUITerminalTab(n, t)
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		t.termCtrl.connect()
	}
}

func (n *NativeUI) openWorkspaceTab(configs []session.ConnectionConfig) {
	if n.w3app != nil && !n.credentialsReady() {
		n.openCompanion("", nil)
		return
	}
	t := &uiTab{
		ID:    "tab-ws-" + uuid.NewString()[:8],
		Type:  tabTypeWorkspace,
		Title: n.T("workspace.newWorkspace"),
	}
	if len(configs) == 0 {
		configs = []session.ConnectionConfig{
			{ID: "local-ws-1", Name: "Pane 1", Type: "local"},
			{ID: "local-ws-2", Name: "Pane 2", Type: "local"},
		}
	}
	for _, cfg := range configs {
		cCopy := cfg
		sub := &uiTab{
			ID:    "pane-" + uuid.NewString()[:8],
			Type:  tabTypeTerminal,
			Title: cCopy.Name,
			Conn:  &cCopy,
		}
		pane := newUITerminalTab(n, sub)
		t.wsPanes = append(t.wsPanes, pane)
	}
	n.tabs = append(n.tabs, t)
	n.activateTab(t.ID)
	for _, pane := range t.wsPanes {
		pane.connect()
	}
}

func (n *NativeUI) renderActiveTab() {
	tab := n.activeTab()
	if tab == nil {
		return
	}
	var el fluidui.Element
	switch tab.Type {
	case tabTypeStart:
		el = n.buildStartPage(tab)
	case tabTypeTerminal:
		if tab.termCtrl != nil {
			el = tab.termCtrl.build()
		}
	case tabTypeWorkspace:
		el = n.buildWorkspaceTab(tab)
	case tabTypeSFTP:
		if tab.sftpCtrl != nil {
			el = tab.sftpCtrl.build()
		}
	case tabTypeDatabase, tabTypeRedis, tabTypeMongoDB, tabTypeElasticsearch:
		if tab.dbCtrl != nil {
			el = tab.dbCtrl.build()
		}
	case tabTypeContainer:
		if tab.contCtrl != nil {
			el = tab.contCtrl.build()
		}
	case tabTypeK8s:
		if tab.k8sCtrl != nil {
			el = tab.k8sCtrl.build()
		}
	case tabTypeMonitor:
		if tab.monCtrl != nil {
			el = tab.monCtrl.build()
		}
	case tabTypeSettings:
		if tab.settingsCtrl != nil {
			el = tab.settingsCtrl.build()
		}
	case tabTypeTools:
		if tab.toolsCtrl != nil {
			el = tab.toolsCtrl.build()
		}
	case tabTypeRDP, tabTypeVNC, tabTypeSPICE, tabTypeWeb:
		if tab.webviewCtrl != nil {
			el = tab.webviewCtrl.build()
		}
	default:
		el = fluidui.FlexColumn(
			fluidui.Text(fmt.Sprintf("Unsupported tab type: %s", tab.Type)).Muted(),
		).Padding(24).Grow(1)
	}
	n.replaceChildren("tab-content-host", el)
}

func (n *NativeUI) toggleSidebar() {
	n.sidebarVisible = !n.sidebarVisible
	n.renderSidebar()
	n.renderHeader()
}

func (n *NativeUI) toggleBottomDock() {
	n.bottomPanelVisible = !n.bottomPanelVisible
	n.renderBottomDock()
	n.renderHeader()
}

func (n *NativeUI) toggleRightDock() {
	n.rightPanelVisible = !n.rightPanelVisible
	n.renderRightDock()
	n.renderHeader()
}

func (n *NativeUI) closeOtherTabs(keepID string) {
	var toClose []string
	for _, t := range n.tabs {
		if t.ID != keepID {
			toClose = append(toClose, t.ID)
		}
	}
	for _, id := range toClose {
		n.closeTab(id)
	}
}

func (n *NativeUI) duplicateTab(tabID string) {
	for _, t := range n.tabs {
		if t.ID == tabID && t.Conn != nil {
			n.openConnection(*t.Conn)
			return
		}
	}
}

func (n *NativeUI) handleGlobalKey(k fluidui.Key, mods fluidui.Modifiers) bool {
	cmdOrCtrl := mods.Control
	if runtime.GOOS == "darwin" {
		cmdOrCtrl = mods.Meta
	}
	if !cmdOrCtrl {
		return false
	}
	switch k {
	case fluidui.KeyT:
		n.openLocalTerminal("")
		return true
	case fluidui.KeyN:
		n.showConnectionFormDialog(nil, "")
		return true
	case fluidui.KeyW:
		if t := n.activeTab(); t != nil {
			n.closeTab(t.ID)
		}
		return true
	case fluidui.KeyComma:
		n.openSettingsTab()
		return true
	case fluidui.KeyB:
		n.toggleSidebar()
		return true
	case fluidui.KeyJ:
		n.toggleBottomDock()
		return true
	case fluidui.KeyI:
		n.toggleRightDock()
		return true
	case fluidui.KeyK:
		if !n.sidebarVisible {
			n.sidebarVisible = true
			n.renderSidebar()
			n.renderHeader()
		}
		_ = n.ui.Focus("sb-conn-search")
		return true
	case fluidui.Key1, fluidui.Key2, fluidui.Key3, fluidui.Key4, fluidui.Key5,
		fluidui.Key6, fluidui.Key7, fluidui.Key8, fluidui.Key9:
		if len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
			idx := int(k[0] - '1')
			if idx >= 0 && idx < len(n.tabs) {
				n.activateTab(n.tabs[idx].ID)
				return true
			}
		}
	}
	return false
}

// onAppEvent handles every event emitted by App.emit() directly in-process.
func (n *NativeUI) onAppEvent(name string, data []any) {
	switch name {
	case "session:status":
		if len(data) == 0 {
			return
		}
		m, ok := data[0].(map[string]any)
		if !ok {
			return
		}
		sid, _ := m["id"].(string)
		status, _ := m["status"].(session.SessionStatus)
		errMsg, _ := m["errorMessage"].(string)
		proxyAddr, _ := m["proxyAddr"].(string)
		remoteDistro, _ := m["remoteDistro"].(string)
		n.post(func() {
			if tab, ok := n.sessionToTab[sid]; ok {
				wasConnected := tab.Status == session.StatusConnected
				if status != "" {
					tab.Status = status
				}
				if errMsg != "" {
					tab.StatusErr = errMsg
				}
				if proxyAddr != "" {
					tab.ProxyAddr = proxyAddr
				}
				if remoteDistro != "" && tab.RemoteDistro != remoteDistro {
					tab.RemoteDistro = remoteDistro
					if tab.Conn != nil && tab.Conn.DetectedOS != remoteDistro {
						tab.Conn.DetectedOS = remoteDistro
						n.updateConnectionDetectedOS(tab.Conn.ID, remoteDistro)
					}
					n.renderSidebar()
					if active := n.activeTab(); active != nil && active.Type == tabTypeStart {
						n.renderActiveTab()
					}
				}
				n.renderHeader()
				if tab.termCtrl != nil {
					tab.termCtrl.updateStatus(status, errMsg)
				}
				if status == session.StatusConnected && !wasConnected {
					if tab.monCtrl != nil {
						tab.monCtrl.refresh()
					}
					if tab.sftpCtrl != nil {
						tab.sftpCtrl.listDir("")
					}
				} else if status == session.StatusError {
					if tab.monCtrl != nil {
						tab.monCtrl.errMsg = errMsg
						if n.activeTabID == tab.ID {
							n.renderActiveTab()
						}
					}
					if tab.sftpCtrl != nil {
						tab.sftpCtrl.loading = false
						tab.sftpCtrl.errMsg = errMsg
						if n.activeTabID == tab.ID {
							n.renderActiveTab()
						}
					}
				}
			}
		})

	case "terminal:cwd":
		if len(data) == 0 {
			return
		}
		m, ok := data[0].(map[string]any)
		if !ok {
			return
		}
		sid, _ := m["sessionId"].(string)
		cwd, _ := m["cwd"].(string)
		n.post(func() {
			if tab, ok := n.sessionToTab[sid]; ok {
				tab.CWD = cwd
				if tab.termCtrl != nil {
					tab.termCtrl.updateCWD(cwd)
				}
			}
		})

	case "webproxy:page":
		if len(data) == 0 {
			return
		}
		m, ok := data[0].(map[string]string)
		if !ok {
			return
		}
		pid := m["id"]
		title := m["title"]
		pageURL := m["url"]
		n.post(func() {
			for _, tab := range n.tabs {
				if tab.WebProxyID == pid {
					if title != "" {
						tab.Title = title
					}
					if pageURL != "" {
						tab.WebURL = pageURL
					}
					n.renderHeader()
					if tab.webviewCtrl != nil {
						tab.webviewCtrl.updateAddress(pageURL)
					}
					break
				}
			}
		})

	case "app:open-settings":
		n.post(n.openSettingsTab)

	case "app:open-about":
		n.post(n.showAboutDialog)

	case "store:connections:changed", "store:connections:delta":
		n.post(func() {
			if !n.credentialsReady() {
				return
			}
			n.reloadStoreData()
			n.renderSidebar()
			if t := n.activeTab(); t != nil && t.Type == tabTypeStart {
				n.renderActiveTab()
			}
		})
	case "ai:token":
		n.aiCtrl.handleToken(data)
	}
}

func (n *NativeUI) updateConnectionDetectedOS(connID, distro string) {
	if connID == "" || distro == "" {
		return
	}
	n.mu.Lock()
	for i := range n.connections {
		if n.connections[i].ID == connID {
			n.connections[i].DetectedOS = distro
			break
		}
	}
	n.mu.Unlock()
	go func() {
		n.storeWrite.Lock()
		defer n.storeWrite.Unlock()
		data, err := n.app.LoadConnections()
		if err != nil {
			return
		}
		changed := false
		for i := range data.Connections {
			if data.Connections[i].ID == connID && data.Connections[i].DetectedOS != distro {
				data.Connections[i].DetectedOS = distro
				changed = true
				break
			}
		}
		if changed {
			_ = n.app.SaveConnections(data)
		}
	}()
}

func connectionTypeIcon(connType string) lucide.Icon {
	switch strings.ToLower(connType) {
	case tabTypeStart:
		return lucide.SquarePlus
	case "ssh":
		return lucide.SquareTerminal
	case "telnet":
		return lucide.Terminal
	case "winrm":
		return lucide.MonitorCog
	case "mosh":
		return lucide.Zap
	case "local":
		return lucide.Laptop
	case "wsl":
		return lucide.LaptopMinimal
	case "serial":
		return lucide.Cable
	case "tcp":
		return lucide.ArrowLeftRight
	case tabTypeWorkspace:
		return lucide.LayoutDashboard
	case tabTypeSFTP:
		return lucide.Folders
	case "scp":
		return lucide.FileUp
	case "ftp":
		return lucide.FolderUp
	case "smb":
		return lucide.HardDrive
	case "s3":
		return lucide.Cloud
	case "webdav":
		return lucide.Globe
	case "local-file":
		return lucide.Folder
	case tabTypeDatabase, "mysql", "postgres", "postgresql", "sqlite", "mssql", "oracle", "clickhouse":
		return lucide.Database
	case tabTypeRedis, "valkey", tabTypeMongoDB, tabTypeElasticsearch, "opensearch":
		return lucide.DatabaseZap
	case tabTypeContainer, "docker", "podman":
		return lucide.Box
	case tabTypeK8s, "kubernetes":
		return lucide.Boxes
	case tabTypeMonitor:
		return lucide.Activity
	case tabTypeSettings:
		return lucide.Settings
	case tabTypeTools:
		return lucide.Wrench
	case tabTypeRDP:
		return lucide.Monitor
	case tabTypeVNC:
		return lucide.MonitorSmartphone
	case tabTypeSPICE:
		return lucide.MonitorCloud
	case tabTypeX11Desktop:
		return lucide.AppWindow
	case tabTypeWeb:
		return lucide.Globe
	default:
		return lucide.Server
	}
}

func tabIconForType(tabType string, conn *session.ConnectionConfig) lucide.Icon {
	t := tabType
	if conn != nil && conn.Type != "" && tabType == tabTypeTerminal {
		t = conn.Type
	}
	return connectionTypeIcon(t)
}

func shortShellName(shellPath string) string {
	s := strings.ReplaceAll(shellPath, "\\", "/")
	if idx := strings.LastIndexByte(s, '/'); idx >= 0 {
		s = s[idx+1:]
	}
	return strings.TrimSuffix(s, ".exe")
}

// Register on the UI thread before reconciling the current backend state.
// Fast file/monitor connections can finish before the create call returns.
func (n *NativeUI) attachSession(tab *uiTab, info *session.SessionInfo) bool {
	if tab.closed {
		go n.app.CloseSession(info.ID)
		return false
	}
	tab.SessionID = info.ID
	n.sessionToTab[info.ID] = tab
	state := info.Status
	if n.app.sessionManager != nil {
		if live, ok := n.app.sessionManager.Get(info.ID); ok {
			state = live.Status()
		}
	}
	if state == session.StatusConnected || state == session.StatusError {
		msg := ""
		if state == session.StatusError {
			msg = "Connection failed"
		}
		n.onAppEvent("session:status", []any{map[string]any{"id": info.ID, "status": state, "errorMessage": msg}})
	}
	return true
}
