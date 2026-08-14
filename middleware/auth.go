package middleware

import (
	"net/http"
	"strings"
	"banking/utils"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func JWTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.GetHeader("Authorization")
		if len(token) == 0{
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
				"error": "Need access token",
			})
			return
		}
		prefix := "Bearer "
		if exists := strings.HasPrefix(token, prefix); !exists{
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid access token format",
			})
			return
		}
		access_token := strings.TrimPrefix(token, prefix)
		parsedToken, err := jwt.ParseWithClaims(
			access_token, &utils.Claims{}, func(token *jwt.Token) (interface{}, error){
				return utils.GetSecretKey(), nil
			},
		)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid token",
			})
			return
		}
		claims, ok := parsedToken.Claims.(*utils.Claims)
		if !ok || !parsedToken.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid token",
			})
			return
		}
		c.Set("userID", claims.UserID)
		c.Next()
	}
}