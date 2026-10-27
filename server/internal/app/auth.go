package app

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"server-greate/internal/service/auth"
)

const sessionCookie = "forklane_session"

// Login exchanges credentials and writes an HTTP-only session cookie.
func (h handlers) login(c *gin.Context) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(c, &input) {
		return
	}
	if h.deps.Auth == nil {
		respond(c, 500, gin.H{}, "登录服务未配置")
		return
	}
	session, user, err := h.deps.Auth.Login(c.Request.Context(), input.Email, input.Password)
	if err != nil {
		if errors.Is(err, auth.ErrUnauthorized) {
			respond(c, 401, gin.H{}, "邮箱或密码不正确")
			return
		}
		if errors.Is(err, auth.ErrInvalid) {
			respond(c, 400, gin.H{}, "请输入邮箱和密码")
			return
		}
		respond(c, 500, gin.H{}, "登录服务暂不可用")
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(sessionCookie, session.Token, session.ExpiresIn, "/api", "", h.secureCookies(c), true)
	respond(c, 200, gin.H{"user": user}, "success")
}

// RequireUser validates the central session before any project or image use case.
func (h handlers) requireUser(c *gin.Context) {
	token, err := c.Cookie(sessionCookie)
	if err != nil || strings.TrimSpace(token) == "" || h.deps.Auth == nil {
		c.Abort()
		respond(c, 401, gin.H{}, "请先登录")
		return
	}
	user, err := h.deps.Auth.User(c.Request.Context(), token)
	if err != nil {
		c.Abort()
		if errors.Is(err, auth.ErrUnauthorized) {
			respond(c, 401, gin.H{}, "登录已失效")
			return
		}
		respond(c, 500, gin.H{}, "登录服务暂不可用")
		return
	}
	c.Set("owner", user.UserID)
	c.Set("user", user)
	c.Set("sessionToken", token)
	c.Next()
}

// Me returns the authenticated user checked by the middleware.
func (h handlers) me(c *gin.Context) { respond(c, 200, gin.H{"user": c.MustGet("user")}, "success") }

// Logout revokes the central session and removes the browser cookie.
func (h handlers) logout(c *gin.Context) {
	if err := h.deps.Auth.Logout(c.Request.Context(), c.GetString("sessionToken")); err != nil && !errors.Is(err, auth.ErrUnauthorized) {
		respond(c, 500, gin.H{}, "退出失败，请重试")
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(sessionCookie, "", -1, "/api", "", h.secureCookies(c), true)
	respond(c, 200, gin.H{}, "success")
}

// secureCookies uses the configured public HTTPS origin when TLS ends at a reverse proxy.
func (h handlers) secureCookies(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.HasPrefix(strings.ToLower(h.deps.PublicOrigin), "https://")
}
