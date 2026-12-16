package main

import (
	"bytes"
	"context"
	"encoding/json"
 "encoding/xml"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
 "golang.org/x/crypto/bcrypt"
)

type config struct {
	addr, frontendOrigin, openRouterKey, openRouterModel string
}

func loadConfig() config {
	addr := os.Getenv("ADDR")
	if addr == "" { addr = ":8080" }
	model := os.Getenv("OPENROUTER_MODEL")
	if model == "" { model = "google/gemini-2.5-flash" }
	return config{addr: addr, frontendOrigin: os.Getenv("FRONTEND_ORIGIN"), openRouterKey: os.Getenv("OPENROUTER_API_KEY"), openRouterModel: model}
}

type server struct { cfg config; httpClient *http.Client }

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /api/v1/status", s.status)
	mux.HandleFunc("POST /api/v1/research", s.research)
	mux.HandleFunc("GET /api/v1/news", s.news)
	return s.cors(mux)
}

func (s *server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (s.cfg.frontendOrigin == "" || origin == s.cfg.frontendOrigin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		}
		if r.Method == http.MethodOptions { w.WriteHeader(http.StatusNoContent); return }
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (s *server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok":true, "service":"alphaforge-api"})
}

func (s *server) status(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service":"AlphaForge", "apiVersion":"v1",
		"aiConfigured":s.cfg.openRouterKey != "",
		"modules":map[string]string{
			"research":"available", "news":"available",
			"portfolio":"planned", "paperTrading":"planned",
			"brokerIntegration":"planned", "liveNSE":"deferred",
		},
	})
}

type researchRequest struct {
	Symbol string `json:"symbol"`
	Exchange string `json:"exchange"`
	ScanData string `json:"scanData"`
	Question string `json:"question"`
}

func (s *server) research(w http.ResponseWriter, r *http.Request) {
	var req researchRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error":"Invalid JSON request"}); return
	}
	req.Symbol = strings.ToUpper(strings.TrimSpace(req.Symbol))
	if req.Symbol == "" || len(req.Symbol) > 30 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error":"A valid NSE symbol is required"}); return
	}
	if s.cfg.openRouterKey == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error":"AI provider is not configured. Set OPENROUTER_API_KEY on the server."}); return
	}
	prompt := "Research the Indian listed equity "+req.Symbol+" on "+defaultString(req.Exchange,"NSE")+". "+
		"Use only the supplied context; do not invent live prices, financial results, news, or filings. "+
		"Separate verified facts from inference, discuss business/technical/risk factors, identify missing data, and finish with a neutral watchlist checklist, not a buy/sell instruction.\n"+
		"Scan context: "+req.ScanData+"\nUser question: "+req.Question
	body := map[string]any{"model":s.cfg.openRouterModel,"temperature":0.2,"max_tokens":1800,
		"messages":[]map[string]string{{"role":"system","content":"You are AlphaForge, a cautious Indian equity research assistant. Never fabricate data. Clearly label uncertainty."},{"role":"user","content":prompt}}}
	raw, _ := json.Marshal(body)
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second); defer cancel()
	upstream, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://openrouter.ai/api/v1/chat/completions", bytes.NewReader(raw))
	if err != nil { writeJSON(w, 500, map[string]string{"error":"Could not create AI request"}); return }
	upstream.Header.Set("Authorization","Bearer "+s.cfg.openRouterKey)
	upstream.Header.Set("Content-Type","application/json")
	resp, err := s.httpClient.Do(upstream)
	if err != nil { writeJSON(w, 502, map[string]string{"error":"AI provider request failed"}); return }
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil { writeJSON(w, 502, map[string]string{"error":"Could not read AI response"}); return }
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		writeJSON(w, 502, map[string]string{"error":"AI provider rejected the request","providerStatus":resp.Status}); return
	}
	var result struct { Choices []struct { Message struct { Content string `json:"content"` } `json:"message"` } `json:"choices"` }
	if err := json.Unmarshal(data,&result); err != nil || len(result.Choices)==0 || strings.TrimSpace(result.Choices[0].Message.Content)=="" {
		writeJSON(w,502,map[string]string{"error":"AI provider returned an unexpected response"}); return
	}
	writeJSON(w,200,map[string]any{"symbol":req.Symbol,"provider":"openrouter","model":s.cfg.openRouterModel,"analysis":result.Choices[0].Message.Content})
}

func defaultString(v, fallback string) string { if strings.TrimSpace(v)=="" { return fallback }; return v }

func (s *server) news(w http.ResponseWriter, r *http.Request) {
	feeds := strings.Split(os.Getenv("NEWS_RSS_URLS"),",")
	type item struct { Title string `json:"title"`; Link string `json:"link"`; Published string `json:"published"`; Source string `json:"source"` }
	items := make([]item,0)
	client := &http.Client{Timeout:8*time.Second}
	for _, feed := range feeds {
		feed = strings.TrimSpace(feed); if feed=="" { continue }
		req, err := http.NewRequestWithContext(r.Context(),http.MethodGet,feed,nil); if err != nil { continue }
		resp, err := client.Do(req); if err != nil { continue }
		body, readErr := io.ReadAll(io.LimitReader(resp.Body,2<<20)); resp.Body.Close()
		if readErr != nil || resp.StatusCode<200 || resp.StatusCode>=300 { continue }
		// RSS/Atom parsing is implemented in the next news-engine increment.
		_ = body
	}
	writeJSON(w,http.StatusOK,map[string]any{"items":items,"configuredFeeds":len(items),"message":"RSS feed parser is being added; configure NEWS_RSS_URLS with trusted feed URLs."})
}

func main() {
	cfg := loadConfig()
	s := &server{cfg:cfg,httpClient:&http.Client{Timeout:35*time.Second}}
	httpServer := &http.Server{Addr:cfg.addr,Handler:s.routes(),ReadHeaderTimeout:5*time.Second,ReadTimeout:15*time.Second,WriteTimeout:45*time.Second,IdleTimeout:60*time.Second}
	log.Printf("AlphaForge API listening on %s",cfg.addr)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err,http.ErrServerClosed) { log.Fatal(err) }
}
