//go:build fluidui && !server && !android

package main

import (
	"fmt"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
)

// uiTerminalTab manages a single native GPU-rendered FluidUI terminal session.
type uiTerminalTab struct {
	nui       *NativeUI
	tab       *uiTab
	term      *fluidui.Terminal
	writeDone chan struct{}
	mounted   bool
	mountID   uint64
	sessionID string
	cols      int
	rows      int

	mu             sync.Mutex
	replayBuf      terminalReplay
	plainHistory   []string // rolling plain-text lines for instant in-terminal search
	cwd            string
	status         session.SessionStatus
	errMsg         string
	searchOpen     bool
	searchQuery    string
	loggingEnabled bool
	logPath        string

	cwdProp       *fluidui.Property[string]
	statusProp    *fluidui.Property[string]
	searchResProp *fluidui.Property[string]
}

func newUITerminalTab(nui *NativeUI, tab *uiTab) *uiTerminalTab {
	return &uiTerminalTab{
		nui:           nui,
		tab:           tab,
		cols:          120,
		rows:          36,
		status:        session.StatusConnecting,
		cwdProp:       fluidui.NewProperty(""),
		statusProp:    fluidui.NewProperty(nui.T("companion.connecting")),
		searchResProp: fluidui.NewProperty(""),
	}
}

func (tc *uiTerminalTab) connect() {
	if tc.tab.Conn == nil {
		return
	}
	cfg := *tc.tab.Conn
	cfg.InitialCols = tc.cols
	cfg.InitialRows = tc.rows

	sessType := cfg.Type
	if sessType == "" {
		sessType = "local"
	}

	tc.tab.generation++
	gen := tc.tab.generation
	go func() {
		info, err := tc.nui.app.CreateSession(sessType, cfg)
		tc.nui.post(func() {
			if tc.tab.closed || gen != tc.tab.generation {
				if err == nil {
					go tc.nui.app.CloseSession(info.ID)
				}
				return
			}
			if err != nil {
				tc.updateStatus(session.StatusError, err.Error())
				tc.writeOutput([]byte(err.Error() + "\r\n"))
				return
			}
			tc.sessionID, tc.tab.SessionID = info.ID, info.ID
			tc.nui.sessionToTab[info.ID] = tc.tab
			tc.nui.terminalBySess[info.ID] = tc
			tc.nui.terminalIDs.Store(info.ID, &terminalBatch{})
			tc.nui.app.RegisterSessionForPanel(info.ID, tc.tab.ID)
			tc.nui.renderHeader()
			cfg.InitialCols, cfg.InitialRows = tc.cols, tc.rows
			if err := tc.nui.app.SessionStart(info.ID, cfg); err != nil {
				tc.updateStatus(session.StatusError, err.Error())
				tc.writeOutput([]byte(err.Error() + "\r\n"))
			}
		})
	}()
}

func (tc *uiTerminalTab) reconnect() {
	if tc.sessionID != "" {
		old := tc.sessionID
		tc.nui.app.UnregisterSession(old)
		delete(tc.nui.sessionToTab, old)
		delete(tc.nui.terminalBySess, old)
		tc.nui.terminalIDs.Delete(old)
		go func() { _ = tc.nui.app.CloseSession(old) }()
		tc.sessionID = ""
		tc.tab.SessionID = ""
	}
	tc.updateStatus(session.StatusConnecting, "")
	if tc.term != nil {
		_ = tc.term.Clear()
	}
	tc.replayBuf = terminalReplay{}
	tc.plainHistory = nil
	tc.connect()
}

func (tc *uiTerminalTab) writeOutput(data []byte) {
	if len(data) == 0 {
		return
	}
	// Record plain lines for terminal search (keep last 2000 lines)
	tc.mu.Lock()
	tc.replayBuf.push(data)
	for _, line := range strings.Split(string(data), "\n") {
		clean := strings.TrimRight(line, "\r")
		if clean != "" {
			tc.plainHistory = append(tc.plainHistory, clean)
		}
	}
	if len(tc.plainHistory) > 2000 {
		tc.plainHistory = tc.plainHistory[len(tc.plainHistory)-2000:]
	}
	if tc.term == nil || !tc.mounted {
		tc.mu.Unlock()
		return
	}
	tc.mu.Unlock()
	_, _ = tc.term.Write(data)
}

func (tc *uiTerminalTab) runSearch(q string) {
	tc.searchQuery = q
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		tc.searchResProp.Set("")
		return
	}
	tc.mu.Lock()
	lines := append([]string(nil), tc.plainHistory...)
	tc.mu.Unlock()
	matches := 0
	for _, l := range lines {
		if strings.Contains(strings.ToLower(l), q) {
			matches++
		}
	}
	tc.searchResProp.Set(fmt.Sprintf("%d matches", matches))
}

func (tc *uiTerminalTab) toggleLogging() {
	if tc.loggingEnabled {
		go func() {
			_ = tc.nui.app.DisableSessionOutputLog(tc.tab.ID)
			tc.nui.post(func() { tc.loggingEnabled = false; tc.logPath = "" })
			tc.nui.toast("Session Log", "Stopped", fluidui.Default)
			tc.nui.post(func() {
				if tc.nui.activeTabID == tc.tab.ID {
					tc.nui.renderActiveTab()
				}
			})
		}()
		return
	}
	go func() {
		p, err := tc.nui.app.EnableSessionOutputLog(tc.tab.ID, "")
		if err != nil {
			tc.nui.toast(tc.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
			return
		}
		tc.nui.post(func() {
			if tc.tab.closed {
				go tc.nui.app.DisableSessionOutputLog(tc.tab.ID)
				return
			}
			tc.loggingEnabled = true
			tc.logPath = p
		})
		tc.nui.toast("Session Log", p, fluidui.Default)
		tc.nui.post(func() {
			if tc.nui.activeTabID == tc.tab.ID {
				tc.nui.renderActiveTab()
			}
		})
	}()
}

func (tc *uiTerminalTab) showMultilinePasteDialog() {
	text := ""
	if tc.nui.w3app != nil {
		text, _ = tc.nui.w3app.Clipboard.Text()
	}
	pasteProp := fluidui.NewProperty(text)
	body := fluidui.FlexColumn(
		fluidui.Text("Review or edit text before sending to terminal:").FontSize(12).Color(tc.nui.palette.TextMuted),
		fluidui.Textarea().ID("term-paste-area").BindValue(pasteProp).Height(fluidui.Px(180)).Fill(),
	).Gap(8).Fill()
	footer := fluidui.FlexRow(
		fluidui.NewButton(tc.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: tc.nui.closeModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(tc.nui.T("common.confirm"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: func() {
				txt := pasteProp.Get()
				tc.nui.closeModal()
				if txt != "" {
					if tc.term != nil {
						_ = tc.term.SendPaste(txt)
					} else {
						tc.sendCommand(txt)
					}
				}
			},
		}),
	).Gap(8).Fill()
	tc.nui.showModal("dlg-term-paste", tc.nui.T("common.paste"), "", 480, body, footer)
}

func (tc *uiTerminalTab) updateStatus(status session.SessionStatus, errMsg string) {
	tc.status = status
	tc.errMsg = errMsg
	label := string(status)
	switch status {
	case session.StatusConnected:
		label = tc.nui.T("sidebar.connect")
	case session.StatusConnecting:
		label = tc.nui.T("companion.connecting")
	case session.StatusDisconnected:
		label = tc.nui.T("vnc.disconnected")
	case session.StatusError:
		if errMsg != "" {
			label = tc.nui.T("sftp.error") + ": " + errMsg
		} else {
			label = tc.nui.T("sftp.error")
		}
	}
	tc.statusProp.Set(label)
}

func (tc *uiTerminalTab) updateCWD(cwd string) {
	tc.cwd = cwd
	tc.cwdProp.Set(cwd)
}

func (tc *uiTerminalTab) sendCommand(cmd string) {
	if tc.sessionID == "" || cmd == "" {
		return
	}
	sid := tc.sessionID
	prev := tc.writeDone
	done := make(chan struct{})
	tc.writeDone = done
	go func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		_ = tc.nui.app.SessionWrite(sid, cmd)
	}()
}

func (tc *uiTerminalTab) build() fluidui.Element {
	p := tc.nui.palette
	fontSize := float64(tc.nui.settings.Terminal.FontSize)
	if fontSize < 10 {
		fontSize = 14
	}
	scrollback := tc.nui.settings.Terminal.MaxHistoryLines
	if scrollback <= 0 {
		scrollback = 5000
	}
	termTheme := resolveTerminalTheme(tc.nui.settings.Terminal.Theme, p)

	logColor := p.TextMuted
	if tc.loggingEnabled {
		logColor = p.Error
	}

	var toolbarItems []fluidui.Element
	toolbarItems = append(toolbarItems,
		fluidui.Text("").BindText(tc.statusProp).FontSize(12).Color(p.TextMuted),
		fluidui.Text("").BindText(tc.cwdProp).FontSize(12).Color(p.Accent).Grow(1),
		iconBtn("term-search-btn-"+tc.tab.ID, lucide.Search, 15, 26, p.TextSecondary, func() {
			tc.searchOpen = !tc.searchOpen
			if tc.nui.activeTabID == tc.tab.ID {
				tc.nui.renderActiveTab()
			}
		}),
		iconBtn("term-reconnect-"+tc.tab.ID, lucide.RefreshCw, 15, 26, p.TextSecondary, tc.reconnect),
		iconBtn("term-clear-"+tc.tab.ID, lucide.Trash, 15, 26, p.TextSecondary, func() {
			if tc.term != nil {
				_ = tc.term.Clear()
			}
		}),
		iconBtn("term-copy-"+tc.tab.ID, lucide.Copy, 15, 26, p.TextSecondary, func() {
			if tc.term != nil {
				tc.term.CopySelection()
			}
		}),
		iconBtn("term-paste-"+tc.tab.ID, lucide.ClipboardPaste, 15, 26, p.TextSecondary, tc.showMultilinePasteDialog),
		iconBtn("term-log-"+tc.tab.ID, lucide.FileText, 15, 26, logColor, tc.toggleLogging),
	)

	// Quick SFTP / Monitor / Duplicate buttons for SSH tabs
	if tc.tab.Conn != nil && tc.tab.Conn.Type == "ssh" {
		toolbarItems = append(toolbarItems,
			fluidui.NewButton("SFTP", fluidui.ButtonProps{
				Variant: fluidui.Ghost,
				Icons:   fluidui.IconSlots{Leading: lucide.FolderOpen, Options: fluidui.IconOptions{Color: p.CatFileTransfer}},
				OnClick: func() {
					cfg := *tc.tab.Conn
					cfg.Type = "sftp"
					tc.nui.openConnection(cfg)
				},
			}).ID("term-open-sftp-"+tc.tab.ID).Height(fluidui.Px(24)),
			fluidui.NewButton(tc.nui.T("header.monitor"), fluidui.ButtonProps{
				Variant: fluidui.Ghost,
				Icons:   fluidui.IconSlots{Leading: lucide.Activity, Options: fluidui.IconOptions{Color: p.Info}},
				OnClick: func() {
					cfg := *tc.tab.Conn
					cfg.Type = "monitor"
					tc.nui.openConnection(cfg)
				},
			}).ID("term-open-mon-"+tc.tab.ID).Height(fluidui.Px(24)),
		)
	}

	toolbar := fluidui.FlexRow(toolbarItems...).
		ID("term-toolbar-"+tc.tab.ID).
		Gap(4).
		Padding(3, 8, 3, 10).
		Align(fluidui.AlignCenter).
		Height(fluidui.Px(30)).
		Background(fluidui.Solid(p.BgElevated)).
		Border(1, fluidui.Solid(p.BorderHairline)).
		NoShrink()

	tc.mounted = false
	tc.mountID++
	mountID := tc.mountID
	termEl := fluidui.NewTerminal(fluidui.TerminalOptions{
		Columns:    tc.cols,
		Rows:       tc.rows,
		Scrollback: scrollback,
		FontSize:   fontSize,
		Theme:      &termTheme,
		OnInput: func(data string) {
			if tc.sessionID != "" {
				tc.sendCommand(data)
			}
		},
		OnResponse: func(resp string) {
			if !tc.mounted {
				return
			}
			if tc.sessionID != "" {
				tc.sendCommand(resp)
			}
		},
		OnResize: func(cols, rows int) {
			if cols <= 0 || rows <= 0 {
				return
			}
			tc.cols = cols
			tc.rows = rows
			if tc.sessionID != "" {
				go tc.nui.app.SessionResize(tc.sessionID, cols, rows)
			}
		},
		OnTitle: func(title string) {
			if title != "" {
				tc.tab.Title = title
				tc.nui.renderHeader()
			}
		},
	}).ID("term-widget-" + tc.tab.ID).Grow(1).Fill().Into(&tc.term)

	// Right-click context menu on the terminal (Copy, Paste, Search, Clear, Reconnect, Log, SFTP, Monitor)
	ctxOpts := []fluidui.SelectOption{
		{Value: "copy", Label: tc.nui.T("common.copy"), Icons: fluidui.IconSlots{Leading: lucide.Copy}},
		{Value: "paste", Label: tc.nui.T("common.paste"), Icons: fluidui.IconSlots{Leading: lucide.ClipboardPaste}},
		{Value: "search", Label: tc.nui.T("sidebar.searchPlaceholder"), Icons: fluidui.IconSlots{Leading: lucide.Search}},
		{Value: "clear", Label: tc.nui.T("terminal.clearScrollback"), Icons: fluidui.IconSlots{Leading: lucide.Trash}},
		{Value: "reconnect", Label: tc.nui.T("tab.reconnect"), Icons: fluidui.IconSlots{Leading: lucide.RefreshCw}},
		{Value: "log", Label: tc.nui.T("settings.sessionLogSection"), Icons: fluidui.IconSlots{Leading: lucide.FileText}, Checked: tc.loggingEnabled},
		{Value: "newtab", Label: tc.nui.T("startTab.defaultName"), Icons: fluidui.IconSlots{Leading: lucide.Plus}},
	}
	if tc.tab.Conn != nil && tc.tab.Conn.Type == "ssh" {
		ctxOpts = append(ctxOpts,
			fluidui.SelectOption{Value: "sftp", Label: tc.nui.T("sidebar.connectSftp"), Icons: fluidui.IconSlots{Leading: lucide.FolderOpen}},
			fluidui.SelectOption{Value: "monitor", Label: tc.nui.T("header.monitor"), Icons: fluidui.IconSlots{Leading: lucide.Activity}},
		)
	}
	termWithMenu := fluidui.NewContextMenu(fluidui.ContextMenuProps{
		Options: ctxOpts,
		OnAction: func(val string) {
			switch val {
			case "copy":
				if tc.term != nil {
					tc.term.CopySelection()
				}
			case "paste":
				tc.showMultilinePasteDialog()
			case "search":
				tc.searchOpen = !tc.searchOpen
				if tc.nui.activeTabID == tc.tab.ID {
					tc.nui.renderActiveTab()
				}
			case "clear":
				if tc.term != nil {
					_ = tc.term.Clear()
				}
				tc.mu.Lock()
				tc.replayBuf = terminalReplay{}
				tc.plainHistory = nil
				tc.mu.Unlock()
			case "reconnect":
				tc.reconnect()
			case "log":
				tc.toggleLogging()
			case "newtab":
				tc.nui.openStartTab()
			case "sftp":
				if tc.tab.Conn != nil {
					cfg := *tc.tab.Conn
					cfg.Type = "sftp"
					tc.nui.openConnection(cfg)
				}
			case "monitor":
				if tc.tab.Conn != nil {
					cfg := *tc.tab.Conn
					cfg.Type = "monitor"
					tc.nui.openConnection(cfg)
				}
			}
		},
	}, termEl).ID("term-ctx-" + tc.tab.ID).Grow(1).Fill()

	// Into binds only when AddChildTree mounts the widget. Replay after mount
	// and suppress terminal replies to old control sequences during replay.
	tc.nui.post(func() {
		if tc.tab.closed || tc.mountID != mountID || tc.term == nil {
			return
		}
		root, ok := tc.nui.ui.Lookup("term-widget-" + tc.tab.ID)
		if !ok || root != tc.term.Root() {
			return
		}
		if prefix := tc.replayBuf.bytes(); len(prefix) > 0 {
			_, _ = tc.term.Write(prefix)
		}
		tc.mounted = true
		_ = tc.nui.ui.Focus(root.ID)
	})
	children := []fluidui.Element{toolbar}
	if tc.searchOpen {
		searchBar := fluidui.FlexRow(
			fluidui.NewInput(fluidui.InputProps{
				Value:       tc.searchQuery,
				Placeholder: tc.nui.T("sidebar.searchPlaceholder"),
				OnChange:    tc.runSearch,
			}).ID("term-search-input-"+tc.tab.ID).Width(fluidui.Px(240)).Height(fluidui.Px(26)),
			fluidui.Text("").BindText(tc.searchResProp).FontSize(11).Color(p.TextMuted).Grow(1),
			iconBtn("term-search-close-"+tc.tab.ID, lucide.X, 14, 24, p.TextMuted, func() {
				tc.searchOpen = false
				if tc.nui.activeTabID == tc.tab.ID {
					tc.nui.renderActiveTab()
				}
			}),
		).Gap(8).Padding(4, 10, 4, 10).Align(fluidui.AlignCenter).Height(fluidui.Px(32)).Background(fluidui.Solid(p.BgSurface)).NoShrink()
		children = append(children, searchBar)
	}
	children = append(children, termWithMenu)

	return fluidui.FlexColumn(children...).
		ID("term-tab-root-" + tc.tab.ID).
		Grow(1).Fill().
		Background(fluidui.Solid(termTheme.Background))
}

func (n *NativeUI) buildWorkspaceTab(tab *uiTab) fluidui.Element {
	p := n.palette
	broadcastProp := fluidui.NewProperty("")

	wsBar := fluidui.FlexRow(
		fluidui.NewButton("+ Pane", fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			Icons:   fluidui.IconSlots{Leading: lucide.Plus, Options: fluidui.IconOptions{}},
			OnClick: func() {
				cfg := session.ConnectionConfig{ID: "local-ws-" + uuid.NewString()[:6], Name: fmt.Sprintf("Pane %d", len(tab.wsPanes)+1), Type: "local"}
				sub := &uiTab{ID: "pane-" + uuid.NewString()[:8], Type: tabTypeTerminal, Title: cfg.Name, Conn: &cfg}
				pane := newUITerminalTab(n, sub)
				tab.wsPanes = append(tab.wsPanes, pane)
				n.renderActiveTab()
				pane.connect()
			},
		}).ID("ws-add-pane-"+tab.ID).Height(fluidui.Px(26)),
		fluidui.NewInput(fluidui.InputProps{
			Placeholder: "Broadcast command to all panes (Enter to send)...",
			OnCommit: func(v string) {
				if v == "" {
					return
				}
				for _, pane := range tab.wsPanes {
					pane.sendCommand(v + "\n")
				}
				broadcastProp.Set("")
			},
		}).ID("ws-broadcast-"+tab.ID).BindValue(broadcastProp).Grow(1).Height(fluidui.Px(26)),
	).Gap(8).Padding(4, 10, 4, 10).Align(fluidui.AlignCenter).Height(fluidui.Px(34)).Background(fluidui.Solid(p.BgTitlebar)).NoShrink()

	var body fluidui.Element
	if len(tab.wsPanes) == 0 {
		body = fluidui.FlexColumn(
			fluidui.Text(n.T("sidebar.noConnections")).Muted(),
		).Padding(24).Grow(1)
	} else if len(tab.wsPanes) == 1 {
		body = tab.wsPanes[0].build()
	} else {
		var panes []fluidui.Element
		for _, pane := range tab.wsPanes {
			panes = append(panes, pane.build())
		}
		body = fluidui.NewResizable(fluidui.ResizableProps{
			Options: fluidui.ResizableOptions{WithHandle: true},
		}, panes...).ID("workspace-split-" + tab.ID).Grow(1).Fill()
	}
	return fluidui.FlexColumn(wsBar, body).ID("ws-root-" + tab.ID).Grow(1).Fill()
}

// terminalReplay retains the newest bytes without copying the entire screen per read.
const replayCapacity = 128 << 10

type terminalReplay struct {
	buf  []byte
	next int
}

func (r *terminalReplay) push(data []byte) {
	if len(data) >= replayCapacity {
		data = data[len(data)-replayCapacity:]
		r.next = 0
		r.buf = r.buf[:0]
	}
	if len(r.buf) < replayCapacity {
		n := min(replayCapacity-len(r.buf), len(data))
		r.buf = append(r.buf, data[:n]...)
		data = data[n:]
	}
	if len(data) > 0 {
		n := copy(r.buf[r.next:], data)
		copy(r.buf, data[n:])
		r.next = (r.next + len(data)) % replayCapacity
	}
}
func (r *terminalReplay) bytes() []byte {
	out := make([]byte, 0, len(r.buf))
	out = append(out, r.buf[r.next:]...)
	return append(out, r.buf[:r.next]...)
}

func (tc *uiTerminalTab) detach() {
	if tc.sessionID != "" {
		tc.nui.app.UnregisterSession(tc.sessionID)
	}
	go tc.nui.app.DisableSessionOutputLog(tc.tab.ID)
}

// Queue one UI callback per burst instead of one callback per PTY read.
type terminalBatch struct {
	mu   sync.Mutex
	data []byte
}

func (b *terminalBatch) enqueue(n *NativeUI, id, chunk string) {
	if chunk == "" {
		return
	}
	b.mu.Lock()
	pending := len(b.data) > 0
	b.data = append(b.data, chunk...)
	b.mu.Unlock()
	if pending {
		return
	}
	n.post(func() {
		b.mu.Lock()
		data := b.data
		b.data = nil
		b.mu.Unlock()
		if tc := n.terminalBySess[id]; tc != nil && !tc.tab.closed {
			tc.writeOutput(data)
		}
	})
}
