package main

import (
	"fmt"

	"github.com/gin-gonic/gin"

	"strconv"
)

type person struct {
	Name string `json:"name" binding:"required"`
	Age  int    `json:"age" binding:"required,gte=0,lte=150"`
}

type loginUser struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func main() {
	r := gin.Default()

	r.GET("/ping", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"message": "pong",
		})
	})

	r.GET("/hello/:name", func(c *gin.Context) {
		nameStr := c.Param("name")
		c.JSON(200, gin.H{
			"message": fmt.Sprintf("Hello %s!!!!", nameStr),
		})
	})

	r.GET("/add", func(c *gin.Context) {
		a := c.Query("a")
		b := c.Query("b")
		aInt, err := strconv.Atoi(a)
		if err != nil {
			c.JSON(400, gin.H{
				"error": "parameter 'a' must be a valid integer",
			})
			return
		}
		bInt, err := strconv.Atoi(b)
		if err != nil {
			c.JSON(400, gin.H{
				"error": "parameter 'b' must be a valid integer",
			})
			return
		}
		c.JSON(200, gin.H{
			"result": aInt + bInt,
		})
	})

	r.POST("/login", func(c *gin.Context) {
		var login loginUser
		if err := c.ShouldBindJSON(&login); err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		if login.Username == "giridhar" && login.Password == "secret" {
			c.JSON(200, gin.H{"message": "Welcome giridhar!!!"})
		} else {
			c.JSON(401, gin.H{"message": "Invalid credentials"})
			return
		}
	})

	r.POST("/create", func(c *gin.Context) {
		var req person
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		c.JSON(201, gin.H{
			"message" : fmt.Sprintf("Created %s aged %d!", req.Name, req.Age),
		})
	})
	r.Run(":8080")
}
