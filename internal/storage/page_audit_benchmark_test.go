package storage

import (
 "context"
 "fmt"
 "path/filepath"
 "testing"
 "time"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/sitemap"
)

func largeAuditFixture(t testing.TB, size int)(*DB,int64,map[string]bool){
 t.Helper()
 db,e:=Open(filepath.Join(t.TempDir(),"large-audit.db"));if e!=nil{t.Fatal(e)}
 t.Cleanup(func(){db.Close()})
 id,e:=db.CreateMonitor("Example","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 ctx:=context.Background()
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.ConfigureRobots(id,true);e!=nil{t.Fatal(e)}
 if e=db.RecordRobotsForSite(ctx,id,"https://example.com","User-agent: *\nAllow: /");e!=nil{t.Fatal(e)}
 urls:=make([]string,size)
 matches:=make(map[string]bool,size/4)
 for i:=range urls{urls[i]=fmt.Sprintf("https://example.com/page/%06d",i)}
 if e=db.RecordSitemap(ctx,id,urls,1);e!=nil{t.Fatal(e)}
 rules:=pageaudit.DiagnoseRobots(pageaudit.ParseSEO("<meta name=robots content=index>",nil),true,true,true)
 for i,raw:=range urls{
  if i%4==0{continue}
  v:=PageAuditResult{URL:raw,Status:200,Title:"Example page",IsHTML:true,ExtendedKnown:true,Description:"Example description",DescriptionCount:1,DescriptionLength:19,H1:"Example",HeadingCounts:[6]int{1},
   Redirects:NewPageRedirectSnapshot(sitemap.PageTrace{Status:200,FinalURL:raw},nil),
   Indexability:&PageIndexability{ResponseURL:raw,Canonical:pageaudit.CanonicalDiagnosis{Status:pageaudit.CanonicalSelf,Target:raw,HTMLCount:1},Robots:&rules}}
  if i%4==1{
   v.Indexability.Canonical.Status=pageaudit.CanonicalOther
   v.Indexability.Canonical.Target=urls[i-1]
   matches[raw]=true
  }
  if e=db.SavePageAudit(ctx,id,v);e!=nil{t.Fatal(e)}
 }
 return db,id,matches
}

func verifyLargeSummary(t testing.TB, s PotentialIndexSummary, size int){
 t.Helper()
 if s.Total!=size||s.Checked!=size*3/4||s.Unchecked!=size/4{t.Fatalf("unexpected coverage %+v",s)}
 for _,c:=range []PotentialIndexCounts{s.All,s.Googlebot,s.Yandex}{
  if c.Indexable+c.Noindex+c.CrawlBlocked+c.Noncanonical+c.Redirect+c.Unavailable+c.Unknown!=size{t.Fatalf("status totals %+v",c)}
  if c.Incomplete<0||c.Incomplete>size{t.Fatalf("incomplete count %+v",c)}
 }
}

func verifyLargePage(t testing.TB,p PageAuditPage,matches map[string]bool){
 t.Helper()
 if p.Total!=len(matches)||p.Page!=2||len(p.Results)!=25||!p.HasPrevious||!p.HasNext{t.Fatalf("unexpected page: total=%d page=%d count=%d",p.Total,p.Page,len(p.Results))}
 for _,v:=range p.Results{if !matches[v.URL]||!v.ExtendedKnown{t.Fatalf("unexpected result %+v",v)}}
}

func TestLargeSEOAudit(t *testing.T){
 const size=1000
 db,id,matches:=largeAuditFixture(t,size)
 rows,e:=db.PageConflictObservations(context.Background(),id,time.Now());if e!=nil{t.Fatal(e)}
 verifyLargeSummary(t,SummarizePotentialIndexability(rows),size)
 p,e:=db.PageAuditFilteredURLs(PageAuditFilter{MonitorID:id,Status:"all",Page:2,PageSize:25},matches);if e!=nil{t.Fatal(e)}
 verifyLargePage(t,p,matches)
}

func BenchmarkLargeSEOAudit(b *testing.B){
 for _,size:=range []int{1000,5000}{
  b.Run(fmt.Sprintf("URLs_%d",size),func(b *testing.B){
   db,id,matches:=largeAuditFixture(b,size)
   ctx:=context.Background()
   now:=time.Now()
   b.Run("ObservationsAndSummary",func(b *testing.B){
    b.ReportAllocs()
    for i:=0;i<b.N;i++{
     rows,e:=db.PageConflictObservations(ctx,id,now);if e!=nil{b.Fatal(e)}
     verifyLargeSummary(b,SummarizePotentialIndexability(rows),size)
    }
   })
   b.Run("FilteredPage",func(b *testing.B){
    b.ReportAllocs()
    for i:=0;i<b.N;i++{
     p,e:=db.PageAuditFilteredURLs(PageAuditFilter{MonitorID:id,Status:"all",Page:2,PageSize:25},matches);if e!=nil{b.Fatal(e)}
     verifyLargePage(b,p,matches)
    }
   })
  })
 }
}
