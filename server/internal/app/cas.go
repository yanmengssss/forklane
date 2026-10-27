package app

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"server-greate/internal/service/auth"
)

const loginStateCookie = "forklane_auth_state"

// StartLogin redirects the browser to Ye User with a one-time local callback state.
func (h handlers) startLogin(c *gin.Context) {
	web, webErr := url.Parse(h.deps.AuthWebURL)
	origin, originErr := url.Parse(h.deps.PublicOrigin)
	if webErr != nil || originErr != nil || web.Scheme != "https" || web.Host == "" ||
		(origin.Scheme != "http" && origin.Scheme != "https") || origin.Host == "" || h.deps.Auth == nil {
		respond(c, 500, gin.H{}, "统一登录未配置")
		return
	}
	state := make([]byte, 32)
	if _, err := rand.Read(state); err != nil {
		respond(c, 500, gin.H{}, "无法启动登录")
		return
	}
	value := hex.EncodeToString(state)
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(loginStateCookie, value, 300, "/api/v1/auth", "", c.Request.TLS != nil, true)
	callback := *origin
	callback.Path = "/api/v1/auth/callback"
	callback.RawQuery = url.Values{"state": {value}}.Encode()
	web.Path = "/pc/login"
	query := url.Values{"service": {callback.String()}}
	if c.Query("logout") == "1" {
		query.Set("logout", "1")
	}
	web.RawQuery = query.Encode()
	c.Redirect(http.StatusSeeOther, web.String())
}

// LoginCallback exchanges the central one-time code and returns to Forklane.
func (h handlers) loginCallback(c *gin.Context) {
	expected, err := c.Cookie(loginStateCookie)
	state := c.Query("state")
	code := strings.TrimSpace(c.Query("code"))
	if err != nil || len(expected) != 64 || len(state) != 64 || subtle.ConstantTimeCompare([]byte(expected), []byte(state)) != 1 || code == "" {
		respond(c, 400, gin.H{}, "登录回调无效，请重新登录")
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(loginStateCookie, "", -1, "/api/v1/auth", "", c.Request.TLS != nil, true)
	session, _, err := h.deps.Auth.ExchangeCode(c.Request.Context(), code)
	if err != nil {
		if errors.Is(err, auth.ErrUnauthorized) {
			respond(c, 401, gin.H{}, "登录凭证已失效")
			return
		}
		respond(c, 500, gin.H{}, "登录服务暂不可用")
		return
	}
	c.SetCookie(sessionCookie, session.Token, session.ExpiresIn, "/api", "", c.Request.TLS != nil, true)
	c.Redirect(http.StatusSeeOther, strings.TrimRight(h.deps.PublicOrigin, "/")+"/")
}
