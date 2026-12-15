package sitemap

import (
 "context"
 "errors"
 "io"
 "net/http"
 "net/url"
 "strings"
)

// RedirectHop is a received redirect and its resolved destination.
// Followed is true if the existing redirect policy permitted the next request.
type RedirectHop struct {
 From, To string
 Status int
 Followed bool
}

type PageTrace struct {
 Status int
 Body string
 Header http.Header
 FinalURL string
 Hops []RedirectHop
}

// FetchPageTrace observes the same requests as FetchPageDetailed, preserving
// the existing timeout, DNS protections, and redirect limit.
func FetchPageTrace(ctx context.Context,siteURL,pageURL string)(PageTrace,error){
 site,err:=url.Parse(siteURL)
 if err!=nil||site.Hostname()==""||(site.Scheme!="http"&&site.Scheme!="https"){return PageTrace{},errors.New("invalid monitored site URL")}
 if _,err=validateURL(pageURL,site.Hostname());err!=nil{return PageTrace{},err}
 return fetchPageTrace(ctx,pageURL,newClient(site.Hostname()))
}

// fetchPageTrace clones the client configuration so concurrent observations
// do not mutate a shared redirect policy.
func fetchPageTrace(ctx context.Context,pageURL string,base *http.Client)(PageTrace,error){
 var out PageTrace
 req,err:=http.NewRequestWithContext(ctx,"GET",pageURL,nil)
 if err!=nil{return out,err}
 req.Header.Set("User-Agent","SiteObservatory/0.6 (+page-audit)")
 client:=*base
 policy:=base.CheckRedirect
 client.CheckRedirect=func(next *http.Request,via []*http.Request)error{
  hop:=RedirectHop{To:next.URL.String()}
  if len(via)>0{hop.From=via[len(via)-1].URL.String()}
  if next.Response!=nil{hop.Status=next.Response.StatusCode}
  var e error
  if policy!=nil{e=policy(next,via)}else if len(via)>=10{e=errors.New("stopped after 10 redirects")}
  hop.Followed=e==nil
  out.Hops=append(out.Hops,hop)
  return e
 }
 resp,err:=client.Do(req)
 if err!=nil{
  // net/http may return a closed response when redirect policy rejects a hop.
  // Retain the observed hops without changing the legacy failure contract.
  return out,err
 }
 defer resp.Body.Close()
 out.Status=resp.StatusCode
 out.Header=resp.Header.Clone()
 out.FinalURL=resp.Request.URL.String()
 if !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")),"text/html"){return out,nil}
 const limit=2<<20
 content,err:=io.ReadAll(io.LimitReader(resp.Body,limit+1))
 if err!=nil{return out,err}
 if len(content)>limit{return out,errors.New("HTML response exceeds 2 MiB limit")}
 out.Body=string(content)
 return out,nil
}
