package jev

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

var criteria = map[string]string{
	"story-planning":   "世界设定、人物关系、核心冲突、分支结构和结局目标。",
	"screenplay":       "创作或重写剧情、剧本、剧情节点、旁白对白、玩家选项、条件和选择后果；要求修复单选节点或调整整部剧情也属于此职责。",
	"art-direction":    "统一画风、角色外观、场景和道具的视觉设定。",
	"asset-generation": "生成可复用的人物、场景和物品图片资产，编写并提交逐资产生图提示词。",
	"storyboarding":    "镜头顺序、画面动作、旁白对应和声音提示。",
	"video-production": "使用已完成的分镜图片编排节点视频，并提交视频制作任务。",
	"creative-partner": "解释作品、讨论想法，或意图不明确且未要求实际改写内容的普通对话。",
}

// Router evaluates one user message against the configured creative responsibilities.
type Router struct {
	endpoint string
	model    string
	key      string
	client   *http.Client
}

// New creates a bounded Jev HTTP client using the exact configured endpoint.
func New(endpoint, model, key string, timeout time.Duration) *Router {
	return &Router{endpoint: endpoint, model: model, key: key, client: &http.Client{Timeout: timeout, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Route returns only a recognized skill name from Jev's choice answer.
func (r *Router) Route(ctx context.Context, content string, scope json.RawMessage) (string, error) {
	state := map[string]any{"message": content}
	if len(scope) > 0 && len(scope) <= 4096 && json.Valid(scope) {
		state["selection"] = json.RawMessage(scope)
	}
	body, err := json.Marshal(map[string]any{"state": state, "model": r.model, "questions": map[string]any{"route": map[string]any{"type": "choice", "instructions": "这条创作请求主要应由哪个职责的 Agent 处理？仅判断职责，不执行修改。", "criteria": criteria}}})
	if err != nil {
		return "", errors.New("cannot encode Jev request")
	}
	requestID := make([]byte, 16)
	if _, err := rand.Read(requestID); err != nil {
		return "", errors.New("cannot create Jev request id")
	}
	idempotencyKey := hex.EncodeToString(requestID)
	const maxAttempts = 3
	for attempt := 0; attempt < maxAttempts; attempt++ {
		choice, retry, routeErr := r.routeOnce(ctx, body, idempotencyKey)
		if routeErr != nil && retry {
			log.Printf("Jev transient route failure (attempt %d/%d): %v", attempt+1, maxAttempts, routeErr)
		}
		if routeErr == nil || !retry || attempt == maxAttempts-1 || ctx.Err() != nil {
			return choice, routeErr
		}
		timer := time.NewTimer(time.Duration(1<<attempt) * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", ctx.Err()
		case <-timer.C:
		}
	}
	return "", errors.New("Jev routing exhausted retry budget")
}

// routeOnce sends one Jev request and identifies transient transport or server failures.
func (r *Router) routeOnce(ctx context.Context, body []byte, idempotencyKey string) (string, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", false, errors.New("invalid Jev endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+r.key)
	req.Header.Set("Idempotency-Key", idempotencyKey)
	resp, err := r.client.Do(req)
	if err != nil {
		return "", ctx.Err() == nil, errors.New("Jev request failed or timed out")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var failure struct {
			Error struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&failure)
		kind := failure.Error.Type
		if len(kind) > 64 {
			kind = ""
		}
		message := strings.Map(func(char rune) rune {
			if char < 32 || char == 127 {
				return ' '
			}
			return char
		}, failure.Error.Message)
		if chars := []rune(message); len(chars) > 240 {
			message = string(chars[:240])
		}
		detail := ""
		if kind != "" {
			detail = " (" + kind + ")"
		}
		if message != "" {
			detail += ": " + message
		}
		return "", resp.StatusCode == http.StatusConflict || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500, fmt.Errorf("Jev HTTP status %d%s", resp.StatusCode, detail)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (64<<10)+1))
	if err != nil || len(raw) > 64<<10 {
		return "", false, errors.New("invalid Jev response size")
	}
	choice, err := parseChoice(raw)
	return choice, false, err
}

// parseChoice accepts only a documented choice answer from the configured responsibility set.
func parseChoice(raw []byte) (string, error) {
	var result struct {
		Answers map[string]struct {
			Type   string `json:"type"`
			Choice string `json:"choice"`
		} `json:"answers"`
	}
	if json.Unmarshal(raw, &result) != nil || result.Answers["route"].Type != "choice" || !known(result.Answers["route"].Choice) {
		return "", errors.New("invalid Jev route answer")
	}
	return result.Answers["route"].Choice, nil
}

// known checks a route against the configured finite choice set.
func known(name string) bool { _, ok := criteria[name]; return ok }
