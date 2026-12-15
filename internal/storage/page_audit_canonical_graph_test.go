package storage

import (
 "context"
 "strconv"
 "path/filepath"
 "testing"

 "example.com/site-observatory/internal/pageaudit"
)

func TestCanonicalGraphStoredTargets(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"graph.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx:=context.Background()
 id,e:=db.CreateMonitor("Example","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 base:="https://example.com/"
 a,b,c,z:=base+"a",base+"b",base+"c",base+"z"
 if e=db.ConfigureSitemap(id,true,base+"sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.RecordSitemap(ctx,id,[]string{a,b,c,z},1);e!=nil{t.Fatal(e)}
 save:=func(u,target,final string,status int,noindex bool){
  t.Helper()
  v:=PageAuditResult{URL:u,Status:status,Noindex:noindex}
  if target!=""{s:=pageaudit.CanonicalOther;if target==final{s=pageaudit.CanonicalSelf};v.Indexability=&PageIndexability{ResponseURL:final,Canonical:pageaudit.CanonicalDiagnosis{Status:s,Target:target}}}
  if e:=db.SavePageAudit(ctx,id,v);e!=nil{t.Fatal(e)}
 }
 get:=func()CanonicalGraphResult{t.Helper();g,e:=db.CanonicalGraph(ctx,id);if e!=nil{t.Fatal(e)};v,ok:=g[a];if !ok{t.Fatal("missing source")};return v}
 save(a,b,a,200,false)
 if g:=get();!g.Target.InSitemap||g.Target.Checked||!g.Incomplete{t.Fatalf("unchecked %+v",g)}
 save(b,"",b,404,false)
 if g:=get();!g.Target.HTTPProblem||g.Target.HTTPStatus!=404{t.Fatalf("HTTP %+v",g)}
 save(b,c,b,200,true)
 save(c,c,c,200,false)
 if g:=get();!g.Target.Noindex||!g.HasChain||g.Cycle||g.Incomplete||len(g.Chain)!=3{t.Fatalf("chain %+v",g)}
 save(c,a,c,200,false)
 if g:=get();!g.Cycle||!g.HasChain||len(g.Chain)!=4{t.Fatalf("cycle %+v",g)}
 save(b,c,c,200,false)
 if g:=get();!g.Target.RedirectKnown||!g.Target.Redirect||g.Cycle||!g.Incomplete{t.Fatalf("redirect %+v",g)}
 save(a,base+"outside",a,200,false)
 if g:=get();g.Target.InSitemap||g.Target.Checked||!g.Incomplete{t.Fatalf("outside %+v",g)}
 save(a,b,a,200,false)
 if e=db.RecordSitemap(ctx,id,[]string{a,c,z},1);e!=nil{t.Fatal(e)}
 if g:=get();g.Target.InSitemap||g.Target.Checked{t.Fatalf("removed %+v",g)}
}

func TestCanonicalGraphBoundAndAmbiguity(t *testing.T){
 nodes:=map[string]canonicalGraphNode{}
 for i:=0;i<=maxCanonicalHops+1;i++{
  u:="https://example.com/page-"+strconv.Itoa(i)
  next:="https://example.com/page-"+strconv.Itoa(i+1)
  nodes[u]=canonicalGraphNode{raw:u,response:u,target:next,status:string(pageaudit.CanonicalOther),httpStatus:200,checked:true}
 }
 a,b:="https://example.com/page-0","https://example.com/page-1"
 // Use valid HTTP paths throughout to exercise the actual traversal limit.
 g:=analyzeCanonicalGraph(nodes,nil)[a]
 if !g.LimitReached||!g.Incomplete||len(g.Chain)!=maxCanonicalHops+1{t.Fatalf("limit %+v",g)}
 g=analyzeCanonicalGraph(nodes,map[string]bool{b:true})[a]
 if !g.Target.Ambiguous||g.Target.Checked||!g.Incomplete{t.Fatalf("ambiguity %+v",g)}
}

func TestCanonicalGraphRedirectSourceAndFailedNoindex(t *testing.T){
 a,b,c:="https://example.com/a","https://example.com/b","https://example.com/c"
 nodes:=map[string]canonicalGraphNode{
  a:{raw:a,response:c,target:b,status:string(pageaudit.CanonicalOther),httpStatus:200,checked:true},
  b:{raw:b,response:b,target:a,status:string(pageaudit.CanonicalOther),httpStatus:200,checked:true},
 }
 g:=analyzeCanonicalGraph(nodes,nil)[a]
 if g.Cycle||g.HasChain||!g.Incomplete||len(g.Chain)!=0{t.Fatalf("redirect source %+v",g)}
 v:=nodes[b];v.httpStatus=503;v.noindex=true;nodes[b]=v
 g=analyzeCanonicalGraph(nodes,nil)[a]
 if !g.Target.HTTPProblem||g.Target.Noindex{t.Fatalf("failed target %+v",g)}
 if _,ok:=analyzeCanonicalGraph(nodes,nil)[b];ok{t.Fatal("failed source has a canonical graph")}
}

func TestCanonicalGraphStoredCrawlAccess(t *testing.T){
 db,err:=Open(filepath.Join(t.TempDir(),"graph-robots.db"));if err!=nil{t.Fatal(err)};defer db.Close()
 ctx:=context.Background()
 id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 a:="https://example.com/a"
 if err=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");err!=nil{t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,[]string{a},1);err!=nil{t.Fatal(err)}
 if err=db.ConfigureRobots(id,true);err!=nil{t.Fatal(err)}
 save:=func(target string){
  t.Helper()
  v:=PageAuditResult{URL:a,Status:200,Indexability:&PageIndexability{ResponseURL:a,Canonical:pageaudit.CanonicalDiagnosis{Status:pageaudit.CanonicalOther,Target:target}}}
  if err:=db.SavePageAudit(ctx,id,v);err!=nil{t.Fatal(err)}
 }
 get:=func()CanonicalTargetCheck{
  t.Helper()
  graph,err:=db.CanonicalGraph(ctx,id);if err!=nil{t.Fatal(err)}
  result,ok:=graph[a];if !ok{t.Fatal("missing source")};return result.Target
 }
 save("https://example.com/private/b")
 if v:=get();v.CrawlAccess.All.Status!="unknown"{t.Fatalf("pending %+v",v)}
 if err=db.RecordRobotsForSite(ctx,id,"https://example.com","User-agent: *\nDisallow: /private/\nUser-agent: Googlebot\nAllow: /");err!=nil{t.Fatal(err)}
 if v:=get();v.InSitemap||v.Checked||v.CrawlAccess.All.Status!="blocked"||v.CrawlAccess.Googlebot.Status!="allowed"||v.CrawlAccess.Yandex.Status!="blocked"{t.Fatalf("outside sitemap %+v",v)}
 if err=db.RecordRobotsForSite(ctx,id,"https://example.com","User-agent: *\nAllow: /");err!=nil{t.Fatal(err)}
 if v:=get();v.CrawlAccess.All.Status!="allowed"{t.Fatalf("updated rules %+v",v)}
 save("http://example.com/private/b")
 if v:=get();v.CrawlAccess.Reason!="origin_mismatch"||v.CrawlAccess.Googlebot.Status!="unknown"{t.Fatalf("other origin %+v",v)}
 save("https://external.example/b")
 if v:=get();v.CrawlAccess.Reason!="origin_mismatch"{t.Fatalf("external %+v",v)}
}
