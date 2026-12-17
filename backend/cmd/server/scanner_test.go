package main

import (
 "archive/zip"
 "bytes"
 "encoding/json"
 "mime/multipart"
 "net/http"
 "net/http/httptest"
 "testing"
 )

func TestParseHistoricalBhavcopy(t *testing.T){
 csv:="SYMBOL,SERIES,OPEN,HIGH,LOW,CLOSE,PREVCLOSE,TOTTRDQTY,TOTTRDVAL,TIMESTAMP\nABC,EQ,100,110,95,108,102,1500,160000,16-Dec-2026\nABC,BE,100,110,95,108,102,999,100000,16-Dec-2026\n"
 rows,err:=parseBhavcopy(bytes.NewBufferString(csv),"");if err!=nil{t.Fatal(err)};if len(rows)!=1{t.Fatalf("expected only EQ row, got %d",len(rows))};if rows[0].Date!="2026-12-16"||rows[0].Volume!=1500{t.Fatalf("unexpected parsed row: %#v",rows[0])}
}
func TestScannerRelativeVolume(t *testing.T){
 s:=&server{}; importCSV:=func(date,volume string){var body bytes.Buffer;mw:=multipart.NewWriter(&body);_ = mw.WriteField("date",date);part,err:=mw.CreateFormFile("file","bhavcopy.csv");if err!=nil{t.Fatal(err)};_,_=part.Write([]byte("SYMBOL,SERIES,OPEN,HIGH,LOW,CLOSE,PREVCLOSE,TOTTRDQTY\nABC,EQ,100,110,95,105,100,"+volume+"\n"));_ = mw.Close();req:=httptest.NewRequest(http.MethodPost,"/api/v1/scanner/import",&body);req.Header.Set("Content-Type",mw.FormDataContentType());rec:=httptest.NewRecorder();s.routes().ServeHTTP(rec,req);if rec.Code!=http.StatusOK{t.Fatalf("import %s: %d %s",date,rec.Code,rec.Body.String())}}
 importCSV("2026-12-14","100");importCSV("2026-12-15","200");importCSV("2026-12-16","450")
 req:=httptest.NewRequest(http.MethodGet,"/api/v1/scanner?minRelativeVolume=2",nil);rec:=httptest.NewRecorder();s.routes().ServeHTTP(rec,req);if rec.Code!=http.StatusOK{t.Fatalf("scan status=%d",rec.Code)}
 var got struct { Count int `json:"count"`; Items []scanResult `json:"items"` }; if err:=json.Unmarshal(rec.Body.Bytes(),&got);err!=nil{t.Fatal(err)};if got.Count!=1||len(got.Items)!=1{t.Fatalf("expected one result: %#v",got)};if got.Items[0].RelativeVolume!=3{t.Fatalf("relative volume=%v",got.Items[0].RelativeVolume)}
}
func TestParseBhavcopyRejectsInvalidOHLC(t *testing.T){csv:="SYMBOL,SERIES,OPEN,HIGH,LOW,CLOSE,TOTTRDQTY\nABC,EQ,100,90,95,105,10\n";if _,err:=parseBhavcopy(bytes.NewBufferString(csv),"2026-12-16");err==nil{t.Fatal("expected invalid OHLC error")}}

func TestParseNSEUDiFFBhavcopy(t *testing.T){
 csv:="TradDt,TckrSymb,SctySrs,OpnPric,HghPric,LwPric,ClsPric,PrvsClsgPric,TtlTradgVol,TtlTrfVal\n2026-12-17,XYZ,EQ,50,55,49,54,51,25000,1300000\n";rows,err:=parseBhavcopy(bytes.NewBufferString(csv),"");if err!=nil{t.Fatal(err)};if len(rows)!=1{t.Fatalf("rows=%d",len(rows))};if rows[0].Date!="2026-12-17"||rows[0].Volume!=25000||rows[0].TradedValue!=1300000{t.Fatalf("unexpected UDiFF row: %#v",rows[0])}
}

func TestReadZippedBhavcopy(t *testing.T){var buf bytes.Buffer;zw:=zip.NewWriter(&buf);w,err:=zw.Create("cm_test.csv");if err!=nil{t.Fatal(err)};_,_=w.Write([]byte("SYMBOL,SERIES,OPEN,HIGH,LOW,CLOSE,TOTTRDQTY\nZIP,EQ,10,12,9,11,300\n"));if err=zw.Close();err!=nil{t.Fatal(err)};r,err:=readBhavcopyUpload(buf.Bytes());if err!=nil{t.Fatal(err)};rows,err:=parseBhavcopy(r,"2026-12-17");if err!=nil{t.Fatal(err)};if len(rows)!=1||rows[0].Symbol!="ZIP"{t.Fatalf("unexpected zip rows: %#v",rows)}}
