package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	_ "modernc.org/sqlite"
)

const (
	storageDateLayout = "2006-01-02"
	displayDateLayout = "02-01-2006"
)

func toStorageDate(displayDate string) (string, error) {
	t, err := time.Parse(displayDateLayout, displayDate)
	if err != nil {
		return "", err
	}
	return t.Format(storageDateLayout), nil
}

func toDisplayDate(storageDate string) (string, error) {
	t, err := time.Parse(storageDateLayout, storageDate)
	if err != nil {
		return "", err
	}
	return t.Format(displayDateLayout), nil
}

type Expense struct {
	ID            int     `json:"id"`
	Amount        float64 `json:"amount"`
	Category      string  `json:"category"`
	Date          string  `json:"date"`
	PaymentMethod string  `json:"payment_method"`
	Comment       string  `json:"comment"`
}

type Summary struct {
	Total      float64            `json:"total"`
	ByCategory map[string]float64 `json:"by_category"`
}

var db *sql.DB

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

func buildFilter(r *http.Request) (string, []any) {
	condition := " WHERE 1=1"
	args := []any{}

	if category := r.URL.Query().Get("category"); category != "" {
		condition += " AND category = ?"
		args = append(args, category)
	}
	if from := r.URL.Query().Get("from"); from != "" {
		if storageFrom, err := toStorageDate(from); err == nil {
			condition += " AND date >= ?"
			args = append(args, storageFrom)
		}
	}
	if to := r.URL.Query().Get("to"); to != "" {
		if storageTo, err := toStorageDate(to); err == nil {
			condition += " AND date <= ?"
			args = append(args, storageTo)
		}
	}
	return condition, args
}

func getExpenses(w http.ResponseWriter, r *http.Request) {
	condition, args := buildFilter(r)
	query := "SELECT id, amount, category, date, payment_method, comment FROM expenses" + condition + " ORDER BY date DESC"

	rows, err := db.Query(query, args...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	expenses := []Expense{}
	for rows.Next() {
		var e Expense
		rows.Scan(&e.ID, &e.Amount, &e.Category, &e.Date, &e.PaymentMethod, &e.Comment)
		if displayDate, err := toDisplayDate(e.Date); err == nil {
			e.Date = displayDate
		}
		expenses = append(expenses, e)
	}
	json.NewEncoder(w).Encode(expenses)
}

func getSummary(w http.ResponseWriter, r *http.Request) {
	condition, args := buildFilter(r)
	query := "SELECT category, amount FROM expenses" + condition

	rows, err := db.Query(query, args...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	summary := Summary{ByCategory: map[string]float64{}}
	for rows.Next() {
		var category string
		var amount float64
		rows.Scan(&category, &amount)
		summary.Total += amount
		summary.ByCategory[category] += amount
	}
	json.NewEncoder(w).Encode(summary)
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
	storageDate, err := toStorageDate(e.Date)
	if err != nil {
		http.Error(w, "Неверный формат даты, используйте ДД-ММ-ГГГГ", http.StatusBadRequest)
		return
	}

	result, err := db.Exec("INSERT INTO expenses (amount, category, date, payment_method, comment) VALUES (?, ?, ?, ?, ?)",
		e.Amount, e.Category, storageDate, e.PaymentMethod, e.Comment)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	id, _ := result.LastInsertId()
	e.ID = int(id)

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(e)
}

func updateExpense(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.Error(w, "Некорректный id", http.StatusBadRequest)
		return
	}

	var e Expense
	if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
		http.Error(w, "Некорректный JSON", http.StatusBadRequest)
		return
	}
	if err := validateExpense(e); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	storageDate, err := toStorageDate(e.Date)
	if err != nil {
		http.Error(w, "Неверный формат даты, используйте ДД-ММ-ГГГГ", http.StatusBadRequest)
		return
	}

	result, err := db.Exec("UPDATE expenses SET amount = ?, category = ?, date = ?, payment_method = ?, comment = ? WHERE id = ?",
		e.Amount, e.Category, storageDate, e.PaymentMethod, e.Comment, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		http.Error(w, "Трата не найдена", http.StatusNotFound)
		return
	}

	e.ID = id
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
		payment_method TEXT NOT NULL,
		comment TEXT NOT NULL DEFAULT ''
	)`)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /expenses", getExpenses)
	mux.HandleFunc("POST /expenses", addExpense)
	mux.HandleFunc("PUT /expenses/{id}", updateExpense)
	mux.HandleFunc("DELETE /expenses/{id}", deleteExpense)
	mux.HandleFunc("GET /categories", getCategories)
	mux.HandleFunc("GET /summary", getSummary)

	fmt.Println("Сервер запущен: http://localhost:8080")
	http.ListenAndServe(":8080", mux)
}
