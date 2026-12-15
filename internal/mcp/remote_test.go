package mcp

import (
 "fmt"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"

 "example.com/site-observatory/internal/observatory"
)

func TestRemoteServiceRoutes(t *testing.T) {
 var requests []string
 srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Method!="GET" || r.Header.Get("Authorization")!="Bearer test-key" { t.Errorf("unexpected method or authorization") }
  requests=append(requests,r.URL.RequestURI())
  w.Header().Set("Content-Type","application/json")
  switch r.URL.Path {
  case "/api/v1/monitors": fmt.Fprint(w,`{"monitors":[]}`)
  case "/api/v1/domains": fmt.Fprint(w,`{"domains":[]}`)
  case "/api/v1/incidents": fmt.Fprint(w,`{"incidents":[]}`)
  case "/api/v1/monitors/7/seo-issues": fmt.Fprint(w,`{"issues":[],"total":4,"offset":2}`)
  default: fmt.Fprint(w,`{}`)
  }
 }))
 defer srv.Close()
 s,err:=NewRemoteService(srv.URL,"test-key")
 if err!=nil {t.Fatal(err)}
 s.client.Transport=srv.Client().Transport
 calls:=[]func()error{
  func()error{_,e:=s.Summary();return e},
  func()error{_,e:=s.Monitors();return e},
  func()error{_,e:=s.MonitorDetail(7);return e},
  func()error{_,e:=s.Incidents(7,25);return e},
  func()error{_,e:=s.SEOIssues(7,10);return e},
  func()error{_,e:=s.SEOIssuesPage(7,observatory.SEOFilter{Limit:2,Offset:2,Description:"missing",H1:"multiple",ExtendedIssue:"all"});return e},
  func()error{_,e:=s.Domains();return e},
 }
 for _,call:=range calls {if err:=call();err!=nil{t.Fatal(err)}}
 want:=[]string{"/api/v1/summary","/api/v1/monitors","/api/v1/monitors/7","/api/v1/incidents?limit=25&monitor_id=7","/api/v1/monitors/7/seo-issues?limit=10","/api/v1/monitors/7/seo-issues?description=missing&extended_issue=all&h1=multiple&limit=2&offset=2","/api/v1/domains"}
 if strings.Join(requests,"\n")!=strings.Join(want,"\n"){t.Fatalf("unexpected routes: %v",requests)}
}

func TestRemoteServiceRejectsUnsafeConfig(t *testing.T) {
 for _,base:=range []string{"http://example.org","https://user:pass@example.org","https://example.org/path","https://example.org?token=x","https://example.org#fragment",""} {
  if _,err:=NewRemoteService(base,"test-key");err==nil{t.Errorf("accepted unsafe origin %q",base)}
 }
 if _,err:=NewRemoteService("https://example.org","");err==nil{t.Fatal("accepted empty key")}
}

func TestRemoteServiceTransportErrors(t *testing.T) {
 for _,status:=range []int{http.StatusUnauthorized,http.StatusFound,http.StatusInternalServerError,http.StatusOK}{
  t.Run(fmt.Sprint(status),func(t *testing.T){
   srv:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
    if r.URL.Path!="/api/v1/summary"{t.Error("redirect followed")}
    w.Header().Set("Location","/unexpected")
    w.WriteHeader(status)
    fmt.Fprint(w,"invalid JSON containing test-key")
   }))
   defer srv.Close()
   s,err:=NewRemoteService(srv.URL,"test-key")
   if err!=nil{t.Fatal(err)}
   if _,err=s.Summary();err==nil{t.Fatal("accepted untrusted certificate")}
   s.client.Transport=srv.Client().Transport
   if _,err=s.Summary();err==nil||strings.Contains(err.Error(),"test-key"){t.Fatalf("unexpected error: %v",err)}
  })
 }
}
