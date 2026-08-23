package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
	"log"

	"banking/account"
	"banking/db"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type AccountStore struct {
	db *gorm.DB
	redis *redis.Client
}

func NewAccountStore(db *gorm.DB, redis *redis.Client) *AccountStore {
	return &AccountStore{
		db: db,
		redis: redis,
	}
}

type AccountHandler struct {
	store *AccountStore
}

func NewAccountHandler(store *AccountStore) *AccountHandler {
	return &AccountHandler{store: store}
}

type CreateAccountRequest struct {
	Owner string `json:"owner" binding:"required"`
	InitialBalance float64 `json:"initial_balance" binding:"gte=0"`
}

type AccountResponse struct {
	ID string `json:"id"`
	Owner string `json:"owner"`
	Balance float64 `json:"balance"`
}

type HistoryResponse struct {
	ID string `json:"id"`
	Owner string `json:"owner"`
	History []string `json:"history"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

type DepositRequest struct {
	Amount float64 `json:"amount" binding:"required,gte=0"`
}

type WithdrawRequest struct {
	Amount float64 `json:"amount" binding:"required,gte=0"`
}

type TransferRequest struct {
	Amount float64 `json:"amount" binding:"required,gt=0"`
	SenderAccID string `json:"sender_acc_id" binding:"required"`
	ReceiverAccID string `json:"receiver_acc_id" binding:"required"`
}

type TransferResponse struct {
	Status string `json:"status"`
	SenderBalance float64 `json:"sender_balance"`
}

type CachedAccount struct {
	ID      string  `json:"id"`
    Owner   string  `json:"owner"`
    Balance float64 `json:"balance"`
    UserID  uint    `json:"user_id"`
}

func (h *AccountHandler) CreateAccount(c *gin.Context) {
	var req CreateAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil{
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: err.Error(),
		})
		return
	}

	userID := c.MustGet("userID").(uint)

	dbAccount := db.Account{
		ID: fmt.Sprintf("acc_%s_%d", req.Owner, time.Now().UnixNano()),
		Owner:   req.Owner,
		Balance: req.InitialBalance,
		Closed:  false,
		UserID: userID,
	}

	if result := h.store.db.Create(&dbAccount); result.Error != nil{
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: fmt.Sprintf("Failed to create a new account with ID: %s", dbAccount.ID),
		})
		return
	}

	c.JSON(http.StatusCreated, AccountResponse{
		ID: dbAccount.ID,
		Owner: dbAccount.Owner,
		Balance: dbAccount.Balance,
	})
}

func (h *AccountHandler) GetAccount(c *gin.Context){
	
	id := c.Param("id")
	var dbAccount db.Account
	userID := c.MustGet("userID").(uint)
	val, err := h.store.redis.Get(c.Request.Context(), "account:"+id).Result()
	if err != nil && err != redis.Nil {
		log.Println("Redis error:", err)
	}
	if err == redis.Nil {
		result := h.store.db.First(&dbAccount, "id = ?", id)
		if result.Error != nil {
			if errors.Is(result.Error, gorm.ErrRecordNotFound){
				c.JSON(http.StatusNotFound, ErrorResponse{
					Error: fmt.Sprintf("No account exists with ID: %s", id),
				})
				return
			} else {
				c.JSON(http.StatusInternalServerError, ErrorResponse{
					Error: fmt.Sprintf("%v",result.Error),
				})
				return
			}
		}
		if dbAccount.UserID != userID {
			c.JSON(http.StatusForbidden, ErrorResponse{
				Error: "You don't have access to this account",
			})
			return
		}
		jsonData, err := json.Marshal(CachedAccount{
			ID: dbAccount.ID,
			Owner: dbAccount.Owner,
			Balance: dbAccount.Balance,
			UserID: dbAccount.UserID,
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, ErrorResponse{
					Error: fmt.Sprintf("%v",result.Error),
				})
			return
		}
		h.store.redis.Set(c.Request.Context(), "account:"+id, jsonData, 5*time.Minute)

		c.JSON(http.StatusOK, AccountResponse{
			ID: dbAccount.ID,
			Owner: dbAccount.Owner,
			Balance: dbAccount.Balance,
		})
	} else {
		var cached CachedAccount
		if err := json.Unmarshal([]byte(val), &cached); err != nil {
			log.Println("Unmarshal error:", err)
		}
		if cached.UserID != userID {
			c.JSON(http.StatusForbidden, ErrorResponse{
				Error: "You don't have access to this account",
			})
			return
    	}
		c.JSON(http.StatusOK, AccountResponse{
			ID:      cached.ID,
    		Owner:   cached.Owner,
    		Balance: cached.Balance,
		})
	}
}

func depositTx(tx *gorm.DB, account *db.Account, amount float64) error {
	if err := tx.Model(&account).Update("balance", gorm.Expr("balance + ?", amount)).Error; err != nil {
			return fmt.Errorf("Failed to update balance: %v", err)
		}
		var currentAccount db.Account
    	if err := tx.First(&currentAccount, "id = ?", account.ID).Error; err != nil {
        	return fmt.Errorf("failed to refresh account balance: %v", err)
    	}
		txn := db.Transaction{
			AccountID: account.ID,
			Type: "Deposit",
			Amount: amount,
			Balance: currentAccount.Balance,
		}
		if err := tx.Create(&txn).Error; err != nil{
			return err
		}
		return nil
}

func (s *AccountStore) Deposit(id string, amount float64) (db.Account, error){

	var dbAccount db.Account
	result := s.db.Limit(1).Find(&dbAccount, "id = ?", id)

	if result.RowsAffected == 0 {
		return db.Account{}, account.ErrAccountNotFound
	}
	
	if dbAccount.Closed {
		return db.Account{}, account.ErrAccountClosed
	}
	err := s.db.Transaction(func(tx *gorm.DB) error{
		return depositTx(tx, &dbAccount, amount)
	})
	if err != nil {
		return db.Account{}, account.ErrInternalError
	}
	s.db.First(&dbAccount, "id = ?", id)
	return dbAccount, nil
}

func (h *AccountHandler) Deposit(c *gin.Context){
	var req DepositRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: err.Error(),
		})
		return
	}
	id := c.Param("id")

	var dbAccountCheck db.Account

	result := h.store.db.First(&dbAccountCheck, "id = ?", id)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, ErrorResponse{
				Error: fmt.Sprintf("No account exists with ID: %s", id),
			})
		} else {
			c.JSON(http.StatusInternalServerError, ErrorResponse{
				Error: result.Error.Error(),
			})
		}
		return
	}

	userID := c.MustGet("userID").(uint)
	if dbAccountCheck.UserID != userID {
		c.JSON(http.StatusForbidden, ErrorResponse{
			Error: "You don't have access to this account",
		})
		return
	}

	dbAccount, err := h.store.Deposit(id, req.Amount)

	if err != nil {
		switch {
		case errors.Is(err, account.ErrAccountNotFound):
			c.JSON(http.StatusNotFound, ErrorResponse{Error: err.Error()})
		case errors.Is(err, account.ErrAccountClosed):
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		case errors.Is(err, account.ErrInsufficientFunds):
			c.JSON(http.StatusUnprocessableEntity, ErrorResponse{Error: err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error()})
		}
    	return
	}

	if _, err := h.store.redis.Del(c.Request.Context(), "account:"+id).Result(); err != nil {
		log.Println("Redis error:", err)
	}

	c.JSON(http.StatusOK, AccountResponse{
		ID: dbAccount.ID,
		Owner: dbAccount.Owner,
		Balance: dbAccount.Balance,
	})
}

func withdrawTx(tx *gorm.DB, account *db.Account, amount float64) error {
	if err := tx.Model(&account).Update("balance", gorm.Expr("balance - ?", amount)).Error; err != nil {
			return fmt.Errorf("Failed to update balance: %v", err)
		}
		var currentAccount db.Account
    	if err := tx.First(&currentAccount, "id = ?", account.ID).Error; err != nil {
        	return fmt.Errorf("failed to refresh account balance: %v", err)
    	}
		txn := db.Transaction{
			AccountID: account.ID,
			Type: "Withdrawal",
			Amount: amount,
			Balance: currentAccount.Balance,
		}
		if err := tx.Create(&txn).Error; err != nil{
			return err
		}
		return nil
}

func (s *AccountStore) Withdraw(id string, amount float64) (db.Account, error){

	var dbAccount db.Account
	result := s.db.Limit(1).Find(&dbAccount, "id = ?", id)

	if result.RowsAffected == 0 {
		return db.Account{}, account.ErrAccountNotFound
	}
	
	if dbAccount.Closed {
		return db.Account{}, account.ErrAccountClosed
	}
	if dbAccount.Balance < amount {
		return db.Account{}, account.ErrInsufficientFunds
	}
	err := s.db.Transaction(func(tx *gorm.DB) error{
		return withdrawTx(tx, &dbAccount, amount)
	})
	if err != nil {
		return db.Account{}, account.ErrInternalError
	}
	s.db.First(&dbAccount, "id = ?", id)
	return dbAccount, nil
}

func (h *AccountHandler) Withdraw(c *gin.Context){
	var req WithdrawRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: err.Error(),
		})
		return
	}
	id := c.Param("id")

	var dbAccountCheck db.Account
	result := h.store.db.First(&dbAccountCheck, "id = ?", id)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, ErrorResponse{
				Error: fmt.Sprintf("No account exists with ID: %s", id),
			})
		} else {
			c.JSON(http.StatusInternalServerError, ErrorResponse{
				Error: result.Error.Error(),
			})
		}
		return
	}
	userID := c.MustGet("userID").(uint)
	if dbAccountCheck.UserID != userID {
		c.JSON(http.StatusForbidden, ErrorResponse{
			Error: "You don't have access to this account",
		})
		return
	}
	
	dbAccount, err := h.store.Withdraw(id, req.Amount)

	if err != nil {
		switch {
		case errors.Is(err, account.ErrAccountNotFound):
			c.JSON(http.StatusNotFound, ErrorResponse{Error: err.Error()})
		case errors.Is(err, account.ErrAccountClosed):
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		case errors.Is(err, account.ErrInsufficientFunds):
			c.JSON(http.StatusUnprocessableEntity, ErrorResponse{Error: err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error()})
		}
			return
	}

	if _, err := h.store.redis.Del(c.Request.Context(), "account:"+id).Result(); err != nil {
		log.Println("Redis error:", err)
	}

	c.JSON(http.StatusOK, AccountResponse{
		ID: dbAccount.ID,
		Owner: dbAccount.Owner,
		Balance: dbAccount.Balance,
	})
}

func (s *AccountStore) Transfer(fromID string, toID string, amount float64) (db.Account, error) {

	if fromID == toID {
		return db.Account{}, account.ErrSameAccount
	}

	var dbAccount1, dbAccount2 db.Account
	result1 := s.db.Limit(1).Find(&dbAccount1, "id = ?", fromID)
	result2 := s.db.Limit(1).Find(&dbAccount2, "id = ?", toID)

	if result1.RowsAffected == 0 {
    	return db.Account{}, fmt.Errorf("sender %w", account.ErrAccountNotFound)
	}
	if result2.RowsAffected == 0 {
		return db.Account{}, fmt.Errorf("receiver %w", account.ErrAccountNotFound)
	}

	
	if dbAccount1.Closed || dbAccount2.Closed {
		return db.Account{}, account.ErrAccountClosed
	}
	if dbAccount1.Balance < amount {
		return db.Account{}, account.ErrInsufficientFunds
	}

	err := s.db.Transaction(func(tx *gorm.DB) error{
		if err := withdrawTx(tx, &dbAccount1, amount); err != nil {
			return account.ErrInternalError
		}
		if err := depositTx(tx, &dbAccount2, amount); err != nil {
			return account.ErrInternalError
		}
		return nil
	})

	if err != nil {
		return db.Account{}, account.ErrInternalError
	}
	s.db.First(&dbAccount1, "id = ?", fromID)
	return dbAccount1, nil
}

func (h *AccountHandler) Transfer(c *gin.Context){
	var req TransferRequest
	if err := c.ShouldBindJSON(&req); err != nil{
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: err.Error(),
		})
		return
	}
	var dbAccountCheck db.Account

	result := h.store.db.First(&dbAccountCheck, "id = ?", req.SenderAccID)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, ErrorResponse{
				Error: fmt.Sprintf("No account exists with ID: %s", req.SenderAccID),
			})
		} else {
			c.JSON(http.StatusInternalServerError, ErrorResponse{
				Error: result.Error.Error(),
			})
		}
		return
	}

	userID := c.MustGet("userID").(uint)
	if dbAccountCheck.UserID != userID {
		c.JSON(http.StatusForbidden, ErrorResponse{
			Error: "You don't have access to this account",
		})
		return
	}

	dbAccount, err := h.store.Transfer(req.SenderAccID, req.ReceiverAccID, req.Amount)

	  if err != nil {
        switch {
        case errors.Is(err, account.ErrSameAccount):
            c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
        case errors.Is(err, account.ErrAccountNotFound):
            c.JSON(http.StatusNotFound, ErrorResponse{Error: err.Error()})
        case errors.Is(err, account.ErrAccountClosed):
            c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
        case errors.Is(err, account.ErrInsufficientFunds):
            c.JSON(http.StatusUnprocessableEntity, ErrorResponse{Error: err.Error()})
        default:
            c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error()})
        }
        return
    }

	if _, err := h.store.redis.Del(c.Request.Context(), "account:"+req.SenderAccID).Result(); err != nil {
		log.Println("Redis error:", err)
	}
	if _, err := h.store.redis.Del(c.Request.Context(), "account:"+req.ReceiverAccID).Result(); err != nil {
		log.Println("Redis error:", err)
	}
	
	c.JSON(http.StatusOK, TransferResponse{
		Status: "Transfer successful",
		SenderBalance: dbAccount.Balance,
	})
}

func (h *AccountHandler) History(c *gin.Context) {
	id := c.Param("id")
	var history []db.Transaction
	var dbAccount db.Account

	if result := h.store.db.First(&dbAccount, "id = ?", id); result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, ErrorResponse{
				Error: "Account not found",
			})
			return
		} else {
			c.JSON(http.StatusInternalServerError, ErrorResponse{
				Error: result.Error.Error(),
			})
			return
		}
	}
	userID := c.MustGet("userID").(uint)
	
	if dbAccount.UserID != userID {
		c.JSON(http.StatusForbidden, ErrorResponse{
			Error: "You don't have access to this account",
		})
		return
	}
	result := h.store.db.Where("account_id = ?", id).Order("id desc").Find(&history)

	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to retrieve transaction history",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"transactions": history,
	})
}

func (h *AccountHandler) ListAllAccounts(c *gin.Context){

	var accs []db.Account
	userID := c.MustGet("userID").(uint)
	result := h.store.db.Where("user_id = ?", userID).Order("id desc").Find(&accs)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to retrieve list of accounts",
		})
		return
	}

	var response []AccountResponse
	for _, acc := range accs{
		response = append(response, AccountResponse{
			ID: acc.ID,
			Owner: acc.Owner,
			Balance: acc.Balance,
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"Accounts": response,
	})
}
