package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	_ "modernc.org/sqlite"
)

var db *sql.DB

// --- Models ---
type Book struct {
	ID              int    `json:"id"`
	Title           string `json:"title"`
	TotalCopies     int    `json:"total_copies"`
	AvailableCopies int    `json:"available_copies"`
}

type CheckoutRequest struct {
	BookID    int `json:"book_id"`
	StudentID int `json:"student_id"`
}

type ReturnRequest struct {
	BookID    int `json:"book_id"`
	StudentID int `json:"student_id"`
}

type ReserveRequest struct {
	BookID    int `json:"book_id"`
	StudentID int `json:"student_id"`
}

// --- Initialization ---
func initDB() {
	var err error
	db, err = sql.Open("sqlite", "./library.db")
	if err != nil {
		log.Fatal(err)
	}

	// Create Database schema with book copies and checkout tracking
	schema := `
	CREATE TABLE IF NOT EXISTS books (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		total_copies INTEGER,
		available_copies INTEGER
	);
	CREATE TABLE IF NOT EXISTS checkouts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		book_id INTEGER,
		student_id INTEGER,
		checkout_date DATETIME,
		due_date DATETIME,
		return_date DATETIME,
		fine INTEGER DEFAULT 0
	);
	CREATE TABLE IF NOT EXISTS reservations (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		book_id INTEGER,
		student_id INTEGER,
		reservation_date DATETIME,
		status TEXT DEFAULT 'pending'
	);
	`
	_, err = db.Exec(schema)
	if err != nil {
		log.Fatal("Failed to create schema:", err)
	}
}

// --- Handlers ---

// POST /books: Librarians manage books and inventory
func addBookHandler(w http.ResponseWriter, r *http.Request) {
	var book Book
	json.NewDecoder(r.Body).Decode(&book)
	
	_, err := db.Exec("INSERT INTO books (title, total_copies, available_copies) VALUES (?, ?, ?)", 
		book.Title, book.TotalCopies, book.TotalCopies)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
	fmt.Fprintf(w, "Book added successfully")
}

// POST /checkout: Students check out books (handles concurrency)
func checkoutHandler(w http.ResponseWriter, r *http.Request) {
	var req CheckoutRequest
	json.NewDecoder(r.Body).Decode(&req)

	// Begin Transaction to prevent race conditions during concurrent checkouts
	tx, err := db.Begin()
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	var available int
	err = tx.QueryRow("SELECT available_copies FROM books WHERE id = ?", req.BookID).Scan(&available)
	
	if err != nil || available <= 0 {
		http.Error(w, "Book unavailable. Please reserve it.", http.StatusConflict)
		return
	}

	// Update inventory and track checkout
	_, err = tx.Exec("UPDATE books SET available_copies = available_copies - 1 WHERE id = ?", req.BookID)
	dueDate := time.Now().AddDate(0, 0, 14) // 14 days checkout period
	_, err = tx.Exec("INSERT INTO checkouts (book_id, student_id, checkout_date, due_date) VALUES (?, ?, ?, ?)", 
		req.BookID, req.StudentID, time.Now(), dueDate)

	tx.Commit()
	fmt.Fprintf(w, "Checkout successful. Due date: %s", dueDate.Format("2006-01-02"))
}

// POST /return: Students return books, calculates fines, and manages the reservation queue
func returnHandler(w http.ResponseWriter, r *http.Request) {
	var req ReturnRequest
	json.NewDecoder(r.Body).Decode(&req)

	tx, err := db.Begin()
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	// Step 1: Find the active checkout
	var checkoutID int
	var dueDate time.Time
	err = tx.QueryRow("SELECT id, due_date FROM checkouts WHERE book_id = ? AND student_id = ? AND return_date IS NULL", 
		req.BookID, req.StudentID).Scan(&checkoutID, &dueDate)
	if err != nil {
		http.Error(w, "No active checkout found for this book and student", http.StatusNotFound)
		return
	}

	// Step 2: Calculate fines for late returns (e.g., 10 units per day late)
	returnDate := time.Now()
	fine := 0
	if returnDate.After(dueDate) {
		daysLate := int(returnDate.Sub(dueDate).Hours() / 24)
		if daysLate > 0 {
			fine = daysLate * 10 
		}
	}

	// Step 3: Update checkout record
	_, err = tx.Exec("UPDATE checkouts SET return_date = ?, fine = ? WHERE id = ?", returnDate, fine, checkoutID)
	if err != nil {
		http.Error(w, "Failed to update checkout", http.StatusInternalServerError)
		return
	}

	// Step 4: Manage the reservation queue (FIFO)
	var reservationID int
	var resStudentID int
	err = tx.QueryRow("SELECT id, student_id FROM reservations WHERE book_id = ? AND status = 'pending' ORDER BY reservation_date ASC LIMIT 1", req.BookID).Scan(&reservationID, &resStudentID)

	if err == sql.ErrNoRows {
		// No one is waiting, return book to inventory
		_, err = tx.Exec("UPDATE books SET available_copies = available_copies + 1 WHERE id = ?", req.BookID)
	} else if err == nil {
		// Fulfill reservation: mark as allocated for the next student in queue
		_, err = tx.Exec("UPDATE reservations SET status = 'allocated' WHERE id = ?", reservationID)
	} else {
		http.Error(w, "Database error checking reservations", http.StatusInternalServerError)
		return
	}

	tx.Commit()
	fmt.Fprintf(w, "Book returned successfully. Fine incurred: %d", fine)
}

// POST /reserve: System handles reservations when books are unavailable
func reserveHandler(w http.ResponseWriter, r *http.Request) {
	var req ReserveRequest
	json.NewDecoder(r.Body).Decode(&req)

	tx, err := db.Begin()
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	// Check if book is actually unavailable
	var available int
	err = tx.QueryRow("SELECT available_copies FROM books WHERE id = ?", req.BookID).Scan(&available)
	if err != nil {
		http.Error(w, "Book not found", http.StatusNotFound)
		return
	}

	if available > 0 {
		http.Error(w, "Book is currently available for checkout. No need to reserve.", http.StatusBadRequest)
		return
	}

	// Add student to the reservation queue
	_, err = tx.Exec("INSERT INTO reservations (book_id, student_id, reservation_date, status) VALUES (?, ?, ?, 'pending')", 
		req.BookID, req.StudentID, time.Now())
	if err != nil {
		http.Error(w, "Failed to place reservation", http.StatusInternalServerError)
		return
	}

	tx.Commit()
	w.WriteHeader(http.StatusCreated)
	fmt.Fprintf(w, "Reservation placed successfully.")
}

func main() {
	initDB()
	
	http.HandleFunc("/books", addBookHandler)       // POST to add
	http.HandleFunc("/checkout", checkoutHandler)   // POST to checkout
	http.HandleFunc("/return", returnHandler)       // POST to return
	http.HandleFunc("/reserve", reserveHandler)     // POST to reserve
	
	fmt.Println("Library API running on port 8080...")
	log.Fatal(http.ListenAndServe(":8080", nil))
}