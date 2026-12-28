//go:build fluidui && !server && !android

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

func TestFluidUIAllI18nKeysExist(t *testing.T) {
	raw, err := os.ReadFile("frontend/src/i18n/locales/zh-CN.json")
	if err != nil {
		t.Fatalf("read zh-CN.json: %v", err)
	}
	var zh map[string]string
	if err := json.Unmarshal(raw, &zh); err != nil {
		t.Fatalf("parse zh-CN.json: %v", err)
	}
	re := regexp.MustCompile(`\.T\("([^"]+)"`)
	files, _ := filepath.Glob("ui_*.go")
	for _, f := range files {
		if f == "ui_fluid_test.go" {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			if _, ok := zh[m[1]]; !ok {
				t.Errorf("%s references missing i18n key %q", f, m[1])
			}
		}
	}
}

func TestFluidUI18nAndTheme(t *testing.T) {
	i18n := newUII18n("zh-CN")
	if got := i18n.T("header.newConnection"); got == "" || got == "header.newConnection" {
		t.Fatalf("expected localized zh-CN translation for header.newConnection, got %q", got)
	}
	i18n.SetLanguage("en")
	if got := i18n.T("header.newConnection"); got == "" || got == "header.newConnection" {
		t.Fatalf("expected en translation for header.newConnection, got %q", got)
	}

	for _, mode := range []string{"dark", "light"} {
		for _, preset := range uiAccentPresets {
			p := resolvePalette(store.AppSettings{
				Theme:            mode,
				ThemeColorPreset: preset.ID,
			})
			th := p.toFluidTheme(6)
			if err := th.Validate(); err != nil {
				t.Fatalf("theme %s/%s invalid: %v", mode, preset.ID, err)
			}
		}
	}
}

func TestFluidUIShellBuildAndTabSwitching(t *testing.T) {
	app := NewApp("")
	nui := newNativeUI(nil, app, store.AppSettings{Theme: "dark", Language: "zh-CN"}, true)
	view, err := nui.buildView()
	if err != nil {
		t.Fatalf("buildView failed: %v", err)
	}
	if view == nil || view.UI == nil {
		t.Fatalf("expected non-nil view and UI")
	}

	// Verify core layout containers exist in retained tree
	for _, id := range []string{"app-root", "app-header-host", "left-dock-host", "tab-content-host", "bottom-dock-host", "right-dock-host", "modal-host"} {
		if _, ok := view.UI.Lookup(id); !ok {
			t.Fatalf("expected widget %q in retained UI tree", id)
		}
	}

	// Verify dock toggles and tab types render cleanly without widget ID collisions
	nui.toggleBottomDock()
	nui.toggleRightDock()
	nui.openSettingsTab()
	nui.openToolsTab()
	nui.showConnectionFormDialog(nil, "")
	nui.closeModal()
	nui.showAboutDialog()
	nui.closeModal()

	// Verify terminal tab widget builds cleanly
	termTab := &uiTab{
		ID:    "tab-test-term",
		Type:  tabTypeTerminal,
		Title: "Local",
		Conn:  &session.ConnectionConfig{ID: "c1", Name: "Local", Type: "local"},
	}
	termTab.termCtrl = newUITerminalTab(nui, termTab)
	nui.tabs = append(nui.tabs, termTab)
	nui.activateTab(termTab.ID)
	if termTab.termCtrl.term == nil {
		t.Fatalf("expected fluidui.Terminal controller to be mounted")
	}
}

func TestFluidUIBrandIconsDecode(t *testing.T) {
	raw := loadBrandSVGRawMap()
	if len(raw) < 100 {
		t.Fatalf("expected >=100 embedded brand SVGs, got %d", len(raw))
	}
	col := nrgba(0x3b82f6)
	for _, key := range []string{"centos", "kylinos", "mysql", "postgresql", "ubuntu", "debian", "docker", "kubernetes", "redis", "mongodb", "zsh", "bash"} {
		bmp := brandIconBitmap(key, col)
		if bmp == nil {
			t.Fatalf("expected brand SVG %q to decode into non-nil Bitmap", key)
		}
	}
}
