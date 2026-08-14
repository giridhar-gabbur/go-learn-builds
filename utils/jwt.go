package utils

import (
	"os"

	"github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	UserID uint   `json:"user_id"`
	Email  string `json:"email"`
	jwt.RegisteredClaims
}

func GetSecretKey() []byte {
    return []byte(os.Getenv("JWT_SECRET"))
}
