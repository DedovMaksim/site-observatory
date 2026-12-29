package storage

import (
 "context"
 "path/filepath"
 "testing"

 "example.com/site-observatory/internal/pageaudit"
)

func TestPageLinkInventoryLifecycle(t *testing.T) {
 path:=filepath.Join(t.TempDir(),"links.db")
 db,err:=Open(path); if err!=nil { t.Fatal(err) }; defer func(){ db.Close() }()
 ctx:=context.Background()
 site:="https://example.com"
 source:=site+"/a"
 id,err:=db.CreateMonitor("Example",site,60,10,true); if err!=nil {t.Fatal(err)}
 if err=db.ConfigureSitemap(id,true,site+"/sitemap.xml");err!=nil {t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,[]string{source},1);err!=nil {t.Fatal(err)}
 if err=db.ConfigurePageAudit(id,true);err!=nil {t.Fatal(err)}
 if got,err:=db.PageLinksForURL(id,source);err!=nil||got!=nil {t.Fatal(got,err)}
 item:=DuePage{MonitorID:id,SiteURL:site,URL:source}
 save:=func(body string,status int) {
  t.Helper()
  v:=PageAuditResult{URL:source,Status:status,IsHTML:true,LinkSiteURL:site}
  if status==200 {v.Links=pageaudit.ParseSEOWithLinks(body,nil,site,source).Links}
  if err:=db.SaveQueuedPageAudit(ctx,item,v);err!=nil {t.Fatal(err)}
 }
 read:=func() *PageLinkInventory {
  t.Helper()
  got,err:=db.PageLinksForURL(id,source);if err!=nil||got==nil {t.Fatal(got,err)}
  return got
 }
 save(`<a href="/one">One</a><a href="/one">Duplicate</a><a href="https://other.example/">Other</a>`,200)
 got:=read()
 if !got.Fresh||got.Truncated||len(got.Links)!=2||got.Links[0].Anchor!="One" {t.Fatal(got)}
 save("",503)
 got=read()
 if got.Fresh||len(got.Links)!=2 {t.Fatal(got)}
 if err=db.Close();err!=nil {t.Fatal(err)}
 db,err=Open(path);if err!=nil {t.Fatal(err)}
 if got=read();got.Fresh||len(got.Links)!=2 {t.Fatal(got)}
 save(`<a href="/replacement">New</a>`,200)
 got=read()
 if !got.Fresh||len(got.Links)!=1||got.Links[0].URL!=site+"/replacement" {t.Fatal(got)}
 save("<html>No links</html>",200)
 if got=read();!got.Fresh||len(got.Links)!=0 {t.Fatal(got)}
 save(`<a href="/one">One</a>`,200)
 if err=db.RecordSitemap(ctx,id,[]string{},1);err!=nil {t.Fatal(err)}
 // An in-flight check of a removed sitemap source must not restore edges.
 save(`<a href="/stale">Stale</a>`,200)
 if got,err=db.PageLinksForURL(id,source);err!=nil||got!=nil {t.Fatal(got,err)}
 if err=db.RecordSitemap(ctx,id,[]string{source},1);err!=nil {t.Fatal(err)}
 save(`<a href="/one">One</a>`,200)
 if err=db.UpdateMonitor(id,"Changed","https://another.example",60,10,true);err!=nil {t.Fatal(err)}
 if got,err=db.PageLinksForURL(id,source);err!=nil||got!=nil {t.Fatal(got,err)}
}
func TestBoundedPageLinksQuota(t *testing.T) {
 snapshot:=&pageaudit.LinkSnapshot{Links:[]pageaudit.DiscoveredLink{
  {URL:"https://example.com/a"},{URL:"https://example.com/a"},{URL:"https://example.com/b"},
 }}
 got,truncated:=boundedPageLinks(snapshot,1)
 if len(got)!=1||!truncated {t.Fatal(got,truncated)}
 got,truncated=boundedPageLinks(snapshot,2)
 if len(got)!=2||truncated {t.Fatal(got,truncated)}
}
