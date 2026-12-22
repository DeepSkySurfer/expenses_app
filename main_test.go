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

func TestValidateIncome(t *testing.T) {
	tests := []struct {
		name    string
		income  Income
		wantErr bool
	}{
		{"корректный приход", Income{Amount: 1000, Source: "Зарплата", PaymentMethod: "карта"}, false},
		{"отрицательная сумма", Income{Amount: -5, Source: "Зарплата", PaymentMethod: "карта"}, true},
		{"пустой источник", Income{Amount: 1000, Source: "", PaymentMethod: "карта"}, true},
		{"неверный способ оплаты", Income{Amount: 1000, Source: "Зарплата", PaymentMethod: "биткоин"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateIncome(tt.income)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateIncome() error = %v, хотели ошибку: %v", err, tt.wantErr)
			}
		})
	}
}

func TestBuildFilter(t *testing.T) {
	tests := []struct {
		name          string
		url           string
		fieldParam    string
		wantCondition string
		wantArgs      []any
	}{
		{
			name:          "без параметров",
			url:           "/expenses",
			fieldParam:    "category",
			wantCondition: " WHERE 1=1",
			wantArgs:      []any{},
		},
		{
			name:          "только категория",
			url:           "/expenses?category=Еда",
			fieldParam:    "category",
			wantCondition: " WHERE 1=1 AND category = ?",
			wantArgs:      []any{"Еда"},
		},
		{
			name:          "период дат",
			url:           "/expenses?from=01-12-2026&to=31-12-2026",
			fieldParam:    "category",
			wantCondition: " WHERE 1=1 AND date >= ? AND date <= ?",
			wantArgs:      []any{"2026-12-01", "2026-12-31"},
		},
		{
			name:          "источник прихода",
			url:           "/incomes?source=Зарплата",
			fieldParam:    "source",
			wantCondition: " WHERE 1=1 AND source = ?",
			wantArgs:      []any{"Зарплата"},
		},
		{
			name:          "способ оплаты",
			url:           "/expenses?payment_method=карта",
			fieldParam:    "category",
			wantCondition: " WHERE 1=1 AND payment_method = ?",
			wantArgs:      []any{"карта"},
		},
		{
			name:          "месяц и год вместо from/to",
			url:           "/expenses?month=12&year=2026",
			fieldParam:    "category",
			wantCondition: " WHERE 1=1 AND date >= ? AND date <= ?",
			wantArgs:      []any{"2026-12-01", "2026-12-31"},
		},
		{
			name:          "from/to приоритетнее month/year",
			url:           "/expenses?month=1&year=2000&from=01-12-2026&to=31-12-2026",
			fieldParam:    "category",
			wantCondition: " WHERE 1=1 AND date >= ? AND date <= ?",
			wantArgs:      []any{"2026-12-01", "2026-12-31"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.url, nil)
			condition, args := buildFilter(req, tt.fieldParam)

			if condition != tt.wantCondition {
				t.Errorf("condition = %q, хотели %q", condition, tt.wantCondition)
			}
			if !reflect.DeepEqual(args, tt.wantArgs) {
				t.Errorf("args = %v, хотели %v", args, tt.wantArgs)
			}
		})
	}
}
