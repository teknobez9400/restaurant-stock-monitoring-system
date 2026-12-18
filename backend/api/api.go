package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
	"sync"
	"log"
	"strconv"
	"restaurant-stock/auth"
	"restaurant-stock/metrics"
	"restaurant-stock/model"
	"restaurant-stock/service"
	"restaurant-stock/ws"
)

type API struct {
	Svc *service.Service
	Hub *ws.Hub
	broadcastMu   sync.Mutex
	broadcastTimer *time.Timer
	pendingReason string
}

func New(svc *service.Service, hub *ws.Hub) *API { return &API{Svc: svc, Hub: hub} }

func (a *API) Register(mux *http.ServeMux) {
	mux.HandleFunc("/api/login", a.handleLogin)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })

	read := func(h http.HandlerFunc) http.Handler { return requireAuth()(h) }
	write := func(h http.HandlerFunc, roles ...string) http.Handler { return requireAuth(roles...)(h) }

	mux.Handle("/api/stock",     read(a.handleStock))
	mux.Handle("/api/stoplist",  read(a.handleStopList))
	mux.Handle("/api/hot",       read(a.handleHot))
	mux.Handle("/api/forecast",  read(a.handleForecast))
	mux.Handle("/api/analytics", read(a.handleAnalytics))
	mux.Handle("/api/audit", requireAuth("admin")(http.HandlerFunc(a.handleAudit)))
	mux.Handle("/api/orders",    read(a.handleOrders))
	mux.Handle("/api/products",  read(a.handleProducts))
	mux.Handle("/api/dishes",    read(a.handleDishes))
	mux.Handle("/api/order",  write(a.handleOrder,  "waiter", "admin", "manager"))
	mux.Handle("/api/supply", write(a.handleSupply, "storekeeper", "admin", "manager"))
	mux.Handle("/ws", http.HandlerFunc(a.handleWS))
}

func (a *API) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(405);
		return
	}
	var req struct{ Username, Password string }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad request");
		return
	}
	hash, role, err := a.Svc.Repo.FindUser(r.Context(), req.Username)
	if err != nil || auth.CheckPassword(hash, req.Password) != nil {
		writeErr(w, 401, "invalid credentials");
		return
	}
	tok, err := auth.IssueToken(req.Username, role)
	if err != nil {
		writeErr(w, 500, "token");
		return
	}
	if err := a.Svc.Repo.InsertAudit(r.Context(), req.Username, role, "auth.login", map[string]interface{}{}); err != nil {
		log.Printf("audit login: %v", err)
	}
	writeJSON(w, map[string]string{"token": tok, "role": role, "username": req.Username})
}

func (a *API) handleStock(w http.ResponseWriter, r *http.Request) {
	res, err := a.Svc.Stock(r.Context());
	if err != nil {
		writeErr(w, 500, err.Error());
		return
	}
	writeJSON(w, res)
}

func (a *API) handleStopList(w http.ResponseWriter, r *http.Request) {
	res, err := a.Svc.StopList(r.Context());
	if err != nil {
		writeErr(w, 500, err.Error());
		return
	}
	writeJSON(w, res)
}

func (a *API) handleHot(w http.ResponseWriter, r *http.Request) {
	res, err := a.Svc.HotOffers(r.Context());
	if err != nil {
		writeErr(w, 500, err.Error());
		return
	}
	writeJSON(w, res)
}

func (a *API) handleForecast(w http.ResponseWriter, r *http.Request) {
	res, err := a.Svc.ForecastStopList(r.Context());
	if err != nil {
		writeErr(w, 500, err.Error());
		return
	}
	writeJSON(w, res)
}

func (a *API) handleAnalytics(w http.ResponseWriter, r *http.Request) {
	res, err := a.Svc.Analytics(r.Context());
	if err != nil {
		writeErr(w, 500, err.Error());
		return
	}
	writeJSON(w, res)
}

func (a *API) handleOrders(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	res, err := a.Svc.Orders(r.Context(), limit, offset)
	if err != nil {
		writeErr(w, 500, err.Error());
		return
	}
	writeJSON(w, res)
}

func (a *API) handleProducts(w http.ResponseWriter, r *http.Request) {
	res, err := a.Svc.ListProducts(r.Context());
	if err != nil {
		writeErr(w, 500, err.Error());
		return
	}
	writeJSON(w, res)
}

func (a *API) handleDishes(w http.ResponseWriter, r *http.Request) {
	res, err := a.Svc.ListDishes(r.Context());
	if err != nil { 
		writeErr(w, 500, err.Error());
		return
	}
	writeJSON(w, res)
}

func (a *API) handleSupply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { w.WriteHeader(405); return }
	var req struct {
		Supplier string             `json:"supplier"`
		Lines    []model.SupplyLine `json:"lines"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, err.Error());
		return
	}
	sup, err := a.Svc.ReceiveSupply(r.Context(), req.Supplier, req.Lines)
	if err != nil {
		writeErr(w, 500, err.Error());
		return
	}
	a.broadcast("supply")
	a.audit(r, "supply.create", map[string]interface{}{
		"supply_id": sup.ID, "supplier": req.Supplier, "lines": req.Lines,
	})
	writeJSON(w, sup)
}

func (a *API) handleOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(405);
		return
	}
	var req struct{ Items []model.OrderItem `json:"items"` }
	if err := json.NewDecoder(r.Body).Decode(&req);
		err != nil {writeErr(w, 400, err.Error());
		return
	}
	o, ok, err := a.Svc.PlaceOrder(r.Context(), req.Items)
	if err != nil {
		writeErr(w, 500, err.Error());
		return
	}
	if ok {
		metrics.OrdersTotal.WithLabelValues("accepted").Inc() 
	} else {
			metrics.OrdersTotal.WithLabelValues("rejected").Inc()
	}
	a.broadcast("order")
	a.audit(r, "order.create", map[string]interface{}{
		"order_id": o.ID, "status": o.Status, "reason": o.Reason, "items": req.Items,
	})
	writeJSON(w, map[string]interface{}{"order": o, "ok": ok})
}

func (a *API) handleWS(w http.ResponseWriter, r *http.Request) {
	tok := r.URL.Query().Get("token")
	if tok == "" { writeErr(w, 401, "missing token"); return }
	if _, err := auth.ParseToken(tok); err != nil {
		writeErr(w, 401, "bad token");
		return
	}
	u := ws.Upgrader()
	c, err := u.Upgrade(w, r, nil)
	if err != nil { return }
	a.Hub.Add(c)
	defer a.Hub.Remove(c)
	for {
		if _, _, err := c.ReadMessage(); err != nil { return }
	}
}

func (a *API) broadcast(reason string) {
	a.broadcastMu.Lock()
	a.pendingReason = reason
	if a.broadcastTimer == nil {
		a.broadcastTimer = time.AfterFunc(200*time.Millisecond, func() {
			a.broadcastMu.Lock()
			reason := a.pendingReason
			a.broadcastTimer = nil
			a.broadcastMu.Unlock()
			a.broadcastNow(reason)
		})
	}
	a.broadcastMu.Unlock()
}

func (a *API) broadcastNow(reason string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stock, _ := a.Svc.Stock(ctx)
	stop, _ := a.Svc.StopList(ctx)
	hot, _ := a.Svc.HotOffers(ctx)
	an, _ := a.Svc.Analytics(ctx)
	a.Hub.Broadcast(map[string]interface{}{
		"event": reason, "stock": stock, "stoplist": stop,
		"hot": hot, "analytics": an, "ts": time.Now(),
	})
	for _, sv := range stock {
		metrics.StockGauge.WithLabelValues(sv.Name).Set(sv.TotalQty)
	}
	metrics.StopListGauge.Set(float64(len(stop)))
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (a *API) handleAudit(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	res, err := a.Svc.ListAudit(r.Context(), limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, res)
}

func (a *API) audit(r *http.Request, action string, detail interface{}) {
	u, _ := UserFromCtx(r.Context())
	if err := a.Svc.Repo.InsertAudit(r.Context(), u.Username, u.Role, action, detail); err != nil {
		log.Printf("audit: %v", err)
	}
}