package handler

import (
	"banking/db"
	"banking/utils"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type UserInput struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8"`
}

func (h *AccountHandler) Register(c *gin.Context){
	var req UserInput
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: err.Error(),
		})
		return
	}
	hashedbytes, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: err.Error(),
		})
		return
	}
	dbUser := db.User{
		Email: req.Email,
		Password: string(hashedbytes),
	}
	result := h.store.db.Create(&dbUser)
	if result.Error != nil{
		if errors.Is(result.Error, gorm.ErrDuplicatedKey) {
			c.JSON(http.StatusConflict, ErrorResponse{
				Error: "User already exists, please use login",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: result.Error.Error(),
		})
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"message": " User registered successfully",
	})
}

func (h *AccountHandler) Login(c *gin.Context){
	var req UserInput
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: err.Error(),
		})
		return
	}
	var dbUser db.User
	result := h.store.db.Find(&dbUser, "email = ?", req.Email)
	if result.Error != nil{
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: result.Error.Error(),
		})
		return
	}
	if result.RowsAffected == 0{
		c.JSON(http.StatusNotFound, ErrorResponse{
			Error: "User not found, please register",
		})
		return
	}
	err := bcrypt.CompareHashAndPassword([]byte(dbUser.Password),[]byte(req.Password)) 
	if err != nil {
		c.JSON(http.StatusUnauthorized, ErrorResponse{
			Error: "Invalid credentials",
		})
		return
	}
	userClaims := utils.Claims{
		UserID: dbUser.ID,
		Email: dbUser.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt: jwt.NewNumericDate(time.Now()),
			Issuer: "giridhar-bank",
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, userClaims)
	key := utils.GetSecretKey()
	tokenString, err := token.SignedString(key)
	if err != nil {
			c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"token": tokenString,
	})
}