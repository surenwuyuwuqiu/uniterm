//go:build fluidui && !server && !android

package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
)

type uiAIMessage struct {
	Role    string
	Content string
}

type uiAIPanel struct {
	nui             *NativeUI
	mu              sync.Mutex
	messages        []uiAIMessage
	draft           *fluidui.Property[string]
	streaming       bool
	requestID       string
	selectedModelID string
	history         [][]uiAIMessage
}

func newUIAIPanel(nui *NativeUI) *uiAIPanel {
	return &uiAIPanel{
		nui: nui, draft: fluidui.NewProperty(""),
	}
}

func (ai *uiAIPanel) clear() {
	ai.mu.Lock()
	id := ai.requestID
	ai.requestID = ""
	if len(ai.messages) > 0 {
		ai.history = append([][]uiAIMessage{ai.messages}, ai.history...)
		if len(ai.history) > 20 {
			ai.history = ai.history[:20]
		}
	}
	ai.messages = nil
	ai.streaming = false
	ai.mu.Unlock()
	if id != "" {
		ai.nui.app.CancelAIRequest(id)
	}
	ai.nui.renderRightDock()
}

func (ai *uiAIPanel) handleToken(data []any) {
	if len(data) == 0 {
		return
	}
	var id, text string
	switch v := data[0].(type) {
	case aiTokenEvent:
		id, text = v.RequestID, v.Text
	case map[string]any:
		id, _ = v["requestId"].(string)
		text, _ = v["text"].(string)
	}
	ai.mu.Lock()
	defer ai.mu.Unlock()
	if id == "" || id != ai.requestID || len(ai.messages) == 0 || text == "" {
		return
	}
	ai.messages[len(ai.messages)-1].Content += text
	ai.nui.post(ai.nui.renderRightDock)
}

func (ai *uiAIPanel) finish(id, resp string, err error) {
	ai.mu.Lock()
	defer ai.mu.Unlock()
	if id == "" || ai.requestID != id || len(ai.messages) == 0 {
		return
	}
	ai.streaming = false
	ai.requestID = ""
	last := &ai.messages[len(ai.messages)-1]
	if err != nil {
		last.Content += "\n" + err.Error()
	} else if last.Content == "" {
		last.Content = extractAIResponseText(resp)
	}
	ai.nui.post(ai.nui.renderRightDock)
}

func (ai *uiAIPanel) send(prompt string) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return
	}
	ai.mu.Lock()
	if ai.streaming {
		ai.mu.Unlock()
		return
	}
	id := uuid.NewString()
	ai.requestID = id
	ai.messages = append(ai.messages, uiAIMessage{Role: "user", Content: prompt})
	ai.messages = append(ai.messages, uiAIMessage{Role: "assistant", Content: ""})
	ai.streaming = true
	ai.draft.Set("")
	history := append([]uiAIMessage(nil), ai.messages[:len(ai.messages)-1]...)
	modelID := ai.selectedModelID
	ai.mu.Unlock()
	ai.nui.renderRightDock()

	go func() {
		cfg, err := ai.nui.app.LoadAIModels()
		if err != nil {
			ai.finish(id, "", err)
			return
		}
		if len(cfg.Models) == 0 {
			ai.finish(id, "", fmt.Errorf("No AI model configured"))
			return
		}
		model := cfg.Models[0]
		if modelID != "" {
			for _, m := range cfg.Models {
				if m.ID == modelID {
					model = m
					break
				}
			}
		}

		var apiMsgs []map[string]any
		for _, h := range history {
			apiMsgs = append(apiMsgs, map[string]any{
				"role":    h.Role,
				"content": h.Content,
			})
		}
		reqBytes, _ := json.Marshal(map[string]any{
			"model":      model.Model,
			"max_tokens": 4096, "client_request_id": id,
			"messages": apiMsgs,
		})
		ai.mu.Lock()
		active := ai.requestID == id
		ai.mu.Unlock()
		if !active {
			return
		}
		resp, err := ai.nui.app.ChatCompletion(model.APIKey, model.BaseURL, model.Model, string(reqBytes), model.Protocol, "", model.ProxyID, "", "")
		ai.finish(id, resp, err)
	}()
}

func extractAIResponseText(raw string) string {
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
		if len(parsed.Choices) > 0 && parsed.Choices[0].Message.Content != "" {
			return parsed.Choices[0].Message.Content
		}
		if len(parsed.Content) > 0 {
			var parts []string
			for _, c := range parsed.Content {
				if c.Text != "" {
					parts = append(parts, c.Text)
				}
			}
			if len(parts) > 0 {
				return strings.Join(parts, "\n")
			}
		}
	}
	return raw
}

func (ai *uiAIPanel) build() fluidui.Element {
	p := ai.nui.palette
	ai.mu.Lock()
	msgs := append([]uiAIMessage(nil), ai.messages...)
	streaming := ai.streaming
	ai.mu.Unlock()

	// 1. Session subheader bar (1:1 matching original uniTerm AI: "新建会话" + 3 crisp icons)
	sessionHeader := fluidui.FlexRow(
		fluidui.Text(ai.nui.T("ai.newSession")).FontSize(14).Weight(600).Color(p.TextPrimary).Grow(1),
		iconBtn("ai-hdr-new", lucide.MessageSquarePlus, 17, 28, p.TextMuted, ai.clear),
		iconBtn("ai-hdr-hist", lucide.Clock, 17, 28, p.TextMuted, func() {
			ai.showHistory()
		}),
		iconBtn("ai-hdr-cfg", lucide.Settings, 17, 28, p.TextMuted, func() {
			ai.nui.openCompanion("app:deeplink", DeepLinkAction{Action: "settings", Section: "ai"})
		}),
	).Gap(6).Height(fluidui.Px(38)).Padding(0, 12, 0, 14).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink()

	// 2. Scrollable messages area
	var msgEls []fluidui.Element
	for i, m := range msgs {
		bg := p.BgElevated
		roleLabel := "uniTerm AI"
		if m.Role == "user" {
			bg = p.AccentSubtle
			roleLabel = "You"
		}
		text := m.Content
		if text == "" && streaming && i == len(msgs)-1 {
			text = ai.nui.T("ai.thinking")
		}
		msgEls = append(msgEls,
			fluidui.FlexColumn(
				fluidui.Text(roleLabel).FontSize(11).Weight(600).Color(p.TextMuted),
				fluidui.Text(text).FontSize(13).Color(p.TextPrimary),
			).ID(fmt.Sprintf("ai-msg-%d", i)).Gap(4).Padding(10).Radius(8).Width(fluidui.Percent(100)).Background(fluidui.Solid(bg)).Border(1, fluidui.Solid(p.BorderSubtle)),
		)
	}

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(msgEls...).Gap(8).Padding(10).Width(fluidui.Percent(100)),
	).ID("ai-msg-scroll").Grow(1).Fill()

	ctxRow := fluidui.Text("Chat · " + ai.nui.T("ai.newSession")).Muted()
	placeholder := "Message"
	inputProp := ai.draft
	promptInput := fluidui.Textarea().
		ID("ai-prompt-input").
		BindValue(inputProp).
		Placeholder(placeholder).
		Width(fluidui.Percent(100)).
		Height(fluidui.Px(86)).
		NoShrink()

	var modelOpts []fluidui.SelectOption
	if cfg, err := ai.nui.app.LoadAIModels(); err == nil {
		for _, m := range cfg.Models {
			modelOpts = append(modelOpts, fluidui.SelectOption{Value: m.ID, Label: m.Name})
		}
		if ai.selectedModelID == "" && len(cfg.Models) > 0 {
			ai.selectedModelID = cfg.Models[0].ID
		}
	}

	var bottomLeft []fluidui.Element
	bottomLeft = append(bottomLeft, iconBtn("ai-attach-btn", lucide.Plus, 15, 28, p.TextMuted, func() {
		ai.nui.openCompanion("app:deeplink", DeepLinkAction{Action: "settings", Section: "ai"})
	}))
	if len(modelOpts) > 0 {
		bottomLeft = append(bottomLeft,
			fluidui.NewSelect(fluidui.SelectProps{
				Value:    ai.selectedModelID,
				Options:  modelOpts,
				OnChange: func(v string) { ai.selectedModelID = v },
			}).ID("ai-model-select").Width(fluidui.Px(160)).Height(fluidui.Px(30)).NoShrink(),
		)
	}

	glyph := lucide.ArrowUp
	if streaming {
		glyph = lucide.Square
	}
	sendBtn := clickable(
		fluidui.FlexRow(
			fluidui.NewIcon(glyph, fluidui.IconOptions{Color: p.TextPrimary}).Width(fluidui.Px(16)).Height(fluidui.Px(16)),
		).ID("ai-send-btn").
			Width(fluidui.Px(30)).Height(fluidui.Px(30)).
			Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).
			Radius(6).Background(fluidui.Solid(p.BgSurface)).NoShrink(),
		func() {
			if streaming {
				ai.stop()
				return
			}
			ai.send(inputProp.Get())
		},
	)

	bottomRow := fluidui.FlexRow(
		fluidui.FlexRow(bottomLeft...).Gap(4).Align(fluidui.AlignCenter).Grow(1),

		sendBtn,
	).Gap(6).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Height(fluidui.Px(32)).NoShrink()

	composerCard := fluidui.FlexColumn(ctxRow, promptInput, bottomRow).
		ID("ai-composer-card").
		Gap(8).
		Padding(10).
		Radius(10).
		Width(fluidui.Percent(100)).
		Background(fluidui.Solid(p.BgBase)).
		Border(1, fluidui.Solid(p.BorderSubtle)).
		NoShrink()

	composerWrap := fluidui.FlexColumn(composerCard).
		Padding(8, 10, 10, 10).
		Width(fluidui.Percent(100)).
		NoShrink()

	return fluidui.FlexColumn(sessionHeader, scroll, composerWrap).ID("ai-panel-body").Grow(1).Fill()
}

func (ai *uiAIPanel) stop() {
	ai.mu.Lock()
	id := ai.requestID
	ai.requestID = ""
	ai.streaming = false
	ai.mu.Unlock()
	if id != "" {
		ai.nui.app.CancelAIRequest(id)
	}
	ai.nui.renderRightDock()
}
func (ai *uiAIPanel) showHistory() {
	ai.mu.Lock()
	history := append([][]uiAIMessage(nil), ai.history...)
	ai.mu.Unlock()
	var rows []fluidui.Element
	for _, chat := range history {
		label := []rune(chat[0].Content)
		rows = append(rows, fluidui.NewButton(string(label[:min(60, len(label))]), fluidui.ButtonProps{OnClick: func() {
			ai.nui.closeModal()
			ai.clear()
			ai.mu.Lock()
			ai.messages = append([]uiAIMessage(nil), chat...)
			ai.mu.Unlock()
			ai.nui.renderRightDock()
		}}))
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(ai.nui.T("sidebar.noSearchResults")))
	}
	ai.nui.showModal("ai-history", ai.nui.T("ai.recentSessions"), "", 480, fluidui.NewScrollArea(fluidui.ScrollAreaProps{}, fluidui.FlexColumn(rows...).Fill()).Height(fluidui.Px(300)), fluidui.FlexRow())
}
