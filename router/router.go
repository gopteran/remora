package router

// Create router endpoints
import (
	"github.com/gin-gonic/gin"
)

func SetupRouter() *gin.Engine {
	r := gin.Default()

	// Interact routes
	interactGroup := r.Group("/interact")
	{
		interactGroup.POST("/create")
	}

	return r
}
