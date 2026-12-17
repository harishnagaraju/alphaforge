package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBreezePortfolioSanitizesFundsAndAccountNumber(t *testing.T) {
	data := []byte(`{"Success":{"bank_account":"123456789012","total_bank_balance":1200.5,"unallocated_balance":"800","allocated_equity":300},"Status":200,"Error":null}`)
	obj, err := breezeSuccessObject(data)
	if err != nil { t.Fatal(err) }
	got := selectedFields(obj, breezeFundFields)
	if _, ok := got["bank_account"]; ok { t.Fatal("bank account number must not be returned") }
	if got["total_bank_balance"] != 1200.5 { t.Fatalf("balance=%v", got["total_bank_balance"]) }
	if got["unallocated_balance"] != "800" { t.Fatalf("unallocated=%v", got["unallocated_balance"]) }
}

func TestBreezePortfolioParsesDematAndPositions(t *testing.T) {
	demat, err := breezeSuccessList([]byte(`{"Success":[{"stock_code":"INFY","quantity":"10","demat_avail_quantity":"8","secret":"omit"}],"Error":null}`), breezeDematFields)
	if err != nil { t.Fatal(err) }
	if len(demat) != 1 || demat[0]["stock_code"] != "INFY" { t.Fatalf("demat=%v", demat) }
	if _, ok := demat[0]["secret"]; ok { t.Fatal("unexpected field leaked") }
	positions, err := breezeSuccessList([]byte(`{"Success":[{"stock_code":"NIFTY","exchange_code":"NFO","quantity":"2","ltp":"100","pnl":"12","secret":"omit"}],"Error":null}`), breezePositionFields)
	if err != nil { t.Fatal(err) }
	if len(positions) != 1 || positions[0]["pnl"] != "12" { t.Fatalf("positions=%v", positions) }
	if _, ok := positions[0]["secret"]; ok { t.Fatal("unexpected field leaked") }
}

func TestBreezePortfolioRejectsErrorEnvelope(t *testing.T) {
	if _, err := breezeSuccessObject([]byte(`{"Success":null,"Error":{"message":"failed"}}`)); err == nil { t.Fatal("expected error envelope rejection") }
	if _, err := breezeSuccessList([]byte(`{"Success":null,"Error":null}`), breezeDematFields); err == nil { t.Fatal("expected missing success list rejection") }
	if _, err := breezeSuccessList([]byte(`not-json`), breezeDematFields); err == nil { t.Fatal("expected invalid JSON rejection") }
	_ = json.Valid
	_ = strings.TrimSpace
}
