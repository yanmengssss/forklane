package config

import (
	"fmt"
	"os"
	"strconv"
)

type QueueLimits struct {
	Global  int
	PerUser int
}

// LoadQueueLimits reads bounded concurrency settings shared by dispatcher and workers.
func LoadQueueLimits() (QueueLimits, error) {
	global, err := queueLimit("FORKLANE_QUEUE_GLOBAL_LIMIT", 4)
	if err != nil {
		return QueueLimits{}, err
	}
	perUser, err := queueLimit("FORKLANE_QUEUE_USER_LIMIT", 2)
	if err != nil {
		return QueueLimits{}, err
	}
	return QueueLimits{Global: global, PerUser: perUser}, nil
}

// queueLimit parses one positive queue limit without accepting unbounded concurrency.
func queueLimit(name string, fallback int) (int, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 || value > 32 {
		return 0, fmt.Errorf("%s must be between 1 and 32", name)
	}
	return value, nil
}
