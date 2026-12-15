package pageaudit

// A robots.txt restriction prevents normal retrieval of page-level signals.
// It does not itself prohibit indexing. Generic (*) rules are not proof that
// a named crawler is blocked: its specific group may override them.
func(c *conflictContext) analyzeCrawlDirectives(){
 in:=c.input
 if c.ownResponse&&in.Robots!=nil{
  for _,v:=range []struct{scope ConflictScope; crawl CrawlSignal; rules RobotsScopeDiagnosis}{
   {ScopeAll,in.Crawl.All,in.Robots.All},
   {ScopeGooglebot,in.Crawl.Googlebot,in.Robots.Googlebot},
   {ScopeYandex,in.Crawl.Yandex,in.Robots.Yandex},
  }{
   if !confirmedCrawlBlock(v.crawl){continue}
   if v.rules.Combined.Noindex{
    c.add("crawl_block_hides_noindex",v.scope,"")
   }
   if v.rules.Combined.Index&&!v.rules.Combined.Noindex{
    c.add("crawl_block_with_explicit_index",v.scope,"")
   }
  }
 }
 if !c.ownResponse||in.Canonical==nil||in.Canonical.Status!=CanonicalOther||in.Canonical.Incomplete{return}
 target,err:=NormalizePageURL(in.Canonical.Target)
 if err!=nil{c.result.Incomplete=true;return}
 // A crawl rule may be known even when the target has never been fetched.
 t:=in.Target
 if t==nil{c.result.Incomplete=true;return}
 observed,err:=NormalizePageURL(t.URL)
 if err!=nil||observed.URL!=target.URL{c.result.Incomplete=true;return}
 source,err:=NormalizePageURL(in.URL)
 if err!=nil||source.URL==target.URL{c.result.Incomplete=true;return}
 for _,v:=range []struct{scope ConflictScope; crawl CrawlSignal}{
  {ScopeAll,t.Crawl.All},{ScopeGooglebot,t.Crawl.Googlebot},{ScopeYandex,t.Crawl.Yandex},
 }{
  if confirmedCrawlBlock(v.crawl){
   c.add("canonical_target_crawl_blocked",v.scope,target.URL)
  }else if v.crawl.Incomplete||v.crawl.Status!="allowed"{
   c.result.Incomplete=true
  }
 }
}

func confirmedCrawlBlock(v CrawlSignal)bool{
 return v.Status=="blocked"&&!v.Incomplete
}
