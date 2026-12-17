package main

import (
 "net/http"
 "net/http/httptest"
 "testing"
)
func TestPortfolioRequiresPostgres(t *testing.T){
 s:=&server{cfg:config{}}
 rec:=httptest.NewRecorder()
 req:=httptest.NewRequest(http.MethodGet,"/api/v1/portfolio/holdings",nil)
 s.routes().ServeHTTP(rec,req)
 if rec.Code!=http.StatusServiceUnavailable{t.Fatalf("status=%d body=%s",rec.Code,rec.Body.String())}
}
func TestWorkspaceIDValidation(t *testing.T){
 for _,tc:=range []struct{value string;wantErr bool}{{"demo-1",false},{"",true},{"bad value",true},{"a/b",true}}{
  req:=httptest.NewRequest(http.MethodGet,"/",nil);if tc.value!=""{req.Header.Set("X-Workspace-ID",tc.value)}
  _,err:=workspaceID(req);if (err!=nil)!=tc.wantErr{t.Fatalf("workspace %q err=%v",tc.value,err)}
 }
}
func TestPortfolioStatus(t *testing.T){
 if portfolioModuleStatus(nil)!="requires_postgresql"{t.Fatal("expected PostgreSQL requirement")}
}
