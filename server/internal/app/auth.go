package app

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	ad "server-greate/internal/domain/access"
	"server-greate/internal/domain/account"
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
		if errors.Is(err, account.ErrUnauthorized) {
			respond(c, 401, gin.H{}, "邮箱或密码不正确")
			return
		}
		if errors.Is(err, account.ErrInvalid) {
			respond(c, 400, gin.H{}, "请输入有效的邮箱和密码")
			return
		}
		respond(c, 500, gin.H{}, "登录服务暂不可用")
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(sessionCookie, session.Token, session.ExpiresIn, "/api", "", h.secureCookies(c), true)
	respond(c, 200, gin.H{"user": user}, "success")
}

// RequireUser validates the browser session before any project or image use case.
func (h handlers) requireUser(c *gin.Context) {
	if header := c.GetHeader("Authorization"); header != "" && (strings.HasPrefix(c.Request.URL.Path, "/api/v1/projects") || strings.HasPrefix(c.Request.URL.Path, "/api/v1/images")) {
		parts := strings.Fields(header)
		if h.deps.Access == nil || len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			c.Abort()
			respond(c, 401, nil, "连接凭据无效")
			return
		}
		identity, err := h.deps.Access.Authenticate(c.Request.Context(), parts[1])
		if err != nil {
			c.Abort()
			if errors.Is(err, ad.ErrUnauthorized) {
				respond(c, 401, nil, "连接凭据无效或已过期")
			} else {
				respond(c, 500, nil, "身份验证服务暂不可用")
			}
			return
		}
		c.Set("owner", identity)
		c.Set("user", account.User{UserID: identity})
		c.Next()
		return
	}
	token, err := c.Cookie(sessionCookie)
	if err != nil || strings.TrimSpace(token) == "" || h.deps.Auth == nil {
		c.Abort()
		respond(c, 401, gin.H{}, "请先登录")
		return
	}
	user, err := h.deps.Auth.User(c.Request.Context(), token)
	if err != nil {
		c.Abort()
		if errors.Is(err, account.ErrUnauthorized) {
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
func (h handlers) me(c *gin.Context) {
	data := gin.H{"user": c.MustGet("user")}
	respond(c, 200, data, "success")
}

// Logout revokes this browser session and removes the browser cookie.
func (h handlers) logout(c *gin.Context) {
	if h.deps.Auth != nil {
		if err := h.deps.Auth.Logout(c.Request.Context(), c.GetString("sessionToken")); err != nil && !errors.Is(err, account.ErrUnauthorized) {
			respond(c, 500, gin.H{}, "退出失败，请重试")
			return
		}
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(sessionCookie, "", -1, "/api", "", h.secureCookies(c), true)
	respond(c, 200, gin.H{}, "success")
}

// secureCookies uses the configured public HTTPS origin when TLS ends at a reverse proxy.
func (h handlers) secureCookies(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.HasPrefix(strings.ToLower(h.deps.PublicOrigin), "https://")
}
