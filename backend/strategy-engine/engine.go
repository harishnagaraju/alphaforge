package strategyengine

import (
	"errors"
	"math"
	"strings"
)

type Segment string
const (
	Equity Segment = "EQUITY"
	Futures Segment = "FUTURES"
	Options Segment = "OPTIONS"
)

type Snapshot struct {
	Segment Segment `json:"segment"`
	Symbol string `json:"symbol"`
	Price float64 `json:"price"`
	TrendScore float64 `json:"trendScore"`
	MomentumScore float64 `json:"momentumScore"`
	VolumeScore float64 `json:"volumeScore"`
	VolatilityScore float64 `json:"volatilityScore"`
	OpenInterestScore float64 `json:"openInterestScore"`
	IVPercentile float64 `json:"ivPercentile"`
	Delta float64 `json:"delta"`
	SpreadPercent float64 `json:"spreadPercent"`
	DataTimestamp string `json:"dataTimestamp"`
}

type RiskLimits struct {
	MaxRiskPercent float64 `json:"maxRiskPercent"`
	MaxSpreadPercent float64 `json:"maxSpreadPercent"`
	MinConfidence float64 `json:"minConfidence"`
}

type Decision struct {
	Segment Segment `json:"segment"`
	Symbol string `json:"symbol"`
	Action string `json:"action"`
	Score float64 `json:"score"`
	Confidence float64 `json:"confidence"`
	Reasons []string `json:"reasons"`
	Warnings []string `json:"warnings"`
	ExecutionEnabled bool `json:"executionEnabled"`
	Mode string `json:"mode"`
}

func Evaluate(s Snapshot, limits RiskLimits) (Decision, error) {
	s.Segment = Segment(strings.ToUpper(strings.TrimSpace(string(s.Segment))))
	s.Symbol = strings.ToUpper(strings.TrimSpace(s.Symbol))
	if s.Segment != Equity && s.Segment != Futures && s.Segment != Options { return Decision{}, errors.New("segment must be EQUITY, FUTURES or OPTIONS") }
	if s.Symbol == "" || len(s.Symbol) > 40 { return Decision{}, errors.New("valid symbol is required") }
	if s.Price <= 0 || math.IsNaN(s.Price) || math.IsInf(s.Price, 0) { return Decision{}, errors.New("positive finite price is required") }
	features := []float64{s.TrendScore,s.MomentumScore,s.VolumeScore,s.VolatilityScore,s.OpenInterestScore,s.IVPercentile,s.Delta,s.SpreadPercent}
	for _, v := range features { if math.IsNaN(v) || math.IsInf(v,0) { return Decision{}, errors.New("features must be finite numbers") } }
	if limits.MinConfidence == 0 { limits.MinConfidence = 65 }
	if limits.MaxSpreadPercent == 0 { limits.MaxSpreadPercent = 1.0 }
	if limits.MaxRiskPercent == 0 { limits.MaxRiskPercent = 0.5 }
	if limits.MinConfidence < 50 || limits.MinConfidence > 95 || limits.MaxSpreadPercent <= 0 || limits.MaxRiskPercent <= 0 || limits.MaxRiskPercent > 2 { return Decision{}, errors.New("risk limits outside permitted development bounds") }

	score := 50.0 + 0.20*clamp(s.TrendScore,-100,100) + 0.20*clamp(s.MomentumScore,-100,100) + 0.15*clamp(s.VolumeScore,-100,100) + 0.10*clamp(s.VolatilityScore,-100,100)
	reasons := []string{}
	warnings := []string{}
	switch s.Segment {
	case Futures:
		score += 0.20*clamp(s.OpenInterestScore,-100,100)
		reasons = append(reasons,"Futures score includes trend, momentum, volume, volatility and open-interest confirmation.")
	case Options:
		score += 0.10*clamp(s.OpenInterestScore,-100,100)
		score += 0.05*clamp((50-s.IVPercentile)*2,-100,100)
		if s.Delta == 0 { warnings=append(warnings,"Option delta is missing; contract selection cannot be validated.") }
		if math.Abs(s.Delta)>1 { return Decision{}, errors.New("option delta must be between -1 and 1") }
		reasons = append(reasons,"Options score includes open-interest confirmation and an IV-percentile adjustment; Greeks and contract selection require validation.")
	case Equity:
		reasons = append(reasons,"Equity score uses trend, momentum, volume and volatility features.")
	}
	score = clamp(score,0,100)
	if s.SpreadPercent > limits.MaxSpreadPercent { warnings=append(warnings,"Spread exceeds configured risk limit.") }
	if s.DataTimestamp == "" { warnings=append(warnings,"Market-data timestamp is missing; freshness is unverified.") }
	action := "NO_TRADE"
	if s.SpreadPercent <= limits.MaxSpreadPercent && score >= limits.MinConfidence+10 { action="PAPER_CANDIDATE" } else if s.SpreadPercent <= limits.MaxSpreadPercent && score >= limits.MinConfidence { action="WATCH" }
	if s.Segment == Options && (s.IVPercentile < 0 || s.IVPercentile > 100) { action="NO_TRADE"; warnings=append(warnings,"IV percentile must be between 0 and 100.") }
	if len(warnings)>0 && action=="PAPER_CANDIDATE" { action="WATCH" }
	return Decision{Segment:s.Segment,Symbol:s.Symbol,Action:action,Score:math.Round(score*100)/100,Confidence:math.Round(score*100)/100,Reasons:reasons,Warnings:warnings,ExecutionEnabled:false,Mode:"research_only"},nil
}
func clamp(v,lo,hi float64)float64{if v<lo{return lo};if v>hi{return hi};return v}
