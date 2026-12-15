package pageaudit

// Sitemap membership is a discovery/preference signal, not proof of an
// indexing request or of actual indexing. Only observed inconsistencies
// are reported; missing metadata alone does not establish a conflict.
func(c *conflictContext) analyzeSitemap(){
 in:=c.input
 if !in.InSitemap{return}
 for _,v:=range []struct{scope ConflictScope; crawl CrawlSignal}{
  {ScopeAll,in.Crawl.All},{ScopeGooglebot,in.Crawl.Googlebot},{ScopeYandex,in.Crawl.Yandex},
 }{
  if confirmedCrawlBlock(v.crawl){c.add("sitemap_crawl_blocked",v.scope,"")}
 }
 if in.RedirectKnown{
  switch{
  case in.RedirectLoop:
   c.add("sitemap_redirect_loop",ScopePage,"")
  case in.RedirectLimit:
   c.add("sitemap_redirect_limit",ScopePage,"")
  case in.Redirected:
   related:=""
   if in.ResponseKnown{
    if u,err:=NormalizePageURL(in.ResponseURL);err==nil{related=u.URL}
   }
   c.add("sitemap_redirect",ScopePage,related)
  }
 }
 if in.ResponseKnown&&in.HTTPStatus>=400&&in.HTTPStatus<=599{
  // A failure at the final destination of a redirect is not a direct
  // HTTP error at the sitemap URL; keep the redirect finding instead.
  source,se:=NormalizePageURL(in.URL)
  final,fe:=NormalizePageURL(in.ResponseURL)
  if se==nil&&fe==nil&&source.URL==final.URL&&!in.Redirected{
   c.add("sitemap_http_error",ScopePage,"")
  }
 }
 if !c.ownResponse{return}
 if in.Robots!=nil{
  for _,v:=range robotsConflictScopes(in.Robots){
   if v.rules.Combined.Noindex{c.add("sitemap_noindex",v.scope,"")}
  }
 }
 if in.Canonical!=nil&&in.Canonical.Status==CanonicalOther&&!in.Canonical.Incomplete{
  target,te:=NormalizePageURL(in.Canonical.Target)
  source,se:=NormalizePageURL(in.URL)
  if te==nil&&se==nil&&target.URL!=source.URL{
   c.add("sitemap_noncanonical",ScopePage,target.URL)
  }
 }
}
