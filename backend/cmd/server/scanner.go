package main

import (
 "archive/zip"
 "bytes"
 "context"
 "database/sql"
 "encoding/csv"
 "errors"
 "fmt"
 "io"
 "net/http"
 "sort"
 "strconv"
 "strings"
 "sync"
 "time"
)

type bhavcopyRow struct { Date string `json:"date"`; Symbol string `json:"symbol"`; Series string `json:"series"`; Open float64 `json:"open"`; High float64 `json:"high"`; Low float64 `json:"low"`; Close float64 `json:"close"`; PreviousClose float64 `json:"previousClose"`; Volume int64 `json:"volume"`; TradedValue float64 `json:"tradedValue"` }
type scannerStore struct { mu sync.RWMutex; days map[string]map[string]bhavcopyRow }
func newScannerStore()*scannerStore{return &scannerStore{days:map[string]map[string]bhavcopyRow{}}}
func headerIndex(h []string,names ...string)int{for i,v:=range h{n:=strings.ToUpper(strings.TrimSpace(v));for _,want:=range names{if n==want{return i}}};return -1}
func field(rec []string,idx int)string{if idx<0||idx>=len(rec){return ""};return strings.TrimSpace(rec[idx])}
func number(v string)(float64,error){v=strings.ReplaceAll(strings.TrimSpace(v),",","");if v==""{return 0,errors.New("empty numeric field")};return strconv.ParseFloat(v,64)}
func parseBhavcopy(r io.Reader,date string)([]bhavcopyRow,error){
 cr:=csv.NewReader(r);cr.FieldsPerRecord=-1;cr.TrimLeadingSpace=true;header,err:=cr.Read();if err!=nil{return nil,err}
 sym:=headerIndex(header,"SYMBOL","TCKRSYMB");series:=headerIndex(header,"SERIES","SCTYSRS");op:=headerIndex(header,"OPEN","OPNPRIC");hi:=headerIndex(header,"HIGH","HGHPRIC");lo:=headerIndex(header,"LOW","LWPRIC");cl:=headerIndex(header,"CLOSE","CLSPRIC");prev:=headerIndex(header,"PREVCLOSE","PRVSCLSGPRIC");vol:=headerIndex(header,"TOTTRDQTY","TTLTRADGVOL","TTLTRDGVOL","TRDGVOL");value:=headerIndex(header,"TOTTRDVAL","TTLTRFVAL","TTLTRDGVL");dt:=headerIndex(header,"TIMESTAMP","TRDDT","TRADDT")
 if sym<0||series<0||op<0||hi<0||lo<0||cl<0||vol<0{return nil,errors.New("unsupported bhavcopy columns")};if date==""&&dt<0{return nil,errors.New("date is required when file has no trade date column")}
 rows:=[]bhavcopyRow{};for{rec,e:=cr.Read();if e==io.EOF{break};if e!=nil{return nil,e};symbol:=strings.ToUpper(field(rec,sym));srs:=strings.ToUpper(field(rec,series));if symbol==""||srs!="EQ"{continue}
 day:=date;if dt>=0&&field(rec,dt)!=""{raw:=field(rec,dt);for _,layout:=range []string{"02-Jan-2006","2006-01-02","02/01/2006"}{if parsed,e:=time.Parse(layout,raw);e==nil{day=parsed.Format("2006-01-02");break}}};if day==""{return nil,errors.New("invalid or missing trade date")}
 o,e:=number(field(rec,op));if e!=nil{return nil,fmt.Errorf("%s open: %w",symbol,e)};h,e:=number(field(rec,hi));if e!=nil{return nil,fmt.Errorf("%s high: %w",symbol,e)};l,e:=number(field(rec,lo));if e!=nil{return nil,fmt.Errorf("%s low: %w",symbol,e)};c,e:=number(field(rec,cl));if e!=nil{return nil,fmt.Errorf("%s close: %w",symbol,e)};v,e:=number(field(rec,vol));if e!=nil||v<0||v!=float64(int64(v)){return nil,fmt.Errorf("%s volume is invalid",symbol)}
 if o<0||h<l||h<o||h<c||l>o||l>c||c<0{return nil,fmt.Errorf("%s has invalid OHLC values",symbol)};pc:=0.0;if prev>=0&&field(rec,prev)!=""{pc,e=number(field(rec,prev));if e!=nil{return nil,e}};tv:=0.0;if value>=0&&field(rec,value)!=""{tv,_=number(field(rec,value))};rows=append(rows,bhavcopyRow{day,symbol,srs,o,h,l,c,pc,int64(v),tv})
 };if len(rows)==0{return nil,errors.New("no EQ equity rows found")};return rows,nil
}
func(s *server)store()*scannerStore{s.scannerMu.Lock();defer s.scannerMu.Unlock();if s.scanner==nil{s.scanner=newScannerStore()};return s.scanner}
func readBhavcopyUpload(data []byte)(io.Reader,error){if len(data)>=4&&bytes.Equal(data[:2],[]byte("PK")){zr,err:=zip.NewReader(bytes.NewReader(data),int64(len(data)));if err!=nil{return nil,err};for _,f:=range zr.File{if strings.HasSuffix(strings.ToLower(f.Name),".csv"){rc,e:=f.Open();if e!=nil{return nil,e};defer rc.Close();raw,e:=io.ReadAll(io.LimitReader(rc,20<<20));if e!=nil{return nil,e};return bytes.NewReader(raw),nil}};return nil,errors.New("ZIP archive contains no CSV file")};return bytes.NewReader(data),nil}
func(s *server)importBhavcopy(w http.ResponseWriter,r *http.Request){
 r.Body=http.MaxBytesReader(w,r.Body,20<<20);if err:=r.ParseMultipartForm(20<<20);err!=nil{writeJSON(w,400,map[string]string{"error":"Upload one CSV file (maximum 20 MiB)"});return}
 f,_,err:=r.FormFile("file");if err!=nil{writeJSON(w,400,map[string]string{"error":"CSV file field is required"});return};defer f.Close()
 date:=strings.TrimSpace(r.FormValue("date"));if date!=""{if _,err=time.Parse("2006-01-02",date);err!=nil{writeJSON(w,400,map[string]string{"error":"date must use YYYY-MM-DD"});return}}
 upload,readErr:=io.ReadAll(io.LimitReader(f,20<<20));if readErr!=nil{writeJSON(w,400,map[string]string{"error":"Could not read upload"});return}
 reader,zipErr:=readBhavcopyUpload(upload);if zipErr!=nil{writeJSON(w,400,map[string]string{"error":zipErr.Error()});return}
 rows,err:=parseBhavcopy(reader,date);if err!=nil{writeJSON(w,400,map[string]string{"error":err.Error()});return}
 if s.db!=nil{ctx,cancel:=context.WithTimeout(r.Context(),10*time.Second);defer cancel();if err:=persistBhavcopyRows(ctx,s.db,rows);err!=nil{writeJSON(w,503,map[string]string{"error":"PostgreSQL persistence failed; import was not applied","details":err.Error()});return}}
 store:=s.store();store.mu.Lock();for _,row:=range rows{if store.days[row.Date]==nil{store.days[row.Date]=map[string]bhavcopyRow{}};store.days[row.Date][row.Symbol]=row};store.mu.Unlock()
 storage:="memory";if s.db!=nil{storage="postgresql"};writeJSON(w,200,map[string]any{"imported":len(rows),"date":rows[0].Date,"storage":storage})
}
type scanResult struct{bhavcopyRow;AverageVolume float64 `json:"averageVolume"`;RelativeVolume float64 `json:"relativeVolume"`;ChangePercent float64 `json:"changePercent"`}
func(s *server)scan(w http.ResponseWriter,r *http.Request){
 store:=s.store();store.mu.RLock();defer store.mu.RUnlock();dates:=make([]string,0,len(store.days));for d:=range store.days{dates=append(dates,d)};sort.Strings(dates)
 if len(dates)==0{writeJSON(w,200,map[string]any{"dates":dates,"items":[]scanResult{},"message":"Import historical NSE bhavcopy CSV files to populate the scanner."});return}
 target:=r.URL.Query().Get("date");if target==""{target=dates[len(dates)-1]};today,ok:=store.days[target];if !ok{writeJSON(w,404,map[string]string{"error":"No imported bhavcopy for requested date"});return}
 minRel:=1.0;if v:=r.URL.Query().Get("minRelativeVolume");v!=""{if parsed,e:=strconv.ParseFloat(v,64);e==nil&&parsed>0{minRel=parsed}}
 out:=[]scanResult{};for sym,row:=range today{vols:=[]int64{};for i:=len(dates)-1;i>=0&&len(vols)<5;i--{if dates[i]>=target{continue};if prev,ok:=store.days[dates[i]][sym];ok{vols=append(vols,prev.Volume)}};if len(vols)==0{continue};sum:=int64(0);for _,v:=range vols{sum+=v};avg:=float64(sum)/float64(len(vols));rel:=0.0;if avg>0{rel=float64(row.Volume)/avg};if rel<minRel{continue};change:=0.0;if row.PreviousClose>0{change=(row.Close/row.PreviousClose-1)*100};out=append(out,scanResult{row,avg,rel,change})}
 sort.Slice(out,func(i,j int)bool{return out[i].RelativeVolume>out[j].RelativeVolume});writeJSON(w,200,map[string]any{"date":target,"dates":dates,"items":out,"count":len(out),"baseline":"up to 5 previously imported sessions"})
}

// Keep the SQL type referenced here to make scanner storage contracts explicit.
var _ *sql.DB
