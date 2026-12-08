package main

import (
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestValidateExpense(t *testing.T) {
	tests := []struct {
		name    string
		expense Expense
		wantErr bool
	}{
		{"корректная трата", Expense{Amount: 100, Category: "Еда", PaymentMethod: "карта"}, false},
		{"отрицательная сумма", Expense{Amount: -5, Category: "Еда", PaymentMethod: "карта"}, true},
		{"пустая категория", Expense{Amount: 100, Category: "", PaymentMethod: "карта"}, true},
		{"неверный способ оплаты", Expense{Amount: 100, Category: "Еда", PaymentMethod: "биткоин"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateExpense(tt.expense)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateExpense() error = %v, хотели ошибку: %v", err, tt.wantErr)
			}
		})
	}
}

func TestBuildFilter(t *testing.T) {
	tests := []struct {
		name          string
		url           string
		wantCondition string
		wantArgs      []any
	}{
		{
			name:          "без параметров",
			url:           "/expenses",
			wantCondition: " WHERE 1=1",
			wantArgs:      []any{},
		},
		{
			name:          "только категория",
			url:           "/expenses?category=Еда",
			wantCondition: " WHERE 1=1 AND category = ?",
			wantArgs:      []any{"Еда"},
		},
		{
			name:          "период дат",
			url:           "/expenses?from=01-12-2026&to=31-12-2026",
			wantCondition: " WHERE 1=1 AND date >= ? AND date <= ?",
			wantArgs:      []any{"2026-12-01", "2026-12-31"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.url, nil)
			condition, args := buildFilter(req)

			if condition != tt.wantCondition {
				t.Errorf("condition = %q, хотели %q", condition, tt.wantCondition)
			}
			if !reflect.DeepEqual(args, tt.wantArgs) {
				t.Errorf("args = %v, хотели %v", args, tt.wantArgs)
			}
		})
	}
}
