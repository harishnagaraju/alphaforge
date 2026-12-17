package main

import "testing"

func TestParseRSSFeed(t *testing.T) {
 xmlData:=[]byte("<rss><channel><title>Market</title><item><title>Company reports strong growth</title><link>https://example.com/a</link><pubDate>Wed, 17 Dec 2026 08:00:00 GMT</pubDate></item></channel></rss>")
 got,err:=parseNewsFeed(xmlData,"example.com"); if err!=nil{t.Fatal(err)}; if len(got)!=1{t.Fatalf("got %d items",len(got))}; if got[0].Sentiment!="positive"{t.Fatalf("sentiment=%s",got[0].Sentiment)}; if got[0].Source!="example.com"{t.Fatalf("source=%s",got[0].Source)}
}
func TestParseAtomFeed(t *testing.T) {
 xmlData:=[]byte("<feed xmlns=\"http://www.w3.org/2005/Atom\"><title>Market</title><entry><title>Company faces probe</title><link rel=\"alternate\" href=\"https://example.com/b\"/><updated>2026-12-17T08:00:00Z</updated><summary>Regulatory investigation</summary></entry></feed>")
 got,err:=parseNewsFeed(xmlData,"example.org"); if err!=nil{t.Fatal(err)}; if len(got)!=1{t.Fatalf("got %d items",len(got))}; if got[0].Link!="https://example.com/b"{t.Fatalf("link=%s",got[0].Link)}; if got[0].Sentiment!="negative"{t.Fatalf("sentiment=%s",got[0].Sentiment)}
}
func TestSentimentNeutral(t *testing.T){if got:=sentiment("Company announces quarterly update");got!="neutral"{t.Fatalf("got %s",got)}}
