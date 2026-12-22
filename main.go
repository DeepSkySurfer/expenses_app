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

type Income struct {
	ID            int     `json:"id"`
	Amount        float64 `json:"amount"`
	Date          string  `json:"date"`
	Source        string  `json:"source"`
	PaymentMethod string  `json:"payment_method"`
	Comment       string  `json:"comment"`
}

type Summary struct {
	Total      float64            `json:"total"`
	ByCategory map[string]float64 `json:"by_category"`
}

type PaymentBalance struct {
	TotalExpenses float64 `json:"total_expenses"`
	TotalIncomes  float64 `json:"total_incomes"`
	Balance       float64 `json:"balance"`
}

type Overview struct {
	TotalExpenses   float64                   `json:"total_expenses"`
	TotalIncomes    float64                   `json:"total_incomes"`
	Balance         float64                   `json:"balance"`
	ByPaymentMethod map[string]PaymentBalance `json:"by_payment_method"`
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

func validateIncome(i Income) error {
	if i.Amount <= 0 {
		return fmt.Errorf("сумма должна быть больше нуля")
	}
	if i.Source == "" {
		return fmt.Errorf("источник не может быть пустым")
	}
	if i.PaymentMethod != "наличные" && i.PaymentMethod != "карта" {
		return fmt.Errorf("способ оплаты должен быть «наличные» или «карта»")
	}
	return nil
}

// buildFilter собирает условие WHERE по query-параметрам.
// fieldParam — имя колонки/параметра для точного совпадения
// ("category" для трат, "source" для приходов); это значение
// задаём мы сами в коде, а не берём от клиента, так что
// опасности SQL-инъекции здесь нет.
//
// Поддерживаемые query-параметры:
//   - <fieldParam> (category/source) — точное совпадение
//   - payment_method — точное совпадение ("наличные" или "карта")
//   - from, to — диапазон дат в формате ДД-ММ-ГГГГ
//   - month, year — тот же диапазон дат, но одним месяцем целиком
//     (как у /overview); используется, только если from/to не заданы
func buildFilter(r *http.Request, fieldParam string) (string, []any) {
	condition := " WHERE 1=1"
	args := []any{}

	if value := r.URL.Query().Get(fieldParam); value != "" {
		condition += " AND " + fieldParam + " = ?"
		args = append(args, value)
	}

	if method := r.URL.Query().Get("payment_method"); method != "" {
		condition += " AND payment_method = ?"
		args = append(args, method)
	}

	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")

	// Удобный способ выбрать целый месяц без ручного подсчёта from/to:
	// ?month=12&year=2026 — так же, как у /overview.
	if from == "" && to == "" {
		monthStr := r.URL.Query().Get("month")
		yearStr := r.URL.Query().Get("year")
		if monthStr != "" && yearStr != "" {
			month, errM := strconv.Atoi(monthStr)
			year, errY := strconv.Atoi(yearStr)
			if errM == nil && errY == nil {
				start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
				end := start.AddDate(0, 1, -1)
				from = start.Format(displayDateLayout)
				to = end.Format(displayDateLayout)
			}
		}
	}

	if from != "" {
		if storageFrom, err := toStorageDate(from); err == nil {
			condition += " AND date >= ?"
			args = append(args, storageFrom)
		}
	}
	if to != "" {
		if storageTo, err := toStorageDate(to); err == nil {
			condition += " AND date <= ?"
			args = append(args, storageTo)
		}
	}
	return condition, args
}

// writeJSON выставляет корректный Content-Type перед отправкой JSON-ответа.
// Это нужно вызывать до w.WriteHeader(...), если код статуса отличается от 200.
func writeJSON(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
}

func getExpenses(w http.ResponseWriter, r *http.Request) {
	condition, args := buildFilter(r, "category")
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
	writeJSON(w)
	json.NewEncoder(w).Encode(expenses)
}

func getSummary(w http.ResponseWriter, r *http.Request) {
	condition, args := buildFilter(r, "category")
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
	writeJSON(w)
	json.NewEncoder(w).Encode(summary)
}

func getIncomes(w http.ResponseWriter, r *http.Request) {
	condition, args := buildFilter(r, "source")
	query := "SELECT id, amount, date, source, payment_method, comment FROM incomes" + condition + " ORDER BY date DESC"

	rows, err := db.Query(query, args...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	incomes := []Income{}
	for rows.Next() {
		var i Income
		rows.Scan(&i.ID, &i.Amount, &i.Date, &i.Source, &i.PaymentMethod, &i.Comment)
		if displayDate, err := toDisplayDate(i.Date); err == nil {
			i.Date = displayDate
		}
		incomes = append(incomes, i)
	}
	writeJSON(w)
	json.NewEncoder(w).Encode(incomes)
}

func getOverview(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	year := now.Year()
	month := int(now.Month())

	if y := r.URL.Query().Get("year"); y != "" {
		if parsed, err := strconv.Atoi(y); err == nil {
			year = parsed
		}
	}
	if m := r.URL.Query().Get("month"); m != "" {
		if parsed, err := strconv.Atoi(m); err == nil {
			month = parsed
		}
	}

	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, -1)

	startStr := start.Format(storageDateLayout)
	endStr := end.Format(storageDateLayout)

	overview := Overview{ByPaymentMethod: map[string]PaymentBalance{}}

	for _, method := range []string{"наличные", "карта"} {
		var totalExpenses, totalIncomes float64
		db.QueryRow("SELECT COALESCE(SUM(amount), 0) FROM expenses WHERE date >= ? AND date <= ? AND payment_method = ?",
			startStr, endStr, method).Scan(&totalExpenses)
		db.QueryRow("SELECT COALESCE(SUM(amount), 0) FROM incomes WHERE date >= ? AND date <= ? AND payment_method = ?",
			startStr, endStr, method).Scan(&totalIncomes)

		overview.ByPaymentMethod[method] = PaymentBalance{
			TotalExpenses: totalExpenses,
			TotalIncomes:  totalIncomes,
			Balance:       totalIncomes - totalExpenses,
		}

		overview.TotalExpenses += totalExpenses
		overview.TotalIncomes += totalIncomes
	}
	overview.Balance = overview.TotalIncomes - overview.TotalExpenses

	writeJSON(w)
	json.NewEncoder(w).Encode(overview)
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

	writeJSON(w)
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(e)
}

func addIncome(w http.ResponseWriter, r *http.Request) {
	var i Income
	if err := json.NewDecoder(r.Body).Decode(&i); err != nil {
		http.Error(w, "Некорректный JSON", http.StatusBadRequest)
		return
	}
	if err := validateIncome(i); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	storageDate, err := toStorageDate(i.Date)
	if err != nil {
		http.Error(w, "Неверный формат даты, используйте ДД-ММ-ГГГГ", http.StatusBadRequest)
		return
	}

	result, err := db.Exec("INSERT INTO incomes (amount, date, source, payment_method, comment) VALUES (?, ?, ?, ?, ?)",
		i.Amount, storageDate, i.Source, i.PaymentMethod, i.Comment)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	id, _ := result.LastInsertId()
	i.ID = int(id)

	writeJSON(w)
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(i)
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
	writeJSON(w)
	json.NewEncoder(w).Encode(e)
}

func updateIncome(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.Error(w, "Некорректный id", http.StatusBadRequest)
		return
	}

	var i Income
	if err := json.NewDecoder(r.Body).Decode(&i); err != nil {
		http.Error(w, "Некорректный JSON", http.StatusBadRequest)
		return
	}
	if err := validateIncome(i); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	storageDate, err := toStorageDate(i.Date)
	if err != nil {
		http.Error(w, "Неверный формат даты, используйте ДД-ММ-ГГГГ", http.StatusBadRequest)
		return
	}

	result, err := db.Exec("UPDATE incomes SET amount = ?, date = ?, source = ?, payment_method = ?, comment = ? WHERE id = ?",
		i.Amount, storageDate, i.Source, i.PaymentMethod, i.Comment, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		http.Error(w, "Приход не найден", http.StatusNotFound)
		return
	}

	i.ID = id
	writeJSON(w)
	json.NewEncoder(w).Encode(i)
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

func deleteIncome(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.Error(w, "Некорректный id", http.StatusBadRequest)
		return
	}
	db.Exec("DELETE FROM incomes WHERE id = ?", id)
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
	writeJSON(w)
	json.NewEncoder(w).Encode(categories)
}

func getSources(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT DISTINCT source FROM incomes ORDER BY source")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	sources := []string{}
	for rows.Next() {
		var s string
		rows.Scan(&s)
		sources = append(sources, s)
	}
	writeJSON(w)
	json.NewEncoder(w).Encode(sources)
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

	db.Exec(`CREATE TABLE IF NOT EXISTS incomes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		amount REAL NOT NULL,
		date TEXT NOT NULL,
		source TEXT NOT NULL,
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

	mux.HandleFunc("GET /incomes", getIncomes)
	mux.HandleFunc("POST /incomes", addIncome)
	mux.HandleFunc("PUT /incomes/{id}", updateIncome)
	mux.HandleFunc("DELETE /incomes/{id}", deleteIncome)
	mux.HandleFunc("GET /sources", getSources)

	mux.HandleFunc("GET /overview", getOverview)

	fmt.Println("Сервер слушает localhost:8080 (эндпоинты: /expenses, /incomes, /categories, /sources, /summary, /overview)")
	http.ListenAndServe(":8080", mux)
}
