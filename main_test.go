package main

import "testing"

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
