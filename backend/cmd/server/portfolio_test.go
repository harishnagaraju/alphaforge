package main

import (
 "context"
 "database/sql"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)
func TestPortfolioRequiresPostgres(t *testing.T){
 s:=&server{cfg:config{}}
 rec:=httptest.NewRecorder()
 req:=httptest.NewRequest(http.MethodGet,"/api/v1/portfolio/holdings",nil)
 s.routes().ServeHTTP(rec,req)
 if rec.Code!=http.StatusServiceUnavailable{t.Fatalf("status=%d body=%s",rec.Code,rec.Body.String())}
}
func TestPortfolioRequiresVerifiedUser(t *testing.T){
 s:=&server{cfg:config{jwtSecret:strings.Repeat("s",40)},db:&sql.DB{}}
 rec:=httptest.NewRecorder()
 req:=httptest.NewRequest(http.MethodGet,"/api/v1/portfolio/holdings",nil)
 s.routes().ServeHTTP(rec,req)
 if rec.Code!=http.StatusUnauthorized{t.Fatalf("status=%d body=%s",rec.Code,rec.Body.String())}
}
func TestPortfolioOwnerComesFromTokenClaims(t *testing.T){
 s:=&server{db:&sql.DB{}}
 ctx:=context.WithValue(context.Background(),authContextKey{},tokenClaims{UserID:123})
 req:=httptest.NewRequest(http.MethodGet,"/",nil).WithContext(ctx)
 rec:=httptest.NewRecorder()
 owner,ok:=s.requirePortfolio(rec,req)
 if !ok||owner!="user:123"{t.Fatalf("owner=%q ok=%v",owner,ok)}
 if rec.Code!=http.StatusOK{t.Fatalf("unexpected response status %d",rec.Code)}
}
func TestPortfolioStatus(t *testing.T){
 if portfolioModuleStatus(nil)!="requires_postgresql"{t.Fatal("expected PostgreSQL requirement")}
}
