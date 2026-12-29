package pageaudit

import (
 "fmt"
 "strings"
 "testing"
)

func TestParseSEOWithLinks(t *testing.T) {
 body := `<html><head><title>Title</title><base href="/catalog/"></head><body>
 <a href="part?b=2&amp;a=1#detail">Деталь <img alt="товара"></a>
 <a href="https://EXAMPLE.com:443/catalog/part?b=2&amp;a=1">duplicate</a>
 <a href="//other.example/path">External</a>
 <a href="/Empty"></a><a href="/Empty">Name</a>
 <a href="mailto:test@example.com">mail</a><a href="tel:123">phone</a>
 <a href="javascript:void(0)">script</a><a href="https://user:pass@example.com/secret">secret</a>
 <a href="#detail">base fragment</a>
 <area href="../map" alt="Map">
 <template><a href="/hidden">Hidden</a></template>
 <noscript><a href="/hidden2">Hidden</a></noscript>
 <!-- <a href="/hidden3">Hidden</a> -->
 </body></html>`
 seo := ParseSEOWithLinks(body,nil,"https://example.com","https://example.com/redirected/source")
 if seo.Title!="Title" || seo.Links==nil { t.Fatalf("SEO %+v",seo) }
 got:=seo.Links
 if got.ResponseURL!="https://example.com/redirected/source" || got.Truncated { t.Fatalf("snapshot %+v",got) }
 want:=[]DiscoveredLink{
  {URL:"https://example.com/catalog/part?b=2&a=1",Anchor:"Деталь товара",Internal:true},
  {URL:"https://other.example/path",Anchor:"External"},
  {URL:"https://example.com/Empty",Anchor:"Name",Internal:true},
  {URL:"https://example.com/catalog/",Anchor:"base fragment",Internal:true},
  {URL:"https://example.com/map",Anchor:"Map",Internal:true},
 }
 if len(got.Links)!=len(want) { t.Fatalf("links %+v",got.Links) }
 for i:=range want { if got.Links[i]!=want[i] { t.Errorf("link %d: %+v want %+v",i,got.Links[i],want[i]) } }
 if ParseSEO(body,nil).Links!=nil { t.Fatal("legacy parser unexpectedly collects links") }
}

func TestLinkResolutionAndLimits(t *testing.T) {
 snapshot:=ParseSEOWithLinks(`<a href="#here">anchor</a><a href="next/">next</a><a href="https://www.example.com/">www</a>`,nil,"https://example.com","https://example.com/dir/page").Links
 if len(snapshot.Links)!=2 || snapshot.Links[0].URL!="https://example.com/dir/next/" || snapshot.Links[1].Internal { t.Fatalf("links %+v",snapshot) }
 var body strings.Builder
 for i:=0;i<MaxPageLinks+1;i++ { fmt.Fprintf(&body,`<a href="/%d">item</a>`,i) }
 snapshot=ParseSEOWithLinks(body.String(),nil,"https://example.com","https://example.com/").Links
 if !snapshot.Truncated || len(snapshot.Links)!=MaxPageLinks { t.Fatalf("limits %+v",snapshot) }
 snapshot=ParseSEOWithLinks(`<base href="javascript:bad"><a href="relative">bad</a><a href="https://example.com/ok">ok</a>`,nil,"https://example.com","https://example.com/").Links
 if !snapshot.Truncated || len(snapshot.Links)!=1 { t.Fatalf("invalid base %+v",snapshot) }
}
