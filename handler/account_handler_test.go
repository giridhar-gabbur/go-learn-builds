package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCreateAccount(t *testing.T){
	tests := []struct{
	name string
    body map[string]interface{}
    expectedStatus int
	} {
		{
			name: "happy path",
        	body: map[string]interface{}{
            "owner": "Giridhar",
            "initial_balance": 1000.00,
        	},
        	expectedStatus: http.StatusCreated,
		},
		{
			name: "empty owner",
			body: map[string]interface{}{
				"owner": "",
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name: "negative balance",
			body: map[string]interface{}{
				"owner":           "Giridhar",
				"initial_balance": -1000.00,
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name: "empty body",
			body: nil,
			expectedStatus: http.StatusBadRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := NewAccountStore()
			h := NewAccountHandler(store)

			var bodyReader *bytes.Buffer
			if tt.body != nil {
				jsonBytes, _ := json.Marshal(tt.body)
				bodyReader = bytes.NewBuffer(jsonBytes)
			} else {
				bodyReader = bytes.NewBuffer([]byte{})
			}

			req := httptest.NewRequest("POST", "/api/accounts", bodyReader)

			w := httptest.NewRecorder()
			c,_ := gin.CreateTestContext(w)
			c.Request = req

			h.CreateAccount(c)

			if w.Code != tt.expectedStatus {
				t.Errorf("[%s] expected status %d got %d", tt.name, tt.expectedStatus, w.Code)
			}
		})
	}
}