package main

import (
	"log"
	"server-greate/internal/bootstrap"
	"server-greate/internal/config"
	"strings"
)

// main validates model configuration and credential presence without making an upstream request.
func main() {
	c, err := config.Load()
	if err == nil {
		err = c.Storage.Validate()
	}
	if err != nil {
		log.Fatal(err)
	}
	if !config.LegacyChatEnabled() {
		log.Printf("media configuration valid (provider=%s; legacy chat disabled)", c.Image.Provider)
		return
	}
	if _, err = bootstrap.Model(c.Chat); err != nil {
		log.Fatal(err)
	}
	if strings.TrimSpace(c.Jev.Key) == "" {
		log.Fatal("jev.key is required for chat routing")
	}
	log.Printf("model configuration valid (provider=%s)", c.Chat.Provider)
}
