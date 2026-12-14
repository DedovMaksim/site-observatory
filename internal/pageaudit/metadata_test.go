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
