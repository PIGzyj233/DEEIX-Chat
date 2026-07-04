package codebase

import "github.com/gin-gonic/gin"

// RegisterRoutes 注册代码库域路由（均需登录）。
func (m *Module) RegisterRoutes(authRequired *gin.RouterGroup) {
	authRequired.GET("/code-repositories", m.Handler.ListRepositories)
	authRequired.POST("/code-repositories", m.Handler.CreateRepository)
	authRequired.POST("/code-repositories/preflight", m.Handler.PreflightRepository)
	authRequired.PATCH("/code-repositories/:id", m.Handler.UpdateRepository)
	authRequired.DELETE("/code-repositories/:id", m.Handler.DeleteRepository)
	authRequired.POST("/code-repositories/:id/sync", m.Handler.SyncRepository)
	authRequired.GET("/code-repositories/:id/indexes", m.Handler.ListIndexes)
	authRequired.POST("/code-repositories/:id/indexes", m.Handler.TriggerIndex)
	authRequired.GET("/code-repositories/:id/indexes/:branch", m.Handler.GetIndex)
	authRequired.GET("/code-repositories/:id/wiki", m.Handler.ListWikiPages)
	authRequired.GET("/code-repositories/:id/wiki/*page_key", m.Handler.GetWikiPage)
	authRequired.POST("/code-repositories/:id/search", m.Handler.Search)
}
