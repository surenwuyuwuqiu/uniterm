//go:build fluidui && !server && !android

package main

import (
	"bytes"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
	"testing"
)

func TestFluidUIConnectionRightClick(t *testing.T) {
	n := newNativeUI(nil, NewApp(""), store.AppSettings{Language: "zh-CN"}, false)
	c := session.ConnectionConfig{ID: "one", Type: "ssh", Name: "server"}
	for id, e := range map[string]fluidui.Element{
		"sb-context-test-one":   n.buildConnectionRow(c, "test-", false, true),
		"start-context-all-one": n.buildStartCardsGrid("all", []session.ConnectionConfig{c}, nil),
	} {
		t.Run(id, func(t *testing.T) {
			ui := fluidui.NewUI()
			if err := ui.AddTree(fluidui.FlexColumn(e).ID("root").Fill()); err != nil {
				t.Fatal(err)
			}
			if err := ui.Layout(fluidui.Rect{W: 720, H: 620}); err != nil {
				t.Fatal(err)
			}
			w, ok := ui.Lookup(id)
			if !ok {
				t.Fatal("missing menu")
			}
			for _, i := range ui.Inspect() {
				if i.ID == id {
					if i.Bounds.W < 150 || i.Bounds.H < 40 {
						t.Fatalf("hit area %+v", i.Bounds)
					}
					ui.SecondaryPointerDown(i.Bounds.X+60, i.Bounds.Y+18)
				}
			}
			rows := 0
			for _, i := range ui.Inspect() {
				if i.Kind == fluidui.MenuRowKind && !i.Hidden && i.Text != "" {
					rows++
				}
			}
			if rows < 7 || len(n.tabs) != 1 || n.selectedConnID != "" {
				t.Fatalf("right-click: rows=%d options=%d tabs=%d", rows, len(w.Options), len(n.tabs))
			}
		})
	}
}

func TestFluidUIConnectionActions(t *testing.T) {
	n := newNativeUI(nil, NewApp(""), store.AppSettings{Language: "zh-CN"}, false)
	view, err := n.buildView()
	if err != nil {
		t.Fatal(err)
	}
	c := session.ConnectionConfig{ID: "a", Name: "demo", Type: "ssh", Password: "test-only"}
	menu := n.connectionMenu(c, false)
	for action, id := range map[string]string{"edit": "dlg-conn-form", "rename": "connection-rename", "delete": "native-confirm", "group": "dlg-group"} {
		menu.OnAction(action)
		if n.activeDialogID != id {
			t.Fatalf("%s: got %q", action, n.activeDialogID)
		}
		if _, ok := view.UI.Lookup(id); !ok {
			t.Fatalf("dialog not mounted: %s", id)
		}
		if action == "edit" {
			w, ok := view.UI.Lookup("cf-pass")
			if !ok || !w.Password {
				t.Fatal("unmasked password")
			}
			for _, w := range view.UI.Inspect() {
				if w.Text == c.Password {
					t.Fatal("password exposed in inspection")
				}
			}
		}
		n.closeModal()
	}
	c.FileTransferProto = "none"
	for _, v := range n.connectionMenu(c, false).Options {
		if v.Value == "sftp" {
			t.Fatal("disabled file transfer")
		}
	}
	c.Type = "rdp"
	for _, v := range n.connectionMenu(c, false).Options {
		if v.Value == "workspaces" {
			t.Fatal("non-terminal workspace")
		}
	}
}
func TestFluidUIConnectionMenuRemount(t *testing.T) {
	n := newNativeUI(nil, NewApp(""), store.AppSettings{Language: "zh-CN"}, false)
	view, err := n.buildView()
	if err != nil {
		t.Fatal(err)
	}
	n.connections = []session.ConnectionConfig{{ID: "a", Name: "demo", Type: "ssh"}}
	n.favorites["a"] = true
	for i := 0; i < 10; i++ {
		n.renderSidebar()
		n.renderActiveTab()
		if err := view.UI.Layout(fluidui.Rect{W: 1600, H: 960}); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, w := range view.UI.Inspect() {
			if w.ID != "sb-context-fav-a" {
				continue
			}
			found = true
			view.UI.SecondaryPointerDown(w.Bounds.X+32, w.Bounds.Y+20)
			shown := false
			for _, item := range view.UI.Inspect() {
				if item.Kind == fluidui.MenuRowKind && !item.Hidden && item.Text == n.T("sidebar.edit") {
					view.UI.PointerDown(item.Bounds.X+18, item.Bounds.Y+item.Bounds.H/2)
					view.UI.PointerUp(item.Bounds.X+18, item.Bounds.Y+item.Bounds.H/2)
					shown = true
					break
				}
			}
			if !shown || n.activeDialogID != "dlg-conn-form" {
				t.Fatalf("pass %d: edit visible=%v dialog=%q, row=%+v", i, shown, n.activeDialogID, w.Bounds)
			}
			n.closeModal()
			break
		}
		if !found {
			t.Fatal("favorites row missing")
		}
	}
}
func TestFluidUIReplay(t *testing.T) {
	var r terminalReplay
	var want []byte
	for i, size := range []int{17, 65535, 65535, 1, 60000, replayCapacity + 87, 63, 1024} {
		b := bytes.Repeat([]byte{byte(i)}, size)
		r.push(b)
		want = append(want, b...)
		if len(want) > replayCapacity {
			want = want[len(want)-replayCapacity:]
		}
		if !bytes.Equal(want, r.bytes()) {
			t.Fatalf("wrap %d", i)
		}
	}
	b := make([]byte, 512)
	if a := testing.AllocsPerRun(1000, func() { r.push(b) }); a != 0 {
		t.Fatalf("steady state: %v allocations", a)
	}
}
func TestFluidUIAIRequestIsolation(t *testing.T) {
	n := newNativeUI(nil, NewApp(""), store.AppSettings{}, false)
	a := n.aiCtrl
	a.requestID = "new"
	a.streaming = true
	a.messages = []uiAIMessage{{Role: "assistant"}}
	a.handleToken([]any{aiTokenEvent{RequestID: "old", Text: "old"}})
	a.finish("old", "old", nil)
	if !a.streaming || a.messages[0].Content != "" {
		t.Fatal("stale response changed current chat")
	}
	a.handleToken([]any{aiTokenEvent{RequestID: "new", Text: "a"}})
	a.handleToken([]any{map[string]any{"requestId": "new", "text": "b"}})
	a.finish("new", "ignored", nil)
	if a.streaming || a.messages[0].Content != "ab" {
		t.Fatal("stream assembly")
	}
	a.messages = nil
	a.finish("new", "old", nil)
}
func TestFluidUIK8sPaths(t *testing.T) {
	for _, tc := range []struct{ ns, kind, path string }{
		{"", "pods", "/api/v1/pods"}, {"prod-01", "deployments", "/apis/apps/v1/namespaces/prod-01/deployments"}, {"prod", "nodes", "/api/v1/nodes"}, {"prod", "jobs", "/apis/batch/v1/namespaces/prod/jobs"}, {"a/b", "pods", ""}, {"default", "unknown", ""},
	} {
		got, err := k8sListPath(tc.ns, tc.kind)
		if got != tc.path || (err == nil) != (tc.path != "") {
			t.Fatalf("%+v: %s %v", tc, got, err)
		}
	}
}
func TestFluidUIFallback(t *testing.T) {
	for _, kind := range []string{"rdp", "vnc", "spice", "workspace", "scp", "x11-desktop", "future"} {
		if !needsCompatibilityWindow(kind) {
			t.Fatal(kind)
		}
	}
	for _, kind := range []string{"ssh", "local", "sftp", "k8s", "monitor"} {
		if needsCompatibilityWindow(kind) {
			t.Fatal(kind)
		}
	}
}
func BenchmarkFluidUIReplay(b *testing.B) {
	var r terminalReplay
	r.push(make([]byte, replayCapacity))
	data := make([]byte, 1024)
	b.ReportAllocs()
	b.SetBytes(1024)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.push(data)
	}
}

func TestFluidUITerminalBatchAndRemount(t *testing.T) {
	n := newNativeUI(nil, NewApp(""), store.AppSettings{Language: "en"}, false)
	v, err := n.buildView()
	if err != nil {
		t.Fatal(err)
	}
	start := n.activeTabID
	tab := &uiTab{ID: "test-term", Type: tabTypeTerminal, Conn: &session.ConnectionConfig{Type: "local"}}
	tc := newUITerminalTab(n, tab)
	tab.termCtrl = tc
	n.tabs = append(n.tabs, tab)
	n.activateTab(tab.ID)
	n.terminalIDs.Store("s", &terminalBatch{})
	n.terminalBySess["s"] = tc
	if n.routeEvent("session:data", []any{map[string]any{"id": "vue", "data": "skip"}}) {
		t.Fatal("Vue output intercepted")
	}
	send := func(s string) {
		if !n.routeEvent("session:data", []any{map[string]any{"id": "s", "data": s}}) {
			t.Fatal("native event escaped")
		}
	}
	for i := 0; i < 1000; i++ {
		send("ab")
	}
	v.UI.Flush()
	if !tc.mounted || !bytes.Equal(tc.replayBuf.bytes(), bytes.Repeat([]byte("ab"), 1000)) {
		t.Fatal("lost or duplicated output")
	}
	n.activateTab(start)
	send("tail")
	v.UI.Flush()
	n.activateTab(tab.ID)
	v.UI.Flush()
	if !tc.mounted || !bytes.HasSuffix(tc.replayBuf.bytes(), []byte("abtail")) {
		t.Fatal("remount lost terminal history")
	}
	send("late")
	delete(n.terminalBySess, "s")
	tc.tab.closed = true
	v.UI.Flush()
	if bytes.HasSuffix(tc.replayBuf.bytes(), []byte("late")) {
		t.Fatal("event delivered after close")
	}
}

func TestFluidUIFastSession(t *testing.T) {
	n := newNativeUI(nil, NewApp(""), store.AppSettings{}, false)
	v, err := n.buildView()
	if err != nil {
		t.Fatal(err)
	}
	tab := &uiTab{ID: "file-tab", Status: session.StatusConnecting}
	if !n.attachSession(tab, &session.SessionInfo{ID: "fast", Status: session.StatusConnected}) {
		t.Fatal("attach rejected")
	}
	v.UI.Flush()
	if tab.Status != session.StatusConnected || n.sessionToTab["fast"] != tab {
		t.Fatal("missing early connection status")
	}
	tab.closed = true
	if n.attachSession(tab, &session.SessionInfo{ID: "late"}) || n.sessionToTab["late"] != nil {
		t.Fatal("late attachment")
	}
}
