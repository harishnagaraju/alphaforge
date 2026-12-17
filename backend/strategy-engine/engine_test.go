package strategyengine

import "testing"

func TestEvaluateEquityCandidateIsNeverExecutable(t *testing.T) {
	d,err:=Evaluate(Snapshot{Segment:Equity,Symbol:"INFY",Price:1500,TrendScore:90,MomentumScore:90,VolumeScore:90,VolatilityScore:50,DataTimestamp:"2026-12-17T10:00:00+05:30"},RiskLimits{})
	if err!=nil {t.Fatal(err)}
	if d.Action!="PAPER_CANDIDATE" {t.Fatalf("action=%s",d.Action)}
	if d.ExecutionEnabled {t.Fatal("execution must remain disabled")}
}
func TestEvaluateRejectsUnknownSegmentAndInvalidPrice(t *testing.T) {
	if _,err:=Evaluate(Snapshot{Segment:"CRYPTO",Symbol:"BTC",Price:1},RiskLimits{});err==nil {t.Fatal("expected segment error")}
	if _,err:=Evaluate(Snapshot{Segment:Equity,Symbol:"INFY",Price:0},RiskLimits{});err==nil {t.Fatal("expected price error")}
}
func TestWideSpreadBlocksCandidate(t *testing.T) {
	d,err:=Evaluate(Snapshot{Segment:Futures,Symbol:"NIFTY",Price:25000,TrendScore:100,MomentumScore:100,VolumeScore:100,VolatilityScore:100,OpenInterestScore:100,SpreadPercent:2,DataTimestamp:"now"},RiskLimits{})
	if err!=nil {t.Fatal(err)}
	if d.Action!="NO_TRADE" {t.Fatalf("action=%s",d.Action)}
}
func TestOptionsUsesIVAndDeltaValidation(t *testing.T) {
	_,err:=Evaluate(Snapshot{Segment:Options,Symbol:"NIFTY",Price:100,Delta:1.5},RiskLimits{})
	if err==nil {t.Fatal("expected delta error")}
}
