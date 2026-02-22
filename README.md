# Library Book Management System API

## Overview
This is a REST API for a library management system built using Go (Golang) and SQLite. It allows librarians to manage book inventory and allows students to check out, return, and reserve books.

## Implementation & Architecture
* Language: Go (Golang) using the standard net/http library.
* Database: SQLite (using modernc.org/sqlite for a pure-Go implementation without CGO dependencies). The database auto-generates a library.db file upon running.
* Design Pattern: The API uses standard HTTP handlers mapped to specific routes. Concurrency and data integrity are handled at the database level using strict SQL transactions to prevent race conditions during checkouts.

## Setup Instructions
1. Ensure Go is installed on your machine.
2. Clone this repository to your local machine.
3. Open a terminal in the project directory and run the following command to download dependencies:
   go mod tidy
4. Start the server by running:
   go run main.go
5. The server will start running on http://localhost:8080 and the SQLite database (library.db) will be created automatically.

## API Documentation

### 1. Add a Book (Librarian Role)
* Description: Adds a new book to the library inventory.
* Endpoint: POST /books
* Request Body:
    {
      "title": "The Go Programming Language",
      "total_copies": 2
    }
* Expected Response: 201 Created - "Book added successfully"

### 2. Check Out a Book (Student Role)
* Description: Allows a student to check out an available book for 14 days. If unavailable, it will prompt the user to reserve it.
* Endpoint: POST /checkout
* Request Body:
    {
      "book_id": 1,
      "student_id": 101
    }
* Expected Response: 200 OK - "Checkout successful. Due date: YYYY-MM-DD"

### 3. Return a Book (Student Role)
* Description: Returns a checked-out book, calculates late fines (10 units per day late), and automatically allocates the book to the next student in the reservation queue if one exists.
* Endpoint: POST /return
* Request Body:
    {
      "book_id": 1,
      "student_id": 101
    }
* Expected Response: 200 OK - "Book returned successfully. Fine incurred: 0"

### 4. Reserve a Book (Student Role)
* Description: Allows a student to join the reservation queue for a book that currently has zero available copies.
* Endpoint: POST /reserve
* Request Body:
    {
      "book_id": 1,
      "student_id": 102
    }
* Expected Response: 201 Created - "Reservation placed successfully."