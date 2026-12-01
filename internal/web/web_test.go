package web

import (
	"html/template"
	"bytes"
	"example.com/site-observatory/internal/version"
 "net/http"
 "net/http/httptest"
 "strings"
	"testing"
)

func TestTemplatesParse(t *testing.T) {
	_, err := template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
}

func TestRoutesDoNotConflictWithAPI(t *testing.T) {
 s:=&Server{mux:http.NewServeMux()}
 // Regression: a methodless /api/v1/ overlaps GET / and panics
 // when registered with the Go 1.22+ ServeMux.
 s.routes()
 cases:=[]struct{method,path,want string}{
  {"GET","/","GET /"},
  {"GET","/api/v1/summary","GET /api/v1/"},
  {"GET","/api/v1/monitors","GET /api/v1/"},
  {"POST","/api/v1/summary",""},
 }
 for _,tc:=range cases{
  req:=httptest.NewRequest(tc.method,tc.path,nil)
  _,pattern:=s.mux.Handler(req)
  if pattern!=tc.want{t.Errorf("%s %s: matched %q, want %q",tc.method,tc.path,pattern,tc.want)}
 }
}

func TestFooterCreditsProjectAuthor(t *testing.T) {
  content, err := assets.ReadFile("templates/layout.html")
  if err != nil { t.Fatal(err) }
  footer := string(content)
  if !strings.Contains(footer, "https://maksimdedov.ru/") || !strings.Contains(footer, "Maksim Dedov") {
    t.Fatal("footer is missing project author attribution")
  }
  if !strings.Contains(footer, `rel="noopener noreferrer"`) {
    t.Fatal("external author link needs safe rel attributes")
  }
}

func TestFooterUsesCurrentVersion(t *testing.T) {
	tpl, err := template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets, "templates/*.html")
	if err != nil { t.Fatal(err) }
	var out bytes.Buffer
	if err := tpl.ExecuteTemplate(&out, "foot", nil); err != nil { t.Fatal(err) }
	if !strings.Contains(out.String(), "Site Observatory "+version.Current+" (beta) · Go + SQLite") {
		t.Fatal("footer must display current application version")
	}
	if strings.Contains(out.String(), "Самостоятельное размещение") {
		t.Fatal("obsolete footer text")
	}
}
