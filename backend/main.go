package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"restaurant-stock/api"
	"restaurant-stock/auth"
	"restaurant-stock/db"
	"restaurant-stock/generator"
	"restaurant-stock/metrics"
	"restaurant-stock/service"
	"restaurant-stock/ws"
)

func noFavicon(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent) // отдаёт пустой ответ (204 No Content) браузеру на /favicon.ico
}

func main() {
	metrics.Register()

	pool, err := db.Connect()
	if err != nil { log.Fatalf("db: %v", err) }
	defer pool.Close()

	repo := db.New(pool)
	if err := seed(context.Background(), repo); err != nil { log.Fatalf("seed: %v", err) }
	if err := seedUsers(context.Background(), repo); err != nil { log.Fatalf("seed users: %v", err) }

	svc := service.New(repo)
	hub := ws.NewHub()
	a := api.New(svc, hub)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	gen := generator.New(svc, hub)
	gen.Start(ctx)

	mux := http.NewServeMux()
	a.Register(mux)

	mux.HandleFunc("/favicon.ico", noFavicon)
	mux.Handle("/", http.FileServer(http.Dir("./public")))

	origins := splitTrim(getenv("ALLOWED_ORIGINS", "http://localhost:8080"))
	handler := withCORS(origins)(mux)

	httpAddr := getenv("HTTP_ADDR", ":8080")
	srv := &http.Server{Addr: httpAddr, Handler: handler}
	go func() {
		log.Printf("http listening on %s", httpAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	// Метрики на отдельном локальном порту
	metricsAddr := getenv("METRICS_ADDR", "127.0.0.1:9090")
	metricsMux := http.NewServeMux()
	metricsMux.Handle("/metrics", promhttp.Handler())
	metricsMux.HandleFunc("/favicon.ico", noFavicon)
	metricsSrv := &http.Server{Addr: metricsAddr, Handler: metricsMux}
	go func() {
		log.Printf("metrics listening on %s", metricsAddr)
		if err := metricsSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("metrics: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel2()
	_ = srv.Shutdown(shutdownCtx)
	_ = metricsSrv.Shutdown(shutdownCtx)
}

func withCORS(allowed []string) func(http.Handler) http.Handler {
	set := map[string]bool{}
	for _, a := range allowed { set[a] = true }
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			o := r.Header.Get("Origin")
			if set[o] {
				w.Header().Set("Access-Control-Allow-Origin", o)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			}
			w.Header().Set("Content-Security-Policy",
				"default-src 'self'; "+
					"connect-src 'self' ws: wss:; "+
					"script-src 'self' 'unsafe-inline' 'unsafe-eval'; "+
					"style-src 'self' 'unsafe-inline'; "+
					"img-src 'self' data:")
			if r.Method == http.MethodOptions { w.WriteHeader(204); return }
			next.ServeHTTP(w, r)
		})
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" { return v }
	return def
}

func splitTrim(s string) []string {
	parts := strings.Split(s, ",")
	for i := range parts { parts[i] = strings.TrimSpace(parts[i]) }
	return parts
}

func seed(ctx context.Context, repo *db.Repo) error {
	products := []struct {
		ID, Name string
		SLH      int
	}{
		{"P_MILK", "Молоко", 48},
		{"P_FLOUR", "Мука", 720},
		{"P_EGGS", "Яйца", 168},
		{"P_CHEESE", "Сыр", 120},
		{"P_TOMATO", "Помидор", 72},
		{"P_MEAT", "Мясо", 36},
		{"P_PASTA", "Макароны", 1440},
	}
	for _, p := range products {
		if _, err := repo.Pool.Exec(ctx,
			`INSERT INTO products(id, name, shelf_life_hours)
			 VALUES($1,$2,$3)
			 ON CONFLICT (id) DO UPDATE
			   SET name = EXCLUDED.name,
			       shelf_life_hours = EXCLUDED.shelf_life_hours`,
			p.ID, p.Name, p.SLH); err != nil {
			return err
		}
	}

	dishes := []struct {
		ID, Name string
		Items    []struct {
			PID string
			Q   float64
		}
	}{
		{"D_PASTA", "Макароны с сыром", []struct {
			PID string
			Q   float64
		}{
			{"P_PASTA", 0.2}, {"P_CHEESE", 0.05}, {"P_MILK", 0.1},
		}},
		{"D_OMLET", "Омлет", []struct {
			PID string
			Q   float64
		}{
			{"P_EGGS", 2}, {"P_MILK", 0.05},
		}},
		{"D_PIZZA", "Пицца Маргарита", []struct {
			PID string
			Q   float64
		}{
			{"P_FLOUR", 0.3}, {"P_TOMATO", 0.15}, {"P_CHEESE", 0.1},
		}},
		{"D_BURGER", "Бургер", []struct {
			PID string
			Q   float64
		}{
			{"P_MEAT", 0.2}, {"P_TOMATO", 0.05},
		}},

		{"D_BLINY", "Блины", []struct {
			PID string
			Q   float64
		}{
			{"P_FLOUR", 0.15}, {"P_MILK", 0.2}, {"P_EGGS", 1},
		}},
		{"D_KOTLETY", "Котлеты", []struct {
			PID string
			Q   float64
		}{
			{"P_MEAT", 0.25}, {"P_EGGS", 1}, {"P_FLOUR", 0.05},
		}},
		{"D_LASAGNA", "Лазанья", []struct {
			PID string
			Q   float64
		}{
			{"P_PASTA", 0.15}, {"P_MEAT", 0.2}, {"P_TOMATO", 0.1},
			{"P_CHEESE", 0.1}, {"P_MILK", 0.1},
		}},
		{"D_SANDWICH", "Сэндвич с сыром и томатом", []struct {
			PID string
			Q   float64
		}{
			{"P_FLOUR", 0.1}, {"P_CHEESE", 0.05}, {"P_TOMATO", 0.05},
		}},
	}
	for _, d := range dishes {
		if _, err := repo.Pool.Exec(ctx,
			`INSERT INTO dishes(id, name)
			VALUES($1,$2)
			ON CONFLICT (id) DO UPDATE
			SET name = EXCLUDED.name`,
				d.ID, d.Name); err != nil {
			return err
		}
		for _, it := range d.Items {
			if _, err := repo.Pool.Exec(ctx,
				`INSERT INTO dish_items(dish_id, product_id, quantity)
				 VALUES($1,$2,$3)
				 ON CONFLICT (dish_id, product_id) DO UPDATE
				 SET quantity = EXCLUDED.quantity`,
				d.ID, it.PID, it.Q); err != nil {
				return err
			}
		}
	}
	return nil
}

func seedUsers(ctx context.Context, repo *db.Repo) error {
	users := []struct{ U, P, R string }{
		{"admin",  "admin123",  "admin"},
		{"waiter", "waiter123", "waiter"},
		{"keeper", "keeper123", "storekeeper"},
		{"manager", "manager123", "manager"},
	}
	for _, u := range users {
		h, err := auth.HashPassword(u.P)
		if err != nil { return err }
		if _, err := repo.Pool.Exec(ctx,
			`INSERT INTO users(username, password_hash, role)
			 VALUES($1,$2,$3) ON CONFLICT (username) DO NOTHING`,
			u.U, h, u.R); err != nil {
			return err
		}
	}
	return nil
}