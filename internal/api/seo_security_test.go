package api

import (
 "fmt"
 "net/http/httptest"
 "net/url"
 "path/filepath"
 "strings"
 "testing"

 "example.com/site-observatory/internal/storage"
)

func TestSEOAuthorizationBoundary(t *testing.T){
 db,e:=storage.Open(filepath.Join(t.TempDir(),"security.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 id,e:=db.CreateMonitor("Demo","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 key,e:=db.CreateAPIKey("security-test");if e!=nil{t.Fatal(e)}
 h:=New(db)
 for _,suffix:=range []string{"/indexability","/seo-page?url=https%3A%2F%2Fexample.com%2Fa","/seo-conflicts"}{
  path:=fmt.Sprintf("/api/v1/monitors/%d%s",id,suffix)
  for _,headers:=range [][]string{nil,{"Bearer invalid"},{"Bearer "+key,"Bearer invalid"},{"Bearer invalid","Bearer "+key}}{
   r:=httptest.NewRequest("GET",path,nil)
   for _,v:=range headers{r.Header.Add("Authorization",v)}
   q:=r.URL.Query();q.Set("token",key);r.URL.RawQuery=q.Encode()
   r.Header.Set("Cookie","token="+url.QueryEscape(key))
   w:=httptest.NewRecorder();h.ServeHTTP(w,r)
   if w.Code!=401||w.Header().Get("Cache-Control")!="no-store"||strings.Contains(w.Body.String(),key){t.Fatalf("authorization boundary: %d %s",w.Code,w.Body.String())}
  }
  r:=httptest.NewRequest("POST",path,nil);r.Header.Set("Authorization","Bearer "+key)
  w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  if w.Code!=405{t.Fatalf("expected read-only endpoint, got %d",w.Code)}
 }
}
