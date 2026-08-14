package middleware

import (
	"log"
	"time"

	"github.com/gin-gonic/gin"
)

func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		duration := time.Since(start)
		status := c.Writer.Status()
		log.Printf("[%s] %s %s %d %s\n",start.Format("2006-01-02 15:04:05"), c.Request.Method, c.Request.URL.Path, status, duration)
	}
}