package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	_ "modernc.org/sqlite"
)

type Expense struct {
	ID            int     `json:"id"`
	Amount        float64 `json:"amount"`
	Category      string  `json:"category"`
	Date          string  `json:"date"`
	PaymentMethod string  `json:"payment_method"`
}

var db *sql.DB

func getExpenses(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT id, amount, category, date, payment_method FROM expenses ORDER BY date DESC")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	expenses := []Expense{}
	for rows.Next() {
		var e Expense
		rows.Scan(&e.ID, &e.Amount, &e.Category, &e.Date, &e.PaymentMethod)
		expenses = append(expenses, e)
	}
	json.NewEncoder(w).Encode(expenses)
}

func validateExpense(e Expense) error {
	if e.Amount <= 0 {
		return fmt.Errorf("сумма должна быть больше нуля")
	}
	if e.Category == "" {
		return fmt.Errorf("категория не может быть пустой")
	}
	if e.PaymentMethod != "наличные" && e.PaymentMethod != "карта" {
		return fmt.Errorf("способ оплаты должен быть «наличные» или «карта»")
	}
	return nil
}

func addExpense(w http.ResponseWriter, r *http.Request) {
	var e Expense
	if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
		http.Error(w, "Некорректный JSON", http.StatusBadRequest)
		return
	}
	if err := validateExpense(e); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	result, err := db.Exec("INSERT INTO expenses (amount, category, date, payment_method) VALUES (?, ?, ?, ?)",
		e.Amount, e.Category, e.Date, e.PaymentMethod)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	id, _ := result.LastInsertId()
	e.ID = int(id)

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(e)
}

func deleteExpense(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.Error(w, "Некорректный id", http.StatusBadRequest)
		return
	}
	db.Exec("DELETE FROM expenses WHERE id = ?", id)
	w.WriteHeader(http.StatusNoContent)
}

func getCategories(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT DISTINCT category FROM expenses ORDER BY category")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	categories := []string{}
	for rows.Next() {
		var c string
		rows.Scan(&c)
		categories = append(categories, c)
	}
	json.NewEncoder(w).Encode(categories)
}

func main() {
	var err error
	db, err = sql.Open("sqlite", "expenses.db")
	if err != nil {
		panic(err)
	}
	defer db.Close()

	db.Exec(`CREATE TABLE IF NOT EXISTS expenses (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		amount REAL NOT NULL,
		category TEXT NOT NULL,
		date TEXT NOT NULL,
		payment_method TEXT NOT NULL
	)`)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /expenses", getExpenses)
	mux.HandleFunc("POST /expenses", addExpense)
	mux.HandleFunc("DELETE /expenses/{id}", deleteExpense)
	mux.HandleFunc("GET /categories", getCategories)

	fmt.Println("Сервер запущен: http://localhost:8080")
	http.ListenAndServe(":8080", mux)
}
