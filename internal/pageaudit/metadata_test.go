package pageaudit

import (
 "net/http"
 "strings"
 "unicode/utf8"
 "testing"
)
func TestParseSEO(t *testing.T){
 body:=`<!doctype html><html><head><title>Recipe &amp; Spices</title><link href='https://example.com/canonical' rel='canonical'><meta content="index, follow" name="robots"></head></html>`
 got:=ParseSEO(body,http.Header{"X-Robots-Tag":[]string{"noindex, nofollow"}})
 if got.Title!="Recipe & Spices" || got.Canonical!="https://example.com/canonical" || !Noindex(got.Robots){t.Fatalf("metadata %+v",got)}
}
func TestNoindex(t *testing.T){
 if Noindex("index,follow"){t.Fatal("index is not noindex")}
 if !Noindex("googlebot: noindex, follow"){t.Fatal("noindex not detected")}
}

func TestParseSEOHTMLTree(t *testing.T) {
 body := `<!doctype html><html><head>
 <!-- <title>Wrong</title><meta name="robots" content="noindex"> -->
 <script>const text = '<link rel="canonical" href="wrong">';</script>
 <TITLE>  Специи &amp; травы </TITLE>
 <link REL="alternate CANONICAL" href="https://example.com/?a=1&amp;b=2">
 <meta NAME="robots" content="index, follow">
 </head><body><template><meta name="robots" content="noindex"></template>
 <svg><title>SVG title</title></svg></body></html>`
 got := ParseSEO(body, nil)
 if got.Title != "Специи & травы" || got.Canonical != "https://example.com/?a=1&b=2" || Noindex(got.Robots) {
  t.Fatalf("unexpected metadata: %+v", got)
 }
}

func TestParseSEOLimitsAndHeader(t *testing.T) {
 body := "<title>" + strings.Repeat("я", 201) + "</title><meta name='robots' content='" + strings.Repeat("x", 1200) + "'>"
 got := ParseSEO(body, http.Header{"X-Robots-Tag": []string{"noindex"}})
 if len(got.Title)>400 || !utf8.ValidString(got.Title) || len(got.Robots)>1000 || !Noindex(got.Robots) {
  t.Fatalf("invalid limits or lost directive: %+v", got)
 }
}

func TestParseSEOHeaderOnly(t *testing.T) {
 got := ParseSEO("", http.Header{"X-Robots-Tag": []string{"noindex"}})
 if !Noindex(got.Robots) || got.Title!="" || got.Canonical!="" {
  t.Fatalf("unexpected metadata: %+v", got)
 }
}

func TestParseSEODescription(t *testing.T) {
 cases := []struct{
  name, body, want string
  count, length int
 }{
  {"absent", "<title>Test</title>", "", 0, 0},
  {"empty", "<meta name='description' content='  '>", "", 1, 0},
  {"missing content", "<meta name='description'>", "", 1, 0},
  {"case entities and whitespace", "<META NAME='DESCRIPTION' CONTENT='  Чай &amp;  кофе  '>", "Чай & кофе", 1, 10},
  {"multiple", "<meta name='description' content='First'><meta name='description' content='Second'>", "First", 2, 5},
  {"first empty", "<meta name='description'><meta name='description' content='Second'>", "", 2, 0},
  {"ignored", "<!-- <meta name='description' content='wrong'> --><meta property='og:description' content='social'><template><meta name='description' content='template'></template>", "", 0, 0},
 }
 for _, tc := range cases {
  t.Run(tc.name, func(t *testing.T) {
   got := ParseSEO(tc.body, nil)
   if got.Description != tc.want || got.DescriptionCount != tc.count || got.DescriptionLength != tc.length {
    t.Fatalf("description %q, count %d, length %d; want %q, %d, %d", got.Description, got.DescriptionCount, got.DescriptionLength, tc.want, tc.count, tc.length)
   }
  })
 }
}

func TestParseSEODescriptionLong(t *testing.T) {
 value := strings.Repeat("я", 1500)
 got := ParseSEO("<meta name='description' content='"+value+"'>", nil)
 if got.DescriptionCount != 1 || got.DescriptionLength != 1500 || len(got.Description) != 2048 || !utf8.ValidString(got.Description) {
  t.Fatalf("invalid description limits: count=%d length=%d bytes=%d", got.DescriptionCount, got.DescriptionLength, len(got.Description))
 }
}

func TestParseSEOHeadings(t *testing.T) {
 body := `<html><body>
 <h1>Специи <span>&amp; травы</span></h1>
 <h2>Раздел</h2><h4>Подраздел</h4>
 <h2>Другой раздел</h2><h3> </h3>
 <h5><img alt="Фото"></h5><h6><script>ignored</script></h6>
 <h1>Второй</h1>
 <!-- <h1>ignored</h1> -->
 <template><h1>ignored</h1></template>
 </body></html>`
 got := ParseSEO(body, nil)
 if got.H1 != "Специи & травы" || got.HeadingCounts != [6]int{2,2,1,1,1,1} || got.EmptyHeadings != 2 || got.HeadingLevelSkips != 2 {
  t.Fatalf("unexpected headings: %+v", got)
 }
}

func TestParseSEOHeadingsMissingAndEmpty(t *testing.T) {
 for _, tc := range []struct{body string; counts [6]int; empty int}{
  {"<p>Text</p>", [6]int{}, 0},
  {"<h2>Section</h2>", [6]int{0,1}, 0},
  {"<h1></h1><h1>Second</h1>", [6]int{2}, 1},
 } {
  got := ParseSEO(tc.body,nil)
  if got.H1 != "" || got.HeadingCounts != tc.counts || got.EmptyHeadings != tc.empty || got.HeadingLevelSkips != 0 {
   t.Fatalf("unexpected headings: %+v", got)
  }
 }
}

func TestParseSEOHeadingTextLimit(t *testing.T) {
 got := ParseSEO("<h1>"+strings.Repeat("я", 600)+"</h1>",nil)
 if len(got.H1)!=1024 || !utf8.ValidString(got.H1) || got.HeadingCounts[0]!=1 {
  t.Fatalf("invalid H1 limit: %+v",got)
 }
}

func TestParseSEOHeadingLineBreak(t *testing.T) {
 got := ParseSEO("<h1>One<br>Two <img alt='Three'></h1>",nil)
 if got.H1!="One Two Three" || got.EmptyHeadings!=0 {
  t.Fatalf("unexpected heading text: %+v",got)
 }
}

func TestHTMLCanonicalDeclarations(t *testing.T) {
 body := `<html><head><base href="/catalog/"><base href="/ignored/">
 <link rel="canonical" href=" "><link rel="CANONICAL alternate" href="item?a=1&amp;b=2">
 <link rel="canonical" href="item?a=1&amp;b=2"><link rel="canonical">
 <!-- <link rel="canonical" href="ignored"> -->
 <template><link rel="canonical" href="ignored"></template></head>
 <body><link rel="canonical" href="/body/"></body></html>`
 got := ParseSEO(body,nil)
 if got.Canonical!="item?a=1&b=2" || got.HTMLCanonicalCount!=4 || got.HTMLCanonicalOutsideHead!=1 || !got.HTMLBaseSeen || got.HTMLBaseHref!="/catalog/" || got.HTMLCanonicalsTruncated {
  t.Fatalf("unexpected canonical metadata: %+v",got)
 }
 want:=[]string{"","item?a=1&b=2","item?a=1&b=2",""}
 if len(got.HTMLCanonicals)!=len(want){t.Fatalf("canonical declarations: %+v",got.HTMLCanonicals)}
 for i,v:=range want{if got.HTMLCanonicals[i].Href!=v || got.HTMLCanonicals[i].Oversized{t.Fatalf("canonical %d: %+v",i,got.HTMLCanonicals[i])}}
}
func TestHTMLCanonicalBounds(t *testing.T) {
 body:="<head><link rel='canonical' href='"+strings.Repeat("я",1500)+"'>"+strings.Repeat("<link rel='canonical' href='/a'>",40)+"</head>"
 got:=ParseSEO(body,nil)
 if got.HTMLCanonicalCount!=41 || len(got.HTMLCanonicals)!=maxHTMLCanonicals || !got.HTMLCanonicalsTruncated || !got.HTMLCanonicals[0].Oversized || len(got.HTMLCanonicals[0].Href)>2048 || !utf8.ValidString(got.HTMLCanonicals[0].Href){t.Fatalf("unexpected canonical bounds: %+v",got)}
}
func TestHTMLCanonicalAbsent(t *testing.T) {
 got:=ParseSEO("<title>Test</title>",nil)
 if got.HTMLCanonicalCount!=0 || len(got.HTMLCanonicals)!=0 || got.HTMLBaseSeen || got.HTMLCanonicalsTruncated {t.Fatalf("unexpected declarations: %+v",got)}
}
