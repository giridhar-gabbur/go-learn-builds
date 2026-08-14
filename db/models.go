package db

import "time"

type Account struct {
    ID        string    `gorm:"primaryKey"`
    Owner     string    `gorm:"not null"`
	UserID    uint
    Balance   float64   `gorm:"not null;default:0"`
    Closed    bool      `gorm:"default:false"`
    CreatedAt time.Time
	Transactions []Transaction `gorm:"foreignKey:AccountID"`
	User User `gorm:"foreignKey:UserID"`
}

type Transaction struct {
	ID uint `gorm:"primaryKey;autoIncrement"`
	AccountID string `gorm:"not null"`
	Type string `gorm:"not null"`
	Amount float64 `gorm:"not null"`
	Balance float64 `gorm:"not null"`
	CreatedAt time.Time
}

type User struct {
	ID uint `gorm:"primaryKey;autoIncrement"`
	Email string `gorm:"not null;unique"`
	Password string `gorm:"not null"`
	CreatedAt time.Time
	Accounts  []Account
}