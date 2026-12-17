package main

import (
 "database/sql"
 "encoding/json"
 "errors"
 "net/http"
 "strconv"
 "strings"
 "unicode"
)

type holding struct {
 ID int64 `json:"id"`
 Symbol string `json:"symbol"`
 Exchange string `json:"exchange"`
 Quantity float64 `json:"quantity"`
 AverageCost float64 `json:"averageCost"`
 Notes string `json:"notes"`
 CreatedAt string `json:"createdAt"`
 UpdatedAt string `json:"updatedAt"`
}
type holdingInput struct {
 Symbol string `json:"symbol"`
 Exchange string `json:"exchange"`
 Quantity float64 `json:"quantity"`
 AverageCost float64 `json:"averageCost"`
 Notes string `json:"notes"`
}
type alertRule struct {
 ID int64 `json:"id"`
 Symbol string `json:"symbol"`
 Condition string `json:"condition"`
 Threshold float64 `json:"threshold"`
 Enabled bool `json:"enabled"`
 Note string `json:"note"`
 CreatedAt string `json:"createdAt"`
 UpdatedAt string `json:"updatedAt"`
}
type alertInput struct {
 Symbol string `json:"symbol"`
 Condition string `json:"condition"`
 Threshold float64 `json:"threshold"`
 Enabled *bool `json:"enabled"`
 Note string `json:"note"`
}
func portfolioModuleStatus(db *sql.DB) string { if db==nil{return "requires_postgresql"};return "available" }
func workspaceID(r *http.Request)(string,error){
 id:=strings.TrimSpace(r.Header.Get("X-Workspace-ID"))
 if id==""||len(id)>80{return "",errors.New("X-Workspace-ID header is required (1-80 characters)")}
 for _,r:=range id {if !(unicode.IsLetter(r)||unicode.IsDigit(r)||r=='-'||r=='_'||r=='.'){return "",errors.New("workspace ID contains unsupported characters")}}
 return id,nil
}
func (s *server) requirePortfolio(w http.ResponseWriter,r *http.Request)(string,bool){
 if s.db==nil{writeJSON(w,http.StatusServiceUnavailable,map[string]string{"error":"Portfolio storage requires PostgreSQL. Configure DATABASE_URL."});return "",false}
 id,err:=workspaceID(r);if err!=nil{writeJSON(w,http.StatusBadRequest,map[string]string{"error":err.Error()});return "",false};return id,true
}
func normalizeSymbol(v string)(string,error){
 v=strings.ToUpper(strings.TrimSpace(v));if len(v)<1||len(v)>30{return "",errors.New("symbol must be 1-30 characters")}
 for _,r:=range v{if !(unicode.IsLetter(r)||unicode.IsDigit(r)||r=='-'||r=='&'){return "",errors.New("symbol contains unsupported characters")}}
 return v,nil
}
func decodeBody(w http.ResponseWriter,r *http.Request,dst any)bool{
 r.Body=http.MaxBytesReader(w,r.Body,64<<10);if err:=json.NewDecoder(r.Body).Decode(dst);err!=nil{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"Invalid JSON request"});return false};return true
}
func (s *server) listHoldings(w http.ResponseWriter,r *http.Request){
 workspace,ok:=s.requirePortfolio(w,r);if !ok{return}
 rows,err:=s.db.QueryContext(r.Context(),`SELECT id,symbol,exchange,quantity::float8,average_cost::float8,notes,created_at::text,updated_at::text FROM portfolio_holdings WHERE workspace_id=$1 ORDER BY symbol`,workspace)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not load holdings"});return};defer rows.Close()
 out:=[]holding{};for rows.Next(){var h holding;if err:=rows.Scan(&h.ID,&h.Symbol,&h.Exchange,&h.Quantity,&h.AverageCost,&h.Notes,&h.CreatedAt,&h.UpdatedAt);err!=nil{writeJSON(w,500,map[string]string{"error":"Could not read holdings"});return};out=append(out,h)}
 if err:=rows.Err();err!=nil{writeJSON(w,500,map[string]string{"error":"Could not read holdings"});return}
 writeJSON(w,200,map[string]any{"workspaceId":workspace,"items":out,"count":len(out),"valuation":"market price unavailable until ICICI Breeze V6"})
}
func (s *server) createHolding(w http.ResponseWriter,r *http.Request){
 workspace,ok:=s.requirePortfolio(w,r);if !ok{return};var in holdingInput;if !decodeBody(w,r,&in){return}
 symbol,err:=normalizeSymbol(in.Symbol);if err!=nil{writeJSON(w,400,map[string]string{"error":err.Error()});return}
 exchange:=strings.ToUpper(strings.TrimSpace(in.Exchange));if exchange==""{exchange="NSE"};if exchange!="NSE"&&exchange!="BSE"{writeJSON(w,400,map[string]string{"error":"exchange must be NSE or BSE"});return}
 if in.Quantity<=0||in.Quantity>1e12||in.AverageCost<0||in.AverageCost>1e12||len(in.Notes)>2000{writeJSON(w,400,map[string]string{"error":"quantity must be positive; averageCost must be non-negative; notes max 2000 characters"});return}
 var out holding
 err=s.db.QueryRowContext(r.Context(),`INSERT INTO portfolio_holdings(workspace_id,symbol,exchange,quantity,average_cost,notes)
 VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(workspace_id,symbol,exchange) DO UPDATE SET quantity=EXCLUDED.quantity,average_cost=EXCLUDED.average_cost,notes=EXCLUDED.notes,updated_at=NOW()
 RETURNING id,symbol,exchange,quantity::float8,average_cost::float8,notes,created_at::text,updated_at::text`,workspace,symbol,exchange,in.Quantity,in.AverageCost,strings.TrimSpace(in.Notes)).Scan(&out.ID,&out.Symbol,&out.Exchange,&out.Quantity,&out.AverageCost,&out.Notes,&out.CreatedAt,&out.UpdatedAt)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not save holding"});return};writeJSON(w,200,out)
}
func (s *server) deleteHolding(w http.ResponseWriter,r *http.Request){
 workspace,ok:=s.requirePortfolio(w,r);if !ok{return};id,err:=strconv.ParseInt(r.PathValue("id"),10,64);if err!=nil||id<=0{writeJSON(w,400,map[string]string{"error":"Invalid holding ID"});return}
 result,err:=s.db.ExecContext(r.Context(),`DELETE FROM portfolio_holdings WHERE id=$1 AND workspace_id=$2`,id,workspace);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not delete holding"});return};n,_:=result.RowsAffected();if n==0{writeJSON(w,404,map[string]string{"error":"Holding not found"});return};writeJSON(w,200,map[string]bool{"deleted":true})
}
var validAlertConditions=map[string]bool{"price_above":true,"price_below":true,"volume_multiple":true,"change_percent_above":true,"change_percent_below":true}
func (s *server) listAlerts(w http.ResponseWriter,r *http.Request){
 workspace,ok:=s.requirePortfolio(w,r);if !ok{return}
 rows,err:=s.db.QueryContext(r.Context(),`SELECT id,symbol,condition,threshold::float8,enabled,note,created_at::text,updated_at::text FROM portfolio_alerts WHERE workspace_id=$1 ORDER BY created_at DESC`,workspace)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not load alerts"});return};defer rows.Close()
 out:=[]alertRule{};for rows.Next(){var a alertRule;if err:=rows.Scan(&a.ID,&a.Symbol,&a.Condition,&a.Threshold,&a.Enabled,&a.Note,&a.CreatedAt,&a.UpdatedAt);err!=nil{writeJSON(w,500,map[string]string{"error":"Could not read alerts"});return};out=append(out,a)}
 if err:=rows.Err();err!=nil{writeJSON(w,500,map[string]string{"error":"Could not read alerts"});return};writeJSON(w,200,map[string]any{"workspaceId":workspace,"items":out,"count":len(out),"evaluation":"rules are stored but not evaluated until Breeze V6 market data is connected"})
}
func (s *server) createAlert(w http.ResponseWriter,r *http.Request){
 workspace,ok:=s.requirePortfolio(w,r);if !ok{return};var in alertInput;if !decodeBody(w,r,&in){return}
 symbol,err:=normalizeSymbol(in.Symbol);if err!=nil{writeJSON(w,400,map[string]string{"error":err.Error()});return}
 if !validAlertConditions[in.Condition]||in.Threshold<=0||in.Threshold>1e12||len(in.Note)>1000{writeJSON(w,400,map[string]string{"error":"invalid condition/threshold or note exceeds 1000 characters"});return}
 enabled:=true;if in.Enabled!=nil{enabled=*in.Enabled}
 var out alertRule
 err=s.db.QueryRowContext(r.Context(),`INSERT INTO portfolio_alerts(workspace_id,symbol,condition,threshold,enabled,note) VALUES($1,$2,$3,$4,$5,$6)
 RETURNING id,symbol,condition,threshold::float8,enabled,note,created_at::text,updated_at::text`,workspace,symbol,in.Condition,in.Threshold,enabled,strings.TrimSpace(in.Note)).Scan(&out.ID,&out.Symbol,&out.Condition,&out.Threshold,&out.Enabled,&out.Note,&out.CreatedAt,&out.UpdatedAt)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not save alert"});return};writeJSON(w,201,out)
}
func (s *server) updateAlert(w http.ResponseWriter,r *http.Request){
 workspace,ok:=s.requirePortfolio(w,r);if !ok{return};id,err:=strconv.ParseInt(r.PathValue("id"),10,64);if err!=nil||id<=0{writeJSON(w,400,map[string]string{"error":"Invalid alert ID"});return}
 var in struct{Enabled *bool `json:"enabled"`};if !decodeBody(w,r,&in){return};if in.Enabled==nil{writeJSON(w,400,map[string]string{"error":"enabled is required"});return}
 result,err:=s.db.ExecContext(r.Context(),`UPDATE portfolio_alerts SET enabled=$1,updated_at=NOW() WHERE id=$2 AND workspace_id=$3`,*in.Enabled,id,workspace);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not update alert"});return};n,_:=result.RowsAffected();if n==0{writeJSON(w,404,map[string]string{"error":"Alert not found"});return};writeJSON(w,200,map[string]bool{"updated":true})
}
func (s *server) deleteAlert(w http.ResponseWriter,r *http.Request){
 workspace,ok:=s.requirePortfolio(w,r);if !ok{return};id,err:=strconv.ParseInt(r.PathValue("id"),10,64);if err!=nil||id<=0{writeJSON(w,400,map[string]string{"error":"Invalid alert ID"});return}
 result,err:=s.db.ExecContext(r.Context(),`DELETE FROM portfolio_alerts WHERE id=$1 AND workspace_id=$2`,id,workspace);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not delete alert"});return};n,_:=result.RowsAffected();if n==0{writeJSON(w,404,map[string]string{"error":"Alert not found"});return};writeJSON(w,200,map[string]bool{"deleted":true})
}
