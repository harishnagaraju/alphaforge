package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

var breezeFundFields = []string{
	"total_bank_balance", "allocated_equity", "allocated_fno", "allocated_commodity",
	"allocated_currency", "block_by_trade_equity", "block_by_trade_fno",
	"block_by_trade_commodity", "block_by_trade_currency", "block_by_trade_balance",
	"unallocated_balance",
}
var breezeDematFields = []string{
	"stock_code", "stock_ISIN", "quantity", "demat_total_bulk_quantity",
	"demat_avail_quantity", "blocked_quantity", "demat_allocated_quantity",
}
var breezePositionFields = []string{
	"segment", "product_type", "exchange_code", "stock_code", "expiry_date",
	"strike_price", "right", "action", "quantity", "average_price", "ltp",
	"price", "cover_quantity", "open_quantity", "pnl", "underlying",
}

// selectedFields deliberately returns only the fields AlphaForge needs. In
// particular, the bank account number returned by Breeze is never forwarded.
func selectedFields(src map[string]any, allowed []string) map[string]any {
	out := make(map[string]any, len(allowed))
	for _, key := range allowed {
		if value, ok := src[key]; ok && value != nil {
			out[key] = value
		}
	}
	return out
}

func breezeSuccessObject(data []byte) (map[string]any, error) {
	var envelope struct {
		Success map[string]any `json:"Success"`
		Error any `json:"Error"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, err
	}
	if envelope.Error != nil || envelope.Success == nil {
		return nil, errors.New("Breeze response did not contain a successful object")
	}
	return envelope.Success, nil
}

func breezeSuccessList(data []byte, allowed []string) ([]map[string]any, error) {
	var envelope struct {
		Success []map[string]any `json:"Success"`
		Error any `json:"Error"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, err
	}
	if envelope.Error != nil || envelope.Success == nil {
		return nil, errors.New("Breeze response did not contain a successful list")
	}
	out := make([]map[string]any, 0, len(envelope.Success))
	for _, row := range envelope.Success {
		out = append(out, selectedFields(row, allowed))
	}
	return out, nil
}

func (s *server) fetchBreezePortfolio(ctx context.Context, uid int64) (map[string]any, error) {
	creds, _, err := s.currentBreezeCredentials(ctx, uid)
	if err != nil {
		return nil, err
	}
	request := func(path string) ([]byte, error) {
		return s.breezeRequest(ctx, creds, http.MethodGet, path, []byte("{}"))
	}
	fundsData, err := request("/funds")
	if err != nil { return nil, err }
	fundsRaw, err := breezeSuccessObject(fundsData)
	if err != nil { return nil, err }
	dematData, err := request("/dematholdings")
	if err != nil { return nil, err }
	demat, err := breezeSuccessList(dematData, breezeDematFields)
	if err != nil { return nil, err }
	positionsData, err := request("/portfoliopositions")
	if err != nil { return nil, err }
	positions, err := breezeSuccessList(positionsData, breezePositionFields)
	if err != nil { return nil, err }

	return map[string]any{
		"provider": "ICICI Direct Breeze",
		"funds": selectedFields(fundsRaw, breezeFundFields),
		"dematHoldings": demat,
		"positions": positions,
		"syncedAt": time.Now().UTC().Format(time.RFC3339),
		"mode": "read_only",
	}, nil
}

func (s *server) getBreezePortfolio(w http.ResponseWriter, r *http.Request) {
	uid, ok := userIDFromRequest(r)
	if !ok { writeJSON(w, http.StatusUnauthorized, map[string]string{"error":"Authentication required"}); return }
	data, err := s.fetchBreezePortfolio(r.Context(), uid)
	if err != nil {
		message := "Breeze portfolio data is unavailable. Check the session and try again."
		if strings.Contains(err.Error(), "expired") { message = "Breeze session expired. Reconnect for today's session." }
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": message})
		return
	}
	writeJSON(w, http.StatusOK, data)
}
