package main

import (
	"encoding/json"
	"net/http"

	"github.com/harishnagaraju/alphaforge/strategy-engine"
)

func (s *server) evaluateStrategy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Snapshot strategyengine.Snapshot `json:"snapshot"`
		Risk strategyengine.RiskLimits `json:"risk"`
	}
	if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,64<<10)).Decode(&in); err!=nil { writeJSON(w,400,map[string]string{"error":"Invalid strategy evaluation request"}); return }
	decision,err:=strategyengine.Evaluate(in.Snapshot,in.Risk)
	if err!=nil { writeJSON(w,400,map[string]string{"error":err.Error()}); return }
	writeJSON(w,200,map[string]any{"decision":decision,"disclaimer":"Research-stage quantitative score only. Not a validated trading signal. No order was placed.","marketDataSource":"caller_supplied_snapshot"})
}
