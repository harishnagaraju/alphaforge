package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealth(t *testing.T) {
	s := &server{cfg:config{}}
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec,httptest.NewRequest(http.MethodGet,"/health",nil))
	if rec.Code != http.StatusOK { t.Fatalf("status=%d",rec.Code) }
	var got map[string]any
	if err:=json.Unmarshal(rec.Body.Bytes(),&got); err!=nil { t.Fatal(err) }
	if got["ok"] != true { t.Fatalf("unexpected health payload: %#v",got) }
}

func TestStatusMarksLiveNSEDeferred(t *testing.T) {
	s := &server{cfg:config{}}
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec,httptest.NewRequest(http.MethodGet,"/api/v1/status",nil))
	if rec.Code != http.StatusOK { t.Fatalf("status=%d",rec.Code) }
	var got struct { Modules map[string]string `json:"modules"` }
	if err:=json.Unmarshal(rec.Body.Bytes(),&got); err!=nil { t.Fatal(err) }
	if got.Modules["liveNSE"] != "deferred" { t.Fatalf("liveNSE should remain deferred: %#v",got.Modules) }
}
