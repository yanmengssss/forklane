package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"
)

type CosyVoice struct {
	Voices      map[string]string `json:"voices"`
	Key         string            `json:"key"`
	WorkspaceID string            `json:"workspaceId"`
}

type Config struct {
	CosyVoice CosyVoice `json:"cosyVoice"`
	Chat      Chat      `json:"chat"`
	Jev       Jev       `json:"jev"`
	Langfuse  Langfuse  `json:"langfuse"`
	Image     Image     `json:"image"`
	Auth      Auth      `json:"auth"`
	Storage   Storage   `json:"storage"`
}
type Langfuse struct {
	BaseURL   string `json:"baseUrl"`
	PublicKey string `json:"publicKey"`
	SecretKey string `json:"secretKey"`
}
type Auth struct {
	// Accept legacy keys in existing configuration files without contacting the old service.
	BaseURL      string `json:"baseUrl"`
	WebURL       string `json:"webUrl"`
	PublicOrigin string `json:"publicOrigin"`
}
type Storage struct {
	Region       string            `json:"region"`
	S3Bucket     string            `json:"s3Bucket"`
	AccessKey    string            `json:"-"`
	SecretKey    string            `json:"-"`
	AudioPresets map[string]string `json:"audioPresets"`

	BaseURL string `json:"baseUrl"`
	AppID   string `json:"appId"`
	Bucket  string `json:"bucket"`
}
type Image struct {
	Provider string `json:"provider"`
	Key      string `json:"key"`
	BaseURL  string `json:"baseUrl"`
	Endpoint string `json:"endpoint"`
	Model    string `json:"model"`
}
type Chat struct {
	Provider       string `json:"provider"`
	Endpoint       string `json:"endpoint"`
	BaseURL        string `json:"baseUrl"`
	Model          string `json:"model"`
	Key            string `json:"key"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

type Jev struct {
	Endpoint       string `json:"endpoint"`
	Model          string `json:"model"`
	Key            string `json:"key"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

// Load reads an explicit configuration or the local default without silently ignoring malformed files.
func Load() (Config, error) {
	c := Config{Chat: Chat{TimeoutSeconds: 1200}, Jev: Jev{TimeoutSeconds: 15}, Auth: Auth{
		PublicOrigin: "http://127.0.0.1:5173",
	}}
	path := os.Getenv("FORKLANE_CONFIG")
	if path == "" {
		path = "config.local.json"
	}
	f, err := os.Open(path)
	if err != nil {
		return c, errors.New("cannot read model config")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil || len(raw) > 65536 || len(bytes.TrimSpace(raw)) == 0 || bytes.TrimSpace(raw)[0] != '{' {
		return c, errors.New("config must be a JSON object up to 64 KiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&c); err != nil {
		return c, errors.New("invalid model config JSON")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return c, errors.New("config must contain one JSON object")
	}
	if key := strings.TrimSpace(os.Getenv("DASHSCOPE_API_KEY")); key != "" {
		c.CosyVoice.Key = key
	}
	if workspace := strings.TrimSpace(os.Getenv("DASHSCOPE_WORKSPACE_ID")); workspace != "" {
		c.CosyVoice.WorkspaceID = workspace
	}
	c.CosyVoice.Key = strings.TrimSpace(c.CosyVoice.Key)
	c.CosyVoice.WorkspaceID = strings.TrimSpace(c.CosyVoice.WorkspaceID)
	if w := c.CosyVoice.WorkspaceID; w != "" && !regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9-]{0,62}$").MatchString(w) {
		return c, errors.New("invalid cosyVoice.workspaceId")
	}
	if strings.ContainsAny(c.CosyVoice.Key, " \t\n\r") {
		return c, errors.New("invalid cosyVoice.key")
	}
	if endpoint := strings.TrimSpace(os.Getenv("FORKLANE_STORAGE_BASE_URL")); endpoint != "" {
		c.Storage.BaseURL = endpoint
	}
	if region := strings.TrimSpace(os.Getenv("FORKLANE_OSS_REGION")); region != "" {
		c.Storage.Region = region
	}
	if c.Storage.Region != "" {
		c.Storage.AccessKey = os.Getenv("FORKLANE_OSS_ACCESS_KEY")
		c.Storage.SecretKey = os.Getenv("FORKLANE_OSS_SECRET_KEY")
	}
	if LegacyChatEnabled() {
		if err := c.Chat.Validate(); err != nil {
			return c, err
		}
		if err := c.Jev.Validate(); err != nil {
			return c, err
		}
	}
	if err := c.Langfuse.Validate(); err != nil {
		return c, err
	}
	return c, c.Image.Validate()
}

// Validate requires a complete BaseServer configuration before starting a media process.
func (s Storage) Validate() error {
	for name, key := range s.AudioPresets {
		if !regexp.MustCompile("^(bgm|ambience)/[a-z0-9_-]{1,32}$").MatchString(name) || !regexp.MustCompile("^[a-zA-Z0-9_/-]+[.](wav|mp3|m4a)$").MatchString(key) || strings.HasPrefix(key, "/") {
			return errors.New("invalid storage.audioPresets name or object key")
		}
	}
	if s.Region != "" {
		if !regexp.MustCompile("^[a-z0-9-]+$").MatchString(s.Region) || s.AccessKey == "" || s.SecretKey == "" {
			return errors.New("direct OSS reads require a valid region and both credentials")
		}
		if strings.ContainsAny(s.Bucket+s.S3Bucket, "/\\?#") || strings.Contains(s.Bucket+s.S3Bucket, "..") {
			return errors.New("invalid OSS bucket name")
		}
	}
	u, err := url.Parse(s.BaseURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") || strings.TrimSpace(s.AppID) == "" || strings.TrimSpace(s.Bucket) == "" {
		return errors.New("storage requires a BaseServer URL, appId and OSS bucket")
	}
	return nil
}

// LegacyChatEnabled keeps legacy chat opt-in while allowing media workers without chat credentials.
func LegacyChatEnabled() bool { return os.Getenv("FORKLANE_LEGACY_CHAT") == "1" }

// Validate requires a complete HTTPS Langfuse configuration when observation is enabled.
func (c Langfuse) Validate() error {
	if c.BaseURL == "" && c.PublicKey == "" && c.SecretKey == "" {
		return nil
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")) || strings.TrimSpace(c.PublicKey) == "" || strings.TrimSpace(c.SecretKey) == "" {
		return errors.New("langfuse requires a complete URL and both API keys")
	}
	return nil
}

// Validate checks optional image model settings without requiring a credential for unrelated tasks.
func (c Image) Validate() error {
	if c.Provider == "" && c.BaseURL == "" && c.Endpoint == "" && c.Model == "" && c.Key == "" {
		return nil
	}
	if c.Provider != "" && c.Provider != "openai" && c.Provider != "omniakey" {
		return errors.New("image.provider must be openai or omniakey")
	}
	if (c.BaseURL == "") == (c.Endpoint == "") || strings.TrimSpace(c.Model) == "" {
		return errors.New("image requires a model and exactly one URL")
	}
	u, err := url.Parse(c.URL())
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return errors.New("image URL must be a complete HTTP URL")
	}
	if c.Provider == "omniakey" && u.RawQuery != "" {
		return errors.New("omniakey image URL must not have a query string")
	}
	return nil
}

// URL preserves a complete image endpoint or expands an explicitly configured base URL.
func (c Image) URL() string {
	if c.Endpoint != "" {
		return c.Endpoint
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	base := strings.TrimRight(c.BaseURL, "/")
	if c.Provider == "omniakey" {
		if strings.HasSuffix(base, "/media/tasks") {
			return base
		}
		return base + "/media/tasks"
	}
	if strings.HasSuffix(base, "/images/generations") {
		return base
	}
	return base + "/images/generations"
}

// EditURL returns the OpenAI-compatible image edit endpoint for the configured base URL.
func (c Image) EditURL() string {
	if c.Endpoint != "" {
		if strings.HasSuffix(c.Endpoint, "/images/generations") {
			return strings.TrimSuffix(c.Endpoint, "/images/generations") + "/images/edits"
		}
		return c.Endpoint
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	base := strings.TrimRight(c.BaseURL, "/")
	if strings.HasSuffix(base, "/images/edits") {
		return base
	}
	if strings.HasSuffix(base, "/images/generations") {
		return strings.TrimSuffix(base, "/images/generations") + "/images/edits"
	}
	return base + "/images/edits"
}

// Validate accepts an optional Jev route and checks its endpoint without requiring a key yet.
func (c Jev) Validate() error {
	if c.Endpoint == "" && c.Model == "" && strings.TrimSpace(c.Key) == "" {
		return nil
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return errors.New("jev.endpoint must be a complete HTTP URL without userinfo or fragment")
	}
	if strings.TrimSpace(c.Model) == "" {
		return errors.New("jev.model is required")
	}
	if c.TimeoutSeconds < 1 || c.TimeoutSeconds > 60 {
		return errors.New("jev.timeoutSeconds must be between 1 and 60")
	}
	return nil
}

// Validate rejects incomplete or ambiguous provider configuration before starting services.
func (c Chat) Validate() error {
	if c.Provider != "openai" {
		return errors.New("chat.provider must be openai")
	}
	if (c.BaseURL == "") == (c.Endpoint == "") {
		return errors.New("configure exactly one of chat.baseUrl or chat.endpoint")
	}
	u, err := url.Parse(c.URL())
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return errors.New("chat.endpoint must be a complete HTTP URL without userinfo or fragment")
	}
	if strings.TrimSpace(c.Model) == "" {
		return errors.New("chat.model is required")
	}
	if c.TimeoutSeconds < 1 || c.TimeoutSeconds > 1200 {
		return errors.New("chat.timeoutSeconds must be between 1 and 1200")
	}
	return nil
}

// URL expands only explicitly declared base URLs and otherwise preserves full endpoints verbatim.
func (c Chat) URL() string {
	if c.Endpoint != "" {
		return c.Endpoint
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	return strings.TrimRight(c.BaseURL, "/") + "/chat/completions"
}
