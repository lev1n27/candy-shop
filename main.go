package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON object")
	}
	return nil
}

func methodNotAllowed(w http.ResponseWriter, methods string) {
	w.Header().Set("Allow", methods)
	writeError(w, http.StatusMethodNotAllowed, "Метод не поддерживается.")
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func staticHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Метод не поддерживается.", http.StatusMethodNotAllowed)
		return
	}
	pages := map[string]string{
		"/":             "index.html",
		"/index.html":   "index.html",
		"/catalog.html": "catalog.html",
		"/product.html": "product.html",
		"/mix.html":     "mix.html",
		"/cart.html":    "cart.html",
		"/about.html":   "about.html",
		"/robots.txt":   "robots.txt",
		"/sitemap.xml":  "sitemap.xml",
	}
	page, ok := pages[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, page)
}

func main() {
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}
	ordersFile := os.Getenv("ORDERS_FILE")
	if ordersFile == "" {
		ordersFile = filepath.Join(dataDir, "orders.jsonl")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	catalog, err := loadCatalog("assets/js/data.js")
	if err != nil {
		log.Fatalf("load catalog: %v", err)
	}
	notifications, err := newNotificationStore(filepath.Join(dataDir, "notifications.json"))
	if err != nil {
		log.Fatalf("load notifications: %v", err)
	}
	auth, err := newAuthService(filepath.Join(dataDir, "users.json"), notifications)
	if err != nil {
		log.Fatalf("load users: %v", err)
	}
	carts, err := newCartStore(filepath.Join(dataDir, "carts.json"))
	if err != nil {
		log.Fatalf("load carts: %v", err)
	}
	orders, err := newOrderStore(ordersFile)
	if err != nil {
		log.Fatalf("load orders: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/register", auth.registerHandler)
	mux.HandleFunc("/api/auth/login", auth.loginHandler)
	mux.HandleFunc("/api/auth/logout", auth.logoutHandler)
	mux.HandleFunc("/api/auth/me", auth.meHandler)
	mux.HandleFunc("/api/cart", cartHandler(carts, catalog, auth, notifications))
	mux.HandleFunc("/api/cart/items", cartItemsHandler(carts, catalog, auth, notifications))
	mux.HandleFunc("/api/cart/items/", cartItemHandler(carts, auth, notifications))
	mux.HandleFunc("/api/orders", ordersHandler(orders, catalog, auth, notifications))
	mux.HandleFunc("/api/payment-methods", paymentMethodsHandler)
	mux.HandleFunc("/api/notifications", notifications.listHandler(auth))
	mux.HandleFunc("/api/notifications/read-all", notifications.readAllHandler(auth))
	mux.HandleFunc("/api/notifications/", notifications.readHandler(auth))
	mux.HandleFunc("/api/health", healthHandler)
	mux.Handle("/assets/", http.FileServer(http.Dir(".")))
	mux.HandleFunc("/", staticHandler)

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("Сладкий мешок: http://localhost:%s", port)
	log.Fatal(server.ListenAndServe())
}
