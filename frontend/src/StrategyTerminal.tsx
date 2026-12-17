import { useState } from "react";
import { Activity, BrainCircuit, ShieldCheck, TrendingUp, Layers3, Sparkles } from "lucide-react";

const engines = [
  { id:"EQUITY", title:"Equity AI", desc:"Share selection, trend and momentum confirmation, volume expansion and disciplined exits.", metrics:["Trend & momentum","Relative volume","Volatility regime","Position sizing"] },
  { id:"FUTURES", title:"Futures AI", desc:"Directional futures opportunities with open-interest confirmation and exposure controls.", metrics:["Trend structure","Open interest","Basis & rollover (pending feed)","Expiry risk"] },
  { id:"OPTIONS", title:"Options AI", desc:"Options-chain intelligence for contract selection, Greeks, volatility and defined-risk strategies.", metrics:["Option chain & OI","IV percentile","Delta / Greeks","Spread & expiry risk"] }
];
export default function StrategyTerminal(){
 const [active,setActive]=useState("EQUITY");
 const [mode]=useState("RESEARCH / PAPER ONLY");
 const selected=engines.find(x=>x.id===active)!;
 return <section className="strategy-terminal">
  <div className="strategy-heading"><div><div className="eyebrow cyan">ALPHAFORGE / AUTONOMOUS INTELLIGENCE</div><h2>AI Strategy Command</h2><p>Three specialised trading engines. One shared risk and execution-control layer.</p></div><span className="strategy-mode"><i/> {mode}</span></div>
  <div className="strategy-tabs">{engines.map(e=><button key={e.id} className={active===e.id?"selected":""} onClick={()=>setActive(e.id)}><span>{e.id}</span><b>{e.title}</b></button>)}</div>
  <div className="strategy-detail"><div className="strategy-copy"><div className="eyebrow">SPECIALISED ENGINE</div><h3>{selected.title}</h3><p>{selected.desc}</p><div className="strategy-metrics">{selected.metrics.map(m=><span key={m}><ShieldCheck size={13}/>{m}</span>)}</div></div><div className="strategy-score"><BrainCircuit size={23}/><b>Awaiting validated market feed</b><small>No synthetic prices or fabricated signals</small></div></div>
  <div className="strategy-control-grid"><article><div><Activity/><span>Signal pipeline</span></div><b>Architecture foundation</b><small>Feature validation → scoring → risk gate</small></article><article><div><ShieldCheck/><span>Risk governor</span></div><b>Execution locked</b><small>Capital, exposure, loss and kill-switch controls</small></article><article><div><TrendingUp/><span>Performance lab</span></div><b>Backtesting next</b><small>Costs, slippage, drawdown and walk-forward tests</small></article><article><div><Layers3/><span>Broker adapter</span></div><b>ICICI Breeze</b><small>Market data and order lifecycle integration</small></article></div>
  <div className="strategy-foot"><Sparkles size={15}/> AlphaForge's edge is its strategy intelligence—not a duplicate broker terminal. Live execution remains disabled until validation and required approvals.</div>
 </section>
}
