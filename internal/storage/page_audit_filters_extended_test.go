package storage
import("context";"path/filepath";"testing")
func TestExtendedPageFilters(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"filter.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 id,e:=db.CreateMonitor("Example","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 ctx:=context.Background();urls:=[]string{"https://example.com/a","https://example.com/b","https://example.com/c"}
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.RecordSitemap(ctx,id,urls,1);e!=nil{t.Fatal(e)}
 for _,v:=range []PageAuditResult{{URL:urls[0],Status:200,IsHTML:true,ExtendedKnown:true},{URL:urls[1],Status:200,IsHTML:true,ExtendedKnown:true,Description:"text",DescriptionLength:4,DescriptionCount:2,H1:"heading",HeadingCounts:[6]int{2},EmptyHeadings:1,HeadingLevelSkips:1},{URL:urls[2],Status:503}}{if e=db.SavePageAudit(ctx,id,v);e!=nil{t.Fatal(e)}}
 for _,f:=range []string{"description","h1","multiple-description","multiple-h1","empty-headings","heading-skips","extended-unknown"}{p,e:=db.PageAuditFiltered(PageAuditFilter{MonitorID:id,Status:f});if e!=nil||p.Total!=1||len(p.Results)!=1{t.Fatalf("%s %+v %v",f,p,e)}}
 s,e:=db.PageAuditIssueCounts(id);if e!=nil||s.ExtendedKnown!=2||s.Description!=1||s.H1!=1||s.MultipleDescription!=1||s.MultipleH1!=1||s.EmptyHeadings!=1||s.HeadingSkips!=1{t.Fatalf("counts %+v %v",s,e)}
}
