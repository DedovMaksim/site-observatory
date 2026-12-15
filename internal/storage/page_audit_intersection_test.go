package storage

import (
 "context"
 "fmt"
 "path/filepath"
 "reflect"
 "testing"
)

func TestDiagnosticIntersectionMatchesSQLPagination(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"intersection.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 id,e:=db.CreateMonitor("Example","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 ctx:=context.Background()
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 var urls []string
 matches:=map[string]bool{}
 for i:=0;i<63;i++{raw:=fmt.Sprintf("https://example.com/%03d",i);urls=append(urls,raw);matches[raw]=i%2==0}
 if e=db.RecordSitemap(ctx,id,urls,1);e!=nil{t.Fatal(e)}
 for i,raw:=range urls[:61]{
  v:=PageAuditResult{URL:raw,Status:200,Title:"sample",IsHTML:true,ExtendedKnown:true,H1:"heading",HeadingCounts:[6]int{1}}
  if i%7==0{v.Status=503}
  if i%3==0{v.Description="text";v.DescriptionLength=4;v.DescriptionCount=1}
  if e=db.SavePageAudit(ctx,id,v);e!=nil{t.Fatal(e)}
 }
 for _,status:=range []string{"all","http","description","extended-unknown"}{
  full,e:=db.PageAuditFiltered(PageAuditFilter{MonitorID:id,Status:status,Search:"example.com",PageSize:100});if e!=nil{t.Fatal(e)}
  expected:=[]PageAuditResult{}
  for _,v:=range full.Results{if matches[v.URL]{expected=append(expected,v)}}
  for _,number:=range []int{1,2,3,99}{
   p,e:=db.PageAuditFilteredURLs(PageAuditFilter{MonitorID:id,Status:status,Search:"example.com",Page:number,PageSize:5},matches);if e!=nil{t.Fatal(e)}
   maxPage:=max(1,(len(expected)+4)/5);page:=min(number,maxPage);start:=(page-1)*5;end:=min(start+5,len(expected))
   if p.Total!=len(expected)||p.Page!=page||p.HasPrevious!=(page>1)||p.HasNext!=(page<maxPage)||!reflect.DeepEqual(p.Results,expected[start:end]){t.Fatalf("%s page %d: unexpected result %+v",status,number,p)}
  }
 }
}
