package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/mux"
)

// Database models (using in-memory storage)
type Product struct {
	ID          uint      `json:"id"`
	Name        string    `json:"name"`
	Barcode     string    `json:"barcode"`
	Price       float64   `json:"price"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Inventory struct {
	ID          uint       `json:"id"`
	ProductID   uint       `json:"product_id"`
	Product     *Product   `json:"product,omitempty"`
	BranchID    uint       `json:"branch_id"`
	Branch      *Branch    `json:"branch,omitempty"`
	Quantity    int        `json:"quantity"`
	MinStock    int        `json:"min_stock"`
	BatchNumber string     `json:"batch_number"`
	ExpiryDate  *time.Time `json:"expiry_date"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type Branch struct {
	ID        uint      `json:"id"`
	Name      string    `json:"name"`
	Address   string    `json:"address"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Sale struct {
	ID            uint       `json:"id"`
	ReceiptNumber string     `json:"receipt_number"`
	BranchID      uint       `json:"branch_id"`
	Branch        *Branch    `json:"branch,omitempty"`
	TotalAmount   float64    `json:"total_amount"`
	PaymentMethod string     `json:"payment_method"` // cash, card, mobile_money
	Status        string     `json:"status"`         // completed, cancelled
	SaleItems     []SaleItem `json:"sale_items"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type SaleItem struct {
	ID        uint     `json:"id"`
	SaleID    uint     `json:"sale_id"`
	ProductID uint     `json:"product_id"`
	Product   *Product `json:"product,omitempty"`
	Quantity  int      `json:"quantity"`
	UnitPrice float64  `json:"unit_price"`
	Subtotal  float64  `json:"subtotal"`
}

type StockTransfer struct {
	ID             uint      `json:"id"`
	ProductID      uint      `json:"product_id"`
	Product        *Product  `json:"product,omitempty"`
	FromBranchID   uint      `json:"from_branch_id"`
	FromBranch     *Branch   `json:"from_branch,omitempty"`
	ToBranchID     uint      `json:"to_branch_id"`
	ToBranch       *Branch   `json:"to_branch,omitempty"`
	Quantity       int       `json:"quantity"`
	TransferReason string    `json:"transfer_reason"`
	Status         string    `json:"status"` // pending, completed, cancelled
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Request/Response DTOs
type CreateProductRequest struct {
	Name        string  `json:"name"`
	Barcode     string  `json:"barcode"`
	Price       float64 `json:"price"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
}

type AddInventoryRequest struct {
	ProductID   uint       `json:"product_id"`
	BranchID    uint       `json:"branch_id"`
	Quantity    int        `json:"quantity"`
	MinStock    int        `json:"min_stock"`
	BatchNumber string     `json:"batch_number"`
	ExpiryDate  *time.Time `json:"expiry_date"`
}

type CreateSaleRequest struct {
	BranchID      uint                    `json:"branch_id"`
	PaymentMethod string                  `json:"payment_method"`
	Items         []CreateSaleItemRequest `json:"items"`
}

type CreateSaleItemRequest struct {
	ProductID uint `json:"product_id"`
	Quantity  int  `json:"quantity"`
}

type StockTransferRequest struct {
	ProductID      uint   `json:"product_id"`
	FromBranchID   uint   `json:"from_branch_id"`
	ToBranchID     uint   `json:"to_branch_id"`
	Quantity       int    `json:"quantity"`
	TransferReason string `json:"transfer_reason"`
}

type Receipt struct {
	Sale         Sale          `json:"sale"`
	BranchInfo   Branch        `json:"branch_info"`
	PrintedAt    time.Time     `json:"printed_at"`
	ReceiptItems []ReceiptItem `json:"receipt_items"`
}

type ReceiptItem struct {
	ProductName string  `json:"product_name"`
	Quantity    int     `json:"quantity"`
	UnitPrice   float64 `json:"unit_price"`
	Subtotal    float64 `json:"subtotal"`
}

type LowStockAlert struct {
	ProductID    uint   `json:"product_id"`
	ProductName  string `json:"product_name"`
	BranchID     uint   `json:"branch_id"`
	BranchName   string `json:"branch_name"`
	CurrentStock int    `json:"current_stock"`
	MinStock     int    `json:"min_stock"`
}

// In-memory database storage
type Database struct {
	Products       map[uint]*Product       `json:"products"`
	Inventory      map[uint]*Inventory     `json:"inventory"`
	Branches       map[uint]*Branch        `json:"branches"`
	Sales          map[uint]*Sale          `json:"sales"`
	SaleItems      map[uint]*SaleItem      `json:"sale_items"`
	StockTransfers map[uint]*StockTransfer `json:"stock_transfers"`

	// Auto-increment counters
	ProductCounter       uint `json:"product_counter"`
	InventoryCounter     uint `json:"inventory_counter"`
	BranchCounter        uint `json:"branch_counter"`
	SaleCounter          uint `json:"sale_counter"`
	SaleItemCounter      uint `json:"sale_item_counter"`
	StockTransferCounter uint `json:"stock_transfer_counter"`

	// Thread safety
	mutex sync.RWMutex
}

// Global database instance

var db *Database

// Initialize in-memory database
func initDatabase() {
	db = &Database{
		Products:       make(map[uint]*Product),
		Inventory:      make(map[uint]*Inventory),
		Branches:       make(map[uint]*Branch),
		Sales:          make(map[uint]*Sale),
		SaleItems:      make(map[uint]*SaleItem),
		StockTransfers: make(map[uint]*StockTransfer),
	}

	// Create default branch
	defaultBranch := &Branch{
		ID:        1,
		Name:      "Main Branch",
		Address:   "123 Main Street",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	db.Branches[1] = defaultBranch
	db.BranchCounter = 1

	log.Println("In-memory database initialized with default branch")
}

// Helper functions for database operations
func (d *Database) getNextProductID() uint {
	d.ProductCounter++
	return d.ProductCounter
}

func (d *Database) getNextInventoryID() uint {
	d.InventoryCounter++
	return d.InventoryCounter
}

func (d *Database) getNextBranchID() uint {
	d.BranchCounter++
	return d.BranchCounter
}

func (d *Database) getNextSaleID() uint {
	d.SaleCounter++
	return d.SaleCounter
}

func (d *Database) getNextSaleItemID() uint {
	d.SaleItemCounter++
	return d.SaleItemCounter
}

func (d *Database) getNextStockTransferID() uint {
	d.StockTransferCounter++
	return d.StockTransferCounter
}

func (d *Database) findProductByBarcode(barcode string) *Product {
	for _, product := range d.Products {
		if product.Barcode == barcode {
			return product
		}
	}
	return nil
}

func (d *Database) findInventoryByProductAndBranch(productID, branchID uint) *Inventory {
	for _, inv := range d.Inventory {
		if inv.ProductID == productID && inv.BranchID == branchID {
			return inv
		}
	}
	return nil
}

func (d *Database) findInventoryByProductBranchAndBatch(productID, branchID uint, batchNumber string) *Inventory {
	for _, inv := range d.Inventory {
		if inv.ProductID == productID && inv.BranchID == branchID && inv.BatchNumber == batchNumber {
			return inv
		}
	}
	return nil
}

// Generate unique receipt number
func generateReceiptNumber() string {
	timestamp := time.Now().Format("20060102150405")
	return fmt.Sprintf("RCP-%s", timestamp)
}

// Product handlers
func createProduct(w http.ResponseWriter, r *http.Request) {
	var req CreateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	db.mutex.Lock()
	defer db.mutex.Unlock()

	// Check if barcode already exists
	if db.findProductByBarcode(req.Barcode) != nil {
		http.Error(w, "Product with this barcode already exists", http.StatusConflict)
		return
	}

	product := &Product{
		ID:          db.getNextProductID(),
		Name:        req.Name,
		Barcode:     req.Barcode,
		Price:       req.Price,
		Category:    req.Category,
		Description: req.Description,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	db.Products[product.ID] = product

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(product)
}

func searchProducts(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	barcode := r.URL.Query().Get("barcode")
	category := r.URL.Query().Get("category")

	db.mutex.RLock()
	defer db.mutex.RUnlock()

	var products []*Product

	for _, product := range db.Products {
		match := true

		if barcode != "" {
			match = product.Barcode == barcode
		} else if query != "" {
			match = strings.Contains(strings.ToLower(product.Name), strings.ToLower(query)) ||
				strings.Contains(strings.ToLower(product.Description), strings.ToLower(query))
		}

		if category != "" && product.Category != category {
			match = false
		}

		if match {
			products = append(products, product)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(products)
}

func getProducts(w http.ResponseWriter, r *http.Request) {
	db.mutex.RLock()
	defer db.mutex.RUnlock()

	var products []*Product
	for _, product := range db.Products {
		products = append(products, product)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(products)
}

// Inventory handlers
func addInventory(w http.ResponseWriter, r *http.Request) {
	var req AddInventoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	db.mutex.Lock()
	defer db.mutex.Unlock()

	// Check if product exists
	product, exists := db.Products[req.ProductID]
	if !exists {
		http.Error(w, "Product not found", http.StatusNotFound)
		return
	}

	// Check if branch exists
	branch, exists := db.Branches[req.BranchID]
	if !exists {
		http.Error(w, "Branch not found", http.StatusNotFound)
		return
	}

	// Check if inventory record already exists
	existingInventory := db.findInventoryByProductBranchAndBatch(req.ProductID, req.BranchID, req.BatchNumber)
	if existingInventory != nil {
		// Update existing inventory
		existingInventory.Quantity += req.Quantity
		existingInventory.UpdatedAt = time.Now()
		existingInventory.Product = product
		existingInventory.Branch = branch

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(existingInventory)
		return
	}

	// Create new inventory record
	inventory := &Inventory{
		ID:          db.getNextInventoryID(),
		ProductID:   req.ProductID,
		Product:     product,
		BranchID:    req.BranchID,
		Branch:      branch,
		Quantity:    req.Quantity,
		MinStock:    req.MinStock,
		BatchNumber: req.BatchNumber,
		ExpiryDate:  req.ExpiryDate,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	db.Inventory[inventory.ID] = inventory

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(inventory)
}

func getInventory(w http.ResponseWriter, r *http.Request) {
	branchIDStr := r.URL.Query().Get("branch_id")

	db.mutex.RLock()
	defer db.mutex.RUnlock()

	var inventory []*Inventory
	for _, inv := range db.Inventory {
		if branchIDStr != "" {
			branchID, err := strconv.Atoi(branchIDStr)
			if err != nil || inv.BranchID != uint(branchID) {
				continue
			}
		}

		// Populate related data
		inv.Product = db.Products[inv.ProductID]
		inv.Branch = db.Branches[inv.BranchID]
		inventory = append(inventory, inv)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(inventory)
}

func getLowStockAlerts(w http.ResponseWriter, r *http.Request) {
	db.mutex.RLock()
	defer db.mutex.RUnlock()

	var alerts []LowStockAlert

	for _, inv := range db.Inventory {
		if inv.Quantity <= inv.MinStock {
			product := db.Products[inv.ProductID]
			branch := db.Branches[inv.BranchID]

			alert := LowStockAlert{
				ProductID:    inv.ProductID,
				ProductName:  product.Name,
				BranchID:     inv.BranchID,
				BranchName:   branch.Name,
				CurrentStock: inv.Quantity,
				MinStock:     inv.MinStock,
			}
			alerts = append(alerts, alert)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(alerts)
}

// Sales handlers
func createSale(w http.ResponseWriter, r *http.Request) {
	var req CreateSaleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	db.mutex.Lock()
	defer db.mutex.Unlock()

	// Check if branch exists
	branch, exists := db.Branches[req.BranchID]
	if !exists {
		http.Error(w, "Branch not found", http.StatusNotFound)
		return
	}

	// Create sale
	sale := &Sale{
		ID:            db.getNextSaleID(),
		ReceiptNumber: generateReceiptNumber(),
		BranchID:      req.BranchID,
		Branch:        branch,
		PaymentMethod: req.PaymentMethod,
		Status:        "completed",
		CreatedAt:     time.Now(),
		UpdatedAt:     time.Now(),
	}

	var totalAmount float64
	var saleItems []SaleItem

	// Process each item
	for _, item := range req.Items {
		// Get product
		product, exists := db.Products[item.ProductID]
		if !exists {
			http.Error(w, fmt.Sprintf("Product %d not found", item.ProductID), http.StatusNotFound)
			return
		}

		// Check inventory availability
		inventory := db.findInventoryByProductAndBranch(item.ProductID, req.BranchID)
		if inventory == nil {
			http.Error(w, fmt.Sprintf("No inventory found for product %s", product.Name), http.StatusBadRequest)
			return
		}

		if inventory.Quantity < item.Quantity {
			http.Error(w, fmt.Sprintf("Insufficient stock for product %s. Available: %d, Requested: %d",
				product.Name, inventory.Quantity, item.Quantity), http.StatusBadRequest)
			return
		}

		// Create sale item
		subtotal := float64(item.Quantity) * product.Price
		saleItem := SaleItem{
			ID:        db.getNextSaleItemID(),
			SaleID:    sale.ID,
			ProductID: item.ProductID,
			Product:   product,
			Quantity:  item.Quantity,
			UnitPrice: product.Price,
			Subtotal:  subtotal,
		}

		db.SaleItems[saleItem.ID] = &saleItem
		saleItems = append(saleItems, saleItem)
		totalAmount += subtotal

		// Update inventory
		inventory.Quantity -= item.Quantity
		inventory.UpdatedAt = time.Now()
	}

	// Update sale total and items
	sale.TotalAmount = totalAmount
	sale.SaleItems = saleItems
	db.Sales[sale.ID] = sale

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sale)
}

func getSales(w http.ResponseWriter, r *http.Request) {
	branchIDStr := r.URL.Query().Get("branch_id")

	db.mutex.RLock()
	defer db.mutex.RUnlock()

	var sales []*Sale
	for _, sale := range db.Sales {
		if branchIDStr != "" {
			branchID, err := strconv.Atoi(branchIDStr)
			if err != nil || sale.BranchID != uint(branchID) {
				continue
			}
		}

		// Populate related data
		sale.Branch = db.Branches[sale.BranchID]

		// Get sale items
		var saleItems []SaleItem
		for _, item := range db.SaleItems {
			if item.SaleID == sale.ID {
				item.Product = db.Products[item.ProductID]
				saleItems = append(saleItems, *item)
			}
		}
		sale.SaleItems = saleItems

		sales = append(sales, sale)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sales)
}

func generateReceipt(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	saleIDStr := vars["id"]
	saleID, err := strconv.Atoi(saleIDStr)
	if err != nil {
		http.Error(w, "Invalid sale ID", http.StatusBadRequest)
		return
	}

	db.mutex.RLock()
	defer db.mutex.RUnlock()

	sale, exists := db.Sales[uint(saleID)]
	if !exists {
		http.Error(w, "Sale not found", http.StatusNotFound)
		return
	}

	// Populate related data
	sale.Branch = db.Branches[sale.BranchID]

	var receiptItems []ReceiptItem
	for _, item := range db.SaleItems {
		if item.SaleID == sale.ID {
			product := db.Products[item.ProductID]
			receiptItems = append(receiptItems, ReceiptItem{
				ProductName: product.Name,
				Quantity:    item.Quantity,
				UnitPrice:   item.UnitPrice,
				Subtotal:    item.Subtotal,
			})
		}
	}

	receipt := Receipt{
		Sale:         *sale,
		BranchInfo:   *sale.Branch,
		PrintedAt:    time.Now(),
		ReceiptItems: receiptItems,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(receipt)
}

// Stock transfer handlers
func createStockTransfer(w http.ResponseWriter, r *http.Request) {
	var req StockTransferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	db.mutex.Lock()
	defer db.mutex.Unlock()

	// Check if product exists
	product, exists := db.Products[req.ProductID]
	if !exists {
		http.Error(w, "Product not found", http.StatusNotFound)
		return
	}

	// Check if branches exist
	fromBranch, exists := db.Branches[req.FromBranchID]
	if !exists {
		http.Error(w, "Source branch not found", http.StatusNotFound)
		return
	}

	toBranch, exists := db.Branches[req.ToBranchID]
	if !exists {
		http.Error(w, "Destination branch not found", http.StatusNotFound)
		return
	}

	// Check source inventory
	sourceInventory := db.findInventoryByProductAndBranch(req.ProductID, req.FromBranchID)
	if sourceInventory == nil {
		http.Error(w, "Source inventory not found", http.StatusNotFound)
		return
	}

	if sourceInventory.Quantity < req.Quantity {
		http.Error(w, "Insufficient stock at source branch", http.StatusBadRequest)
		return
	}

	// Create transfer record
	transfer := &StockTransfer{
		ID:             db.getNextStockTransferID(),
		ProductID:      req.ProductID,
		Product:        product,
		FromBranchID:   req.FromBranchID,
		FromBranch:     fromBranch,
		ToBranchID:     req.ToBranchID,
		ToBranch:       toBranch,
		Quantity:       req.Quantity,
		TransferReason: req.TransferReason,
		Status:         "completed",
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}
	db.StockTransfers[transfer.ID] = transfer

	// Update source inventory
	sourceInventory.Quantity -= req.Quantity
	sourceInventory.UpdatedAt = time.Now()

	// Update or create destination inventory
	destInventory := db.findInventoryByProductAndBranch(req.ProductID, req.ToBranchID)
	if destInventory == nil {
		// Create new inventory record
		destInventory = &Inventory{
			ID:        db.getNextInventoryID(),
			ProductID: req.ProductID,
			Product:   product,
			BranchID:  req.ToBranchID,
			Branch:    toBranch,
			Quantity:  req.Quantity,
			MinStock:  10, // default value
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		db.Inventory[destInventory.ID] = destInventory
	} else {
		// Update existing inventory
		destInventory.Quantity += req.Quantity
		destInventory.UpdatedAt = time.Now()
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(transfer)
}

func getStockTransfers(w http.ResponseWriter, r *http.Request) {
	db.mutex.RLock()
	defer db.mutex.RUnlock()

	var transfers []*StockTransfer
	for _, transfer := range db.StockTransfers {
		// Populate related data
		transfer.Product = db.Products[transfer.ProductID]
		transfer.FromBranch = db.Branches[transfer.FromBranchID]
		transfer.ToBranch = db.Branches[transfer.ToBranchID]

		transfers = append(transfers, transfer)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(transfers)
}

// Branch handlers
func getBranches(w http.ResponseWriter, r *http.Request) {
	db.mutex.RLock()
	defer db.mutex.RUnlock()

	var branches []*Branch
	for _, branch := range db.Branches {
		branches = append(branches, branch)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(branches)
}

func createBranch(w http.ResponseWriter, r *http.Request) {
	var req Branch
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	db.mutex.Lock()
	defer db.mutex.Unlock()

	branch := &Branch{
		ID:        db.getNextBranchID(),
		Name:      req.Name,
		Address:   req.Address,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	db.Branches[branch.ID] = branch

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(branch)
}

// CORS middleware
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// Setup routes
func setupRoutes() *mux.Router {
	r := mux.NewRouter()

	// API prefix
	api := r.PathPrefix("/api/v1").Subrouter()

	// Product routes
	api.HandleFunc("/products", createProduct).Methods("POST")
	api.HandleFunc("/products", getProducts).Methods("GET")
	api.HandleFunc("/products/search", searchProducts).Methods("GET")

	// Inventory routes
	api.HandleFunc("/inventory", addInventory).Methods("POST")
	api.HandleFunc("/inventory", getInventory).Methods("GET")
	api.HandleFunc("/inventory/low-stock", getLowStockAlerts).Methods("GET")

	// Sales routes
	api.HandleFunc("/sales", createSale).Methods("POST")
	api.HandleFunc("/sales", getSales).Methods("GET")
	api.HandleFunc("/sales/{id}/receipt", generateReceipt).Methods("GET")

	// Stock transfer routes
	api.HandleFunc("/transfers", createStockTransfer).Methods("POST")
	api.HandleFunc("/transfers", getStockTransfers).Methods("GET")

	// Branch routes
	api.HandleFunc("/branches", getBranches).Methods("GET")
	api.HandleFunc("/branches", createBranch).Methods("POST")

	// Health check
	api.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "healthy"})
	}).Methods("GET")

	return r
}

func main() {
	// Initialize database
	initDatabase()

	// Setup routes
	router := setupRoutes()

	// Add CORS middleware
	handler := corsMiddleware(router)

	// Start server
	port := ":8080"
	fmt.Printf("POS System API server starting on port %s\n", port)
	fmt.Println("Available endpoints:")
	fmt.Println("- POST /api/v1/products - Create product")
	fmt.Println("- GET /api/v1/products - Get all products")
	fmt.Println("- GET /api/v1/products/search - Search products")
	fmt.Println("- POST /api/v1/inventory - Add inventory")
	fmt.Println("- GET /api/v1/inventory - Get inventory")
	fmt.Println("- GET /api/v1/inventory/low-stock - Get low stock alerts")
	fmt.Println("- POST /api/v1/sales - Create sale")
	fmt.Println("- GET /api/v1/sales - Get sales")
	fmt.Println("- GET /api/v1/sales/{id}/receipt - Generate receipt")
	fmt.Println("- POST /api/v1/transfers - Create stock transfer")
	fmt.Println("- GET /api/v1/transfers - Get stock transfers")
	fmt.Println("- GET /api/v1/branches - Get branches")
	fmt.Println("- POST /api/v1/branches - Create branch")

	log.Fatal(http.ListenAndServe(port, handler))
}
