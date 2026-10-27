package bootstrap

import (
	"errors"
	"server-greate/internal/adapters/llm"
	"server-greate/internal/agent"
	"server-greate/internal/config"
	"strings"
	"time"
)

// Model injects the selected adapter and refuses real-model startup without its configured credential.
func Model(c config.Chat) (agent.Model, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	key := strings.TrimSpace(c.Key)
	if key == "" {
		return nil, errors.New("chat.key is empty")
	}
	return llm.NewOpenAI(c.URL(), c.Model, key, time.Duration(c.TimeoutSeconds)*time.Second), nil
}
