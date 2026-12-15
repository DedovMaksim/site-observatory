package web

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "net/url"
 "path/filepath"
 "strings"
 "testing"

 "example.com/site-observatory/internal/auth"
 "example.com/site-observatory/internal/monitor"
 "example.com/site-observatory/internal/storage"
)

func TestRecrawlWebAuthenticationAndRendering(t *testing.T){
 dir:=t.TempDir()
 db,e:=storage.Open(filepath.Join(dir,"web.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 mgr,e:=auth.New(dir,false);if e!=nil{t.Fatal(e)}
 s,e:=New(db,mgr,monitor.Checker{},nil);if e!=nil{t.Fatal(e)}
 ctx:=context.Background()
 id,e:=db.CreateMonitor("Example","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 u:="https://example.com/a"
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.RecordSitemap(ctx,id,[]string{u},1);e!=nil{t.Fatal(e)}
 if e=db.ConfigurePageAudit(id,true);e!=nil{t.Fatal(e)}
 if e=db.SavePageAudit(ctx,id,storage.PageAuditResult{URL:u,Status:200,IsHTML:true,ExtendedKnown:true,Title:"Title",Description:"<script>alert(1)</script>",DescriptionLength:25,DescriptionCount:1,H1:"Heading",HeadingCounts:[6]int{1}});e!=nil{t.Fatal(e)}
 session:=mgr.Session()
 request:=func(method,path string,form url.Values,logged bool,origin string)*httptest.ResponseRecorder{
  t.Helper()
  req:=httptest.NewRequest(method,path,strings.NewReader(form.Encode()))
  req.Header.Set("Content-Type","application/x-www-form-urlencoded")
  if logged{req.AddCookie(&http.Cookie{Name:"so_session",Value:session})}
  if origin!=""{req.Header.Set("Origin",origin)}
  w:=httptest.NewRecorder();s.Handler().ServeHTTP(w,req);return w
 }
 path:="/pages/1/recrawl"
 form:=url.Values{"scope":{"url"},"url":{u},"filter":{"all"},"q":{"Title"},"page":{"1"}}
 if w:=request("POST",path,form,false,"");w.Code!=303||w.Header().Get("Location")!="/login"{t.Fatal(w.Code)}
 if w:=request("POST",path,form,true,"");w.Code!=403{t.Fatal(w.Code)}
 form.Set("csrf",mgr.CSRF(session))
 if w:=request("POST",path,form,true,"https://evil.example");w.Code!=403{t.Fatal(w.Code)}
 form.Set("url","https://example.org/unknown")
 if w:=request("POST",path,form,true,"");w.Code!=404{t.Fatal(w.Code)}
 form.Set("url",u)
 if w:=request("POST",path,form,true,"");w.Code!=303||!strings.Contains(w.Header().Get("Location"),"q=Title"){t.Fatal(w.Code,w.Header())}
 w:=request("GET","/pages/1",nil,true,"")
 for _,want:=range []string{"Переобойти сайт","Перепроверить URL","В очереди: 1","Heading","&lt;script&gt;alert(1)&lt;/script&gt;","Изменения метаданных и статусов"}{if w.Code!=200||!strings.Contains(w.Body.String(),want){t.Fatalf("missing %q: %d %s",want,w.Code,w.Body.String())}}
 for _,marker:=range []string{"seo-progress-grid","seo-metric-card","seo-card-help","data-progress-bar=\"known\""}{if !strings.Contains(w.Body.String(),marker){t.Fatalf("missing compact UI marker %s",marker)}}
 if got:=strings.Count(w.Body.String(),`class="seo-info-icon"`);got!=11{t.Fatalf("expected 11 SVG help icons, got %d",got)}
 for _,filter:=range []string{"http","noindex","title","canonical","mismatch","description","h1","multiple-description","multiple-h1","empty-headings","heading-skips","extended-unknown"}{
  if !strings.Contains(w.Body.String(),"?filter="+filter+"#page-audit-results"){t.Fatalf("missing counter link %s",filter)}
  if filtered:=request("GET","/pages/1?filter="+filter,nil,true,"");filtered.Code!=200{t.Fatalf("filter %s: %d",filter,filtered.Code)}
 }
 if strings.Contains(w.Body.String(),"<script>alert(1)</script>"){t.Fatal("unescaped metadata")}
 if w:=request("GET","/pages/1/progress",nil,false,"");w.Code!=303{t.Fatal("progress auth",w.Code)}
 if w:=request("GET","/pages/999/progress",nil,true,"");w.Code!=404{t.Fatal("progress missing",w.Code)}
 w=request("GET","/pages/1/progress",nil,true,"")
 var progress pageProgressResponse
 if w.Code!=200||w.Header().Get("Cache-Control")!="no-store"||json.Unmarshal(w.Body.Bytes(),&progress)!=nil||progress.Total!=1||progress.Checked!=1||progress.Known!=1||progress.Manual.Pending!=1||!progress.ManualAllowed{t.Fatalf("unexpected progress: %d %s",w.Code,w.Body.String())}
 if e=db.ConfigurePageAudit(id,false);e!=nil{t.Fatal(e)}
 w=request("GET","/pages/1/progress",nil,true,"")
 if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&progress)!=nil||progress.ManualAllowed{t.Fatalf("disabled progress: %d %s",w.Code,w.Body.String())}
}
