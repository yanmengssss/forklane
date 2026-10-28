package llm

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"server-greate/internal/agent"
)

// readStream collects a bounded Chat Completions SSE answer and publishes its growing plain text.
func readStream(body io.Reader, observe func(string)) (agent.ModelOutput, error) {
	scanner := bufio.NewScanner(io.LimitReader(body, (8<<20)+1))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var answer, finish string
	var tokens int
	var done bool
	observe("")
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			done = true
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
					Refusal string `json:"refusal"`
				} `json:"delta"`
				FinishReason *string `json:"finish_reason"`
			} `json:"choices"`
			Usage struct {
				TotalTokens int `json:"total_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(payload), &chunk) != nil {
			return agent.ModelOutput{}, errors.New("invalid chat completion stream")
		}
		if len(chunk.Choices) > 1 {
			return agent.ModelOutput{}, errors.New("invalid chat completion choice count")
		}
		if chunk.Usage.TotalTokens > 0 {
			tokens = chunk.Usage.TotalTokens
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		choice := chunk.Choices[0]
		if choice.Delta.Refusal != "" {
			return agent.ModelOutput{}, errors.New("model refused the request")
		}
		answer += choice.Delta.Content
		if len(answer) > 96<<10 {
			return agent.ModelOutput{}, errors.New("model answer exceeds limit")
		}
		if choice.Delta.Content != "" {
			observe(answer)
		}
		if choice.FinishReason != nil {
			finish = *choice.FinishReason
		}
	}
	if scanner.Err() != nil {
		return agent.ModelOutput{}, fmt.Errorf("chat completion stream read failed: %w", scanner.Err())
	}
	if finish != "stop" || strings.TrimSpace(answer) == "" {
		err := fmt.Errorf("model returned no complete text answer (finish=%q, bytes=%d, tokens=%d, done=%t)", finish, len(answer), tokens, done)
		if finish == "" || finish == "stop" && strings.TrimSpace(answer) == "" {
			return agent.ModelOutput{}, agent.RetryableModelError{Err: err}
		}
		return agent.ModelOutput{}, err
	}
	observe(answer)
	return agent.ModelOutput{Answer: answer, Tokens: tokens, FinishReason: finish}, nil
}
