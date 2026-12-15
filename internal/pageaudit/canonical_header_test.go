package pageaudit

import (
 "net/http"
 "strings"
 "testing"
)

func TestCanonicalLinks(t *testing.T){
 h:=http.Header{"Link":[]string{
  `</image>; rel=preload, </a,b>; title="hello, \"world\""; REL="alternate CANONICAL", </b>; rel=canonical`,
  `</c>; rel="canonical"; anchor="/other", <>; rel=canonical, </ignored>; rel=alternate; rel=canonical`,
 }}
 got:=ParseSEO("<link rel='canonical' href='/html'>",h)
 r:=got.HeaderCanonicals
 if got.Canonical!="/html"||r.Count!=4||len(r.Links)!=4||r.Malformed||r.Truncated {t.Fatalf("unexpected: %+v",got)}
 for i,want:=range []string{"/a,b","/b","/c",""} {
  if r.Links[i].Href!=want||r.Links[i].Anchored!=(i==2){t.Fatalf("link %d: %+v",i,r.Links[i])}
 }
}

func TestCanonicalLinkMalformed(t *testing.T){
 for _,bad:=range []string{"<broken","</a>; rel=\"canonical","</a>; rel","</a> junk"} {
  r:=ParseCanonicalLinks(http.Header{"Link":[]string{"</ok>; rel=canonical, "+bad,"</next>; rel=canonical"}})
  if !r.Malformed||r.Count!=2 {t.Fatalf("%q: %+v",bad,r)}
 }
}

func TestCanonicalLinkBounds(t *testing.T){
 r:=ParseCanonicalLinks(http.Header{"Link":[]string{"<"+strings.Repeat("x",3000)+">; rel=canonical"+strings.Repeat(", </a>; rel=canonical",40)}})
 if r.Count!=41||len(r.Links)!=maxHeaderCanonicals||!r.Truncated||!r.Links[0].Oversized||len(r.Links[0].Href)!=2048 {t.Fatalf("unexpected: %+v",r)}
}

func TestCanonicalLinkHeaderOnly(t *testing.T){
 got:=ParseSEO("",http.Header{"Link":[]string{"</file.pdf>; rel=canonical"}})
 if got.Canonical!=""||got.HeaderCanonicals.Count!=1 {t.Fatalf("unexpected: %+v",got)}
}
