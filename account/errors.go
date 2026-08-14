package account

import (
    "errors"
    "fmt"
)

var (
    ErrInsufficientFunds = errors.New("insufficient funds")
    ErrInvalidAmount     = errors.New("invalid amount")
    ErrAccountClosed     = errors.New("account is closed")
    ErrAccountNotFound = errors.New("account not found")
    ErrInternalError     = errors.New("internal error")
    ErrSameAccount = errors.New("sender and receiver accounts cannot be the same")
)

type TransactionError struct {
    Type   string
    Amount float64
    Reason error
}

func (e TransactionError) Error() string {
    return fmt.Sprintf("transaction '%s' | amount: %.2f | reason: %v",
        e.Type, e.Amount, e.Reason)
}

func (e TransactionError) Unwrap() error {
    return e.Reason
}