package app

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"server-greate/internal/service/access"
	"server-greate/internal/service/artifact"
	"server-greate/internal/service/auth"
	"server-greate/internal/service/bundle"
	"server-greate/internal/service/creative"
	export "server-greate/internal/service/export"
	"server-greate/internal/service/media"
	"server-greate/internal/service/mediaimport"
	runtime "server-greate/internal/service/runtime"
	workspace "server-greate/internal/service/workspace"
)

type Dependencies struct {
	ModelProvider string
	ModelName     string
	Projects      *workspace.Service
	Runtime       *runtime.Service
	Auth          *auth.Service
	PublicOrigin  string
	Media         *media.Service
	Artifacts     *artifact.Service
	Exports       *export.Service
	Access        *access.Service
	Creative      *creative.Service
	MCP           http.Handler
	Bundles       *bundle.Service
	MediaImport   *mediaimport.Service
	AudioPreview  AudioPreviewer
	Ready         func(context.Context) error
}

type handlers struct{ deps Dependencies }

// NewRouter assembles HTTP transport without executing business operations directly.
func NewRouter(deps Dependencies) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.CustomRecovery(func(c *gin.Context, _ any) { c.Abort(); respond(c, 500, gin.H{}, "服务器内部错误") }))
	r.Use(requestBoundary(deps.PublicOrigin))
	h := handlers{deps: deps}
	r.NoRoute(func(c *gin.Context) { respond(c, 404, gin.H{}, "接口不存在") })
	r.HandleMethodNotAllowed = true
	r.NoMethod(func(c *gin.Context) { respond(c, 400, gin.H{}, "请求方法不支持") })
	if deps.MCP != nil {
		r.Any("/mcp", gin.WrapH(deps.MCP))
	}
	api := r.Group("/api/v1")
	api.GET("/health", h.health)
	api.POST("/auth/login", h.login)
	protected := api.Group("")
	protected.Use(h.requireUser)
	protected.GET("/auth/me", h.me)
	protected.POST("/auth/logout", h.logout)
	if deps.Access != nil {
		h.accessRoutes(protected)
	}
	protected.GET("/images/upload-token", h.imageUploadToken)
	protected.POST("/images", h.registerImage)
	protected.GET("/images", h.resolveImage)
	protected.GET("/images/file", h.imageFile)
	protected.POST("/audio/tts-preview", h.ttsPreview)
	protected.GET("/audio/track-preview", h.trackPreview)
	protected.POST("/projects", h.createProject)
	if deps.Bundles != nil {
		protected.POST("/projects/import", h.importBundle)
		protected.GET("/projects/:id/bundle", h.exportBundle)
	}
	if deps.MediaImport != nil {
		protected.POST("/projects/:id/media-imports", h.importMedia)
	}
	protected.GET("/projects", h.listProjects)
	protected.GET("/projects/:id", h.getProject)
	protected.DELETE("/projects/:id", h.deleteProject)
	protected.POST("/projects/:id/changes", h.changeProject)
	protected.PUT("/projects/:id/layout", h.layoutProject)
	protected.GET("/projects/:id/revisions/:revisionId", h.revision)
	const draft = "/projects/:id/revisions/:revisionId/nodes/:nodeId/timeline"
	protected.GET(draft, h.timeline)
	protected.PUT(draft, h.timeline)
	protected.POST("/audio/clips", h.uploadClip)
	protected.GET("/audio/clips/:asset", h.readClip)
	protected.GET("/audio/voices", h.voiceOptions)
	protected.POST("/audio/voices", h.designVoice)
	protected.GET("/projects/:id/revisions", h.revisions)
	protected.POST("/projects/:id/restorations", h.restoreRevision)
	if deps.Creative != nil {
		protected.GET("/projects/:id/deliverables", h.deliverables)
		protected.POST("/projects/:id/deliverables", h.saveDeliverable)
		protected.GET("/projects/:id/deliverables/:deliverableId", h.getDeliverable)
	}
	protected.GET("/projects/:id/media", h.projectMedia)
	protected.GET("/projects/:id/play", h.playProject)
	protected.POST("/projects/:id/validations", h.validateProject)
	protected.GET("/projects/:id/events", h.events)
	protected.POST("/projects/:id/exports", h.createExport)
	protected.GET("/projects/:id/exports/:exportId/file", h.exportFile)
	h.runtimeRoutes(protected)
	return r
}

// requestBoundary accepts local development requests and the configured public origin.
func requestBoundary(publicOrigin string) gin.HandlerFunc {
	public, _ := url.Parse(publicOrigin)
	return func(c *gin.Context) {
		host := c.Request.Host
		u, err := url.Parse("http://" + host)
		localRequest := err == nil && localHost(u.Hostname())
		publicRequest := err == nil && public != nil && public.Host != "" && strings.EqualFold(host, public.Host)
		if !localRequest && !publicRequest {
			c.Abort()
			respond(c, 403, gin.H{}, "访问地址不受信任")
			return
		}
		if origin := c.GetHeader("Origin"); origin != "" {
			parsed, e := url.Parse(origin)
			localOrigin := localRequest && e == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && localHost(parsed.Hostname()) && (parsed.Port() == "5173" || parsed.Host == host)
			publicOriginMatch := publicRequest && e == nil && parsed.Scheme == public.Scheme && strings.EqualFold(parsed.Host, public.Host)
			if !localOrigin && !publicOriginMatch {
				c.Abort()
				respond(c, 403, gin.H{}, "来源不受信任")
				return
			}
		}
		limit := int64(4 << 20)
		if strings.HasPrefix(c.Request.URL.Path, "/api/v1/auth/") {
			c.Header("Cache-Control", "no-store")
			limit = 4096
		}
		if c.Request.Method == "POST" && c.Request.URL.Path == "/api/v1/audio/clips" {
			limit = 32 << 20
		}
		if c.Request.Method == http.MethodPost && c.Request.URL.Path == "/api/v1/projects/import" {
			limit = 192 << 20
		}
		if c.Request.Method == http.MethodPost && strings.HasPrefix(c.Request.URL.Path, "/api/v1/projects/") && strings.HasSuffix(c.Request.URL.Path, "/media-imports") {
			limit = 48 << 20
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	}
}

// localHost checks the explicit hosts supported by local development mode.
func localHost(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }

// owner returns only the identity assigned by trusted middleware.
func owner(c *gin.Context) string { return c.GetString("owner") }

// key reads the optional caller retry key without using it as an authorization input.
func key(c *gin.Context) string { return strings.TrimSpace(c.GetHeader("Idempotency-Key")) }

// health verifies storage readiness without returning connection credentials.
func (h handlers) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	if h.deps.Ready != nil {
		if err := h.deps.Ready(ctx); err != nil {
			respond(c, 500, gin.H{"ready": false}, "数据库未就绪")
			return
		}
	}
	respond(c, 200, gin.H{"ready": true, "mode": "local", "model": h.deps.ModelProvider, "modelName": h.deps.ModelName}, "success")
}
