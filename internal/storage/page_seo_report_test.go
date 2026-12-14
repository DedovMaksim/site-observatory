package storage

import (
 "context"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func TestDailySEOReportQuietPolicy(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"seo.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx:=context.Background()
 if e=db.SaveTelegram(TelegramSettings{Enabled:true,ChatID:"123",EncryptedToken:"test"});e!=nil{t.Fatal(e)}
 id,e:=db.CreateMonitor("Example","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 urls:=[]string{"https://example.com/a","https://example.com/b","https://example.com/c"}
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.RecordSitemap(ctx,id,urls,1);e!=nil{t.Fatal(e)}
 if e=db.ConfigurePageAudit(id,true);e!=nil{t.Fatal(e)}
 v:=PageAuditResult{URL:urls[0],Status:200,IsHTML:true,ExtendedKnown:true,Title:"title",Canonical:urls[0],Description:"text",DescriptionCount:1,DescriptionLength:4,H1:"heading",HeadingCounts:[6]int{1}}
 if e=db.SavePageAudit(ctx,id,v);e!=nil{t.Fatal(e)}
 v.Description="";v.DescriptionLength=0;v.DescriptionCount=0;v.H1="";v.HeadingCounts=[6]int{};v.EmptyHeadings=1
 if e=db.SavePageAudit(ctx,id,v);e!=nil{t.Fatal(e)}
 if e=db.SavePageAudit(ctx,id,v);e!=nil{t.Fatal(e)}
 if e=db.SavePageAudit(ctx,id,PageAuditResult{URL:urls[1],Status:200,Title:"old",Canonical:urls[1]});e!=nil{t.Fatal(e)}
 var n int
 if e=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox").Scan(&n);e!=nil||n!=0{t.Fatalf("unexpected immediate alerts %d %v",n,e)}
 if e=db.QueryRow("SELECT COUNT(*) FROM page_audit_alerts").Scan(&n);e!=nil||n!=0{t.Fatalf("unexpected pending alerts %d %v",n,e)}
 tx,e:=db.BeginTx(ctx,nil);if e!=nil{t.Fatal(e)}
 lines,e:=dailyReportLines(ctx,tx,time.Now(),"");tx.Rollback();if e!=nil{t.Fatal(e)}
 report:=strings.Join(lines,"\n")
 for _,want:=range []string{"Сайтов: 1; проверено URL: 2/3; расширенные данные: 1","Без Description: 1; без H1: 1; прочие замечания: 1 URL."}{if !strings.Contains(report,want){t.Fatalf("missing %q: %s",want,report)}}
 if strings.Contains(report,urls[0]){t.Fatal("individual URL leaked into report")}
 if e=db.ConfigurePageAudit(id,false);e!=nil{t.Fatal(e)}
 tx,e=db.BeginTx(ctx,nil);if e!=nil{t.Fatal(e)}
 lines,e=pageSEOReportLines(ctx,tx);tx.Rollback();if e!=nil||len(lines)!=0{t.Fatalf("disabled report %+v %v",lines,e)}
}
