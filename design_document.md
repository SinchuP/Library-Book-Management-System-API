## Design Document: Concurrency and Queuing Strategy

### 1. Concurrent Checkout Handling
To prevent race conditions when multiple users attempt to check out the last available copy of a book simultaneously, the system relies on strict Database Transactions. 
When a checkout request is received, the API initiates a transaction. It checks if available copies are greater than zero. If so, it updates the inventory and inserts a checkout record before committing the transaction. Because these operations happen inside a single transaction block, SQLite locks the database, ensuring that concurrent requests are queued sequentially at the database level. This guarantees available copies never drop below zero.

### 2. Reservation Queue Management
When a book's copies reach zero, students must join a reservation queue, which operates on a First-In-First-Out (FIFO) methodology.
When a book is returned, the system automatically checks the reservations table for the oldest pending request for that specific book. If a reservation exists, the system immediately changes that reservation's status to allocated without returning the book to the general pool.