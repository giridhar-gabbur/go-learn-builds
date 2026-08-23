package main

import (
	"banking/db"
	"banking/handler"
	"banking/middleware"
	"os"
	"log"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {

	godotenv.Load()

	dsn := os.Getenv("DATABASE_URL")
	database, err := db.Connect(dsn)
	if err != nil {
		log.Fatal(err)
	}
	database.AutoMigrate(&db.Account{}, &db.Transaction{}, &db.User{})

	client, err := db.ConnectRedis()
	if err != nil {
		log.Fatal(err)
	}

	r := gin.New()

	store := handler.NewAccountStore(database, client)
	handler := handler.NewAccountHandler(store)

	api := r.Group("/api")
	api.Use(middleware.Logger())
	{
		api.POST("/register", handler.Register)
		api.POST("/login", handler.Login)
		protected := api.Group("/")
		protected.Use(middleware.JWTAuth())
		{
			protected.GET("/accounts", handler.ListAllAccounts)
			protected.POST("/accounts", handler.CreateAccount)
			protected.GET("/accounts/:id", handler.GetAccount)
			protected.POST("/accounts/:id/deposit", handler.Deposit)
			protected.POST("/accounts/:id/withdraw", handler.Withdraw)
			protected.GET("/accounts/:id/history", handler.History)
			protected.POST("/transfer", handler.Transfer)
		}
	}
	r.Run(":8080")
}