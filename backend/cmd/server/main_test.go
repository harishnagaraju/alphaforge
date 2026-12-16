package main

import (
 "encoding/json"
 "net/http/httptest"
 "testing"
)

func TestStatusKeepsLiveMarketDataDeferred(t *testing.T) {
 s:=&Server{aiKey:""}
 rec:=httptest.NewRecorder()
 s.status(rec,httptest.NewRequest("GET","/api/v1/status",nil))
 if rec.Code!=200 { t.Fatalf("status=%d",rec.Code) }
 var got struct{ Modules map[string]string `json:"modules"` }
 if err:=json.Unmarshal(rec.Body.Bytes(),&got);err!=nil{t.Fatal(err)}
 if got.Modules["V7.0"]!="live market data deferred"{t.Fatalf("V7.0 should remain deferred: %#v",got.Modules)}
}
func TestNewsSentimentLabels(t *testing.T){
 cases:=[]struct{input,want string}{{"Company reports record profit","POSITIVE"},{"Company faces fraud probe","NEGATIVE"},{"Market update today","NEUTRAL"}}
 for _,tc:=range cases{got,_:=scoreNews(tc.input);if got!=tc.want{t.Errorf("%q: got %s want %s",tc.input,got,tc.want)}}
}
