package sitemap

import (
 "context"
 "errors"
 "io"
 "net/http"
 "net/url"
 "strings"

 "example.com/site-observatory/internal/pageaudit"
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
 Loop bool
 LoopURL string
 LimitReached bool
 LastResponseURL string
 LastResponseStatus int
 MalformedLocation bool
}

var ErrRedirectLoop = errors.New("page redirect loop detected")
var ErrRedirectLimit = errors.New("too many sitemap redirects")

// LongRedirectThreshold is a diagnostic threshold, not a network limit.
const LongRedirectThreshold = 3

// RedirectLength reports observed redirects separately from permitted hops.
// A rejected destination contributes to Observed, but not Followed.
type RedirectLength struct {
 Observed, Followed int
 Long, LimitReached bool
}

func (p PageTrace) RedirectLength() RedirectLength {
 d:=RedirectLength{Observed:len(p.Hops),LimitReached:p.LimitReached}
 for _,hop:=range p.Hops{if hop.Followed{d.Followed++}}
 d.Long=d.Observed>=LongRedirectThreshold
 return d
}

// FetchPageTrace observes redirects during page fetching, preserving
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
 transport:=base.Transport
 if transport==nil{transport=http.DefaultTransport}
 client.Transport=pageTraceTransport{base:transport,observe:func(r *http.Request,resp *http.Response){
  out.LastResponseURL=r.URL.String()
  out.LastResponseStatus=resp.StatusCode
  switch resp.StatusCode{
  case 301,302,303,307,308:
   location:=resp.Header.Get("Location")
   if location!=""{
    if _,err:=r.URL.Parse(location);err!=nil{
     out.MalformedLocation=true
     out.Hops=append(out.Hops,RedirectHop{From:r.URL.String(),Status:resp.StatusCode})
    }
   }
  }
 }}
 policy:=base.CheckRedirect
 client.CheckRedirect=func(next *http.Request,via []*http.Request)error{
  hop:=RedirectHop{To:next.URL.String()}
  if len(via)>0{hop.From=via[len(via)-1].URL.String()}
  if next.Response!=nil{hop.Status=next.Response.StatusCode}
  var e error
  if policy!=nil{e=policy(next,via)}else if len(via)>=10{e=ErrRedirectLimit}
  if errors.Is(e,ErrRedirectLimit){out.LimitReached=true}
  // Detect repeated destinations within this request chain. Preserve a
  // policy rejection when it has already occurred, but record the loop.
  key:=redirectKey(next.URL.String())
  for _,prior:=range via{
   if redirectKey(prior.URL.String())==key{
    out.Loop=true
    out.LoopURL=next.URL.String()
    if e==nil{e=ErrRedirectLoop}
    break
   }
  }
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

// redirectKey is conservative: path case, query ordering, and reserved
// escapes remain significant. Long or unsupported URLs use exact identity.
func redirectKey(raw string)string{
 if u,err:=pageaudit.NormalizePageURL(raw);err==nil{return u.URL}
 return raw
}

// Observe headers before net/http parses Location, without reading the body or
// issuing another request. A malformed destination is not recorded as a URL.
type pageTraceTransport struct {
 base http.RoundTripper
 observe func(*http.Request,*http.Response)
}
func(t pageTraceTransport)RoundTrip(r *http.Request)(*http.Response,error){
 resp,err:=t.base.RoundTrip(r)
 if err==nil&&resp!=nil{t.observe(r,resp)}
 return resp,err
}
