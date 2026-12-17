package main

import (
 "encoding/xml"
 "errors"
 "io"
 "net/http"
 "net/url"
 "os"
 "sort"
 "strings"
 "time"
 )

type newsItem struct {
 Title string `json:"title"`
 Link string `json:"link"`
 Published string `json:"published"`
 Source string `json:"source"`
 Sentiment string `json:"sentiment"`
}
type rssDoc struct { Channel struct { Title string `xml:"title"`; Items []struct { Title string `xml:"title"`; Link string `xml:"link"`; PubDate string `xml:"pubDate"`; Description string `xml:"description"` } `xml:"item"` } `xml:"channel"` }
type atomDoc struct { Title string `xml:"title"`; Entries []struct { Title string `xml:"title"`; Links []struct { Href string `xml:"href,attr"`; Rel string `xml:"rel,attr"` } `xml:"link"`; Updated string `xml:"updated"`; Published string `xml:"published"`; Summary string `xml:"summary"` } `xml:"entry"` }

func sentiment(s string) string {
 s=strings.ToLower(s); p,n:=0,0
 for _,w:=range []string{"growth","profit","surge","strong","upgrade","record","positive","beats","expansion"} { if strings.Contains(s,w){p++} }
 for _,w:=range []string{"loss","fraud","decline","fall","weak","downgrade","probe","default","negative","misses"} { if strings.Contains(s,w){n++} }
 if p>n{return "positive"}; if n>p{return "negative"}; return "neutral"
}

func parseNewsFeed(data []byte, source string) ([]newsItem,error) {
 var rss rssDoc
 if err:=xml.Unmarshal(data,&rss); err==nil && (rss.Channel.Title!="" || len(rss.Channel.Items)>0) {
  out:=[]newsItem{}; for _,v:=range rss.Channel.Items { title:=strings.TrimSpace(v.Title); if title==""{continue}; out=append(out,newsItem{title,strings.TrimSpace(v.Link),strings.TrimSpace(v.PubDate),source,sentiment(title+" "+v.Description)}) }; return out,nil
 }
 var atom atomDoc; if err:=xml.Unmarshal(data,&atom); err!=nil{return nil,err}
 out:=[]newsItem{}; for _,v:=range atom.Entries { title:=strings.TrimSpace(v.Title); if title==""{continue}; link:=""; for _,l:=range v.Links {if l.Rel==""||l.Rel=="alternate"{link=l.Href;break}}; published:=v.Published; if published==""{published=v.Updated}; out=append(out,newsItem{title,link,published,source,sentiment(title+" "+v.Summary)}) }; return out,nil
}

func serveNews(w http.ResponseWriter,r *http.Request) {
 feeds:=strings.Split(os.Getenv("NEWS_RSS_URLS"),","); items:=[]newsItem{}; seen:=map[string]bool{}; configured,failed:=0,0
 client:=&http.Client{Timeout:8*time.Second,CheckRedirect:func(req *http.Request,via []*http.Request)error{if len(via)>=3{return errors.New("redirect limit")};return nil}}
 for _,feed:=range feeds {
  feed=strings.TrimSpace(feed); if feed==""{continue}; u,err:=url.Parse(feed); if err!=nil||(u.Scheme!="https"&&u.Scheme!="http")||u.Host==""{failed++;continue}; configured++
  req,err:=http.NewRequestWithContext(r.Context(),http.MethodGet,feed,nil); if err!=nil{failed++;continue}; req.Header.Set("User-Agent","AlphaForgeNews/1.0")
  resp,err:=client.Do(req); if err!=nil{failed++;continue}; data,readErr:=io.ReadAll(io.LimitReader(resp.Body,2<<20)); resp.Body.Close(); if readErr!=nil||resp.StatusCode<200||resp.StatusCode>=300{failed++;continue}
  parsed,err:=parseNewsFeed(data,u.Hostname()); if err!=nil{failed++;continue}; for _,it:=range parsed {key:=strings.ToLower(it.Link);if key==""{key=strings.ToLower(it.Title)};if seen[key]{continue};seen[key]=true;items=append(items,it)}
 }
 sort.SliceStable(items,func(i,j int)bool{return items[i].Published>items[j].Published}); if len(items)>100{items=items[:100]}
 writeJSON(w,http.StatusOK,map[string]any{"items":items,"configuredFeeds":configured,"failedFeeds":failed,"count":len(items)})
}
