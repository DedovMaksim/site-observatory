// Package linkcheck probes discovered HTTP links without crawling their pages.
package linkcheck

import (
 "context"
 "errors"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "strings"
 "time"

 "example.com/site-observatory/internal/pageaudit"
)

const (
 MaxRedirects = 4
 ProbeTimeout = 20 * time.Second
 StatusOK = "ok"
 StatusRedirect = "redirect"
 StatusMissing = "missing"
 StatusRestricted = "restricted"
 StatusRateLimited = "rate_limited"
 StatusTemporary = "temporary"
 StatusHTTPError = "http_error"
 StatusUnreachable = "unreachable"
 StatusBlocked = "blocked"
 StatusRedirectError = "redirect_error"
 StatusExternalRedirect = "external_redirect"
)

type Hop struct {
 From, To string
 Status int
}

type Result struct {
 URL, FinalURL, Status, Method, Reason string
 HTTPStatus int
 Hops []Hop
}

var errBlocked = errors.New("unsafe link destination")

// Deny special-use addresses in addition to the generic netip predicates.
// IPv6 is restricted to globally routed unicast, excluding special ranges.
var denied = []netip.Prefix{
 netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
 netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
 netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
 netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
 netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("168.63.129.16/32"),
 netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
 netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}
var globalV6 = netip.MustParsePrefix("2000::/3")

func publicAddress(ip netip.Addr) bool {
 ip=ip.Unmap()
 if !ip.IsValid() || ip.Zone()!="" || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {return false}
 if ip.Is6() && !globalV6.Contains(ip) {return false}
 for _,prefix:=range denied {if prefix.Contains(ip){return false}}
 return true
}

func destination(raw string) (string,error) {
 if len(raw)>pageaudit.MaxLinkURLBytes {return "",errBlocked}
 u,err:=url.Parse(raw)
 if err!=nil || u.User!=nil || u.Opaque!="" || u.Hostname()=="" || (u.Scheme!="http" && u.Scheme!="https") {return "",errBlocked}
 if p:=u.Port();p!="" && !((u.Scheme=="http"&&p=="80")||(u.Scheme=="https"&&p=="443")) {return "",errBlocked}
 host:=strings.ToLower(strings.TrimSuffix(u.Hostname(),"."))
 if host=="localhost" || strings.HasSuffix(host,".localhost") || strings.HasSuffix(host,".local") || strings.HasSuffix(host,".internal") || strings.HasSuffix(host,".home.arpa") {return "",errBlocked}
 if ip,e:=netip.ParseAddr(host);e==nil && !publicAddress(ip) {return "",errBlocked}
 if !strings.Contains(host,".") && !strings.Contains(host,":") {return "",errBlocked}
 n,err:=pageaudit.NormalizePageURL(raw)
 if err!=nil || len(n.URL)>pageaudit.MaxLinkURLBytes {return "",errBlocked}
 return n.URL,nil
}

type lookupIP func(context.Context,string,string)([]netip.Addr,error)
type dialIP func(context.Context,string,string)(net.Conn,error)

// Validate every DNS answer before dialing a literal IP. Never resolve a
// hostname again after validating it; mixed public/private DNS is rejected.
func guardedDial(ctx context.Context,network,address string,lookup lookupIP,dial dialIP)(net.Conn,error){
 host,port,err:=net.SplitHostPort(address)
 if err!=nil || (port!="80"&&port!="443"){return nil,errBlocked}
 var ips []netip.Addr
 if ip,e:=netip.ParseAddr(host);e==nil {ips=[]netip.Addr{ip}} else {
  // A trailing dot avoids local DNS search-domain expansion.
  ips,err=lookup(ctx,"ip",strings.TrimSuffix(host,".")+".")
  if err!=nil{return nil,err}
 }
 if len(ips)==0{return nil,errors.New("no DNS addresses")}
 for _,ip:=range ips{if !publicAddress(ip){return nil,errBlocked}}
 var last error
 for _,ip:=range ips{
  if ctx.Err()!=nil{return nil,ctx.Err()}
  attempt,cancel:=context.WithTimeout(ctx,2*time.Second)
  conn,e:=dial(attempt,network,net.JoinHostPort(ip.Unmap().String(),port))
  cancel()
  if e==nil{return conn,nil}
  if conn!=nil{conn.Close()}
  last=e
 }
 return nil,last
}

type Checker struct {
 transport http.RoundTripper
 pause time.Duration
}

func New() *Checker {
 dialer:=&net.Dialer{Timeout:3*time.Second}
 transport:=&http.Transport{
  Proxy:nil,DisableKeepAlives:true,DisableCompression:true,
  TLSHandshakeTimeout:5*time.Second,ResponseHeaderTimeout:6*time.Second,
  MaxResponseHeaderBytes:64<<10,
  DialContext:func(ctx context.Context,network,addr string)(net.Conn,error){
   return guardedDial(ctx,network,addr,net.DefaultResolver.LookupNetIP,dialer.DialContext)
  },
 }
 return &Checker{transport:transport,pause:time.Second}
}

func wait(ctx context.Context,d time.Duration)error{
 if d<=0{return ctx.Err()}
 t:=time.NewTimer(d);defer t.Stop()
 select{case <-ctx.Done():return ctx.Err();case <-t.C:return nil}
}

func redirectCode(code int)bool{
 switch code{case 301,302,303,307,308:return true};return false
}

func classify(code int, redirected bool)string{
 switch {
 case code>=200&&code<300:if redirected{return StatusRedirect};return StatusOK
 case code==404||code==410:return StatusMissing
 case code==401||code==403||code==407:return StatusRestricted
 case code==429:return StatusRateLimited
 case code==408||code==425||code>=500:return StatusTemporary
 default:return StatusHTTPError
 }
}

// Probe uses HEAD first. On 404/410 or unsupported HEAD it verifies with a
// bounded GET (Range request, body immediately closed). Entire redirect chain
// shares one deadline and request budget. No credentials, cookies or referrer
// are sent. Cross-host redirects require explicit opt-in and the same destination checks.
func(c *Checker) Probe(ctx context.Context,raw string,allowCrossHost bool)Result{
 out:=Result{URL:raw,Method:http.MethodHead}
 current,err:=destination(raw)
 if err!=nil{out.Status=StatusBlocked;out.Reason="unsafe_destination";return out}
 ctx,cancel:=context.WithTimeout(ctx,ProbeTimeout);defer cancel()
 seen:=map[string]bool{current:true}
 for requests:=0;requests<MaxRedirects+2;requests++{
  if requests>0 {
   if err=wait(ctx,c.pause);err!=nil{out.Status=StatusTemporary;out.Reason="timeout";return out}
  }
  req,err:=http.NewRequestWithContext(ctx,out.Method,current,nil)
  if err!=nil{out.Status=StatusBlocked;out.Reason="invalid_url";return out}
  req.Header.Set("User-Agent","SiteObservatory/0.12 (+link-check)")
  if out.Method==http.MethodGet{req.Header.Set("Range","bytes=0-0")}
  out.FinalURL=current
  // Don't leak a response from the previous hop when this request fails.
  out.HTTPStatus=0
  resp,err:=c.transport.RoundTrip(req)
  if err!=nil{
   out.Status=StatusUnreachable;out.Reason="transport_error"
   var ne net.Error
   if errors.Is(err,errBlocked){out.Status=StatusBlocked;out.Reason="unsafe_destination"}else if ctx.Err()!=nil||(errors.As(err,&ne)&&ne.Timeout()){out.Status=StatusTemporary;out.Reason="timeout"}
   return out
  }
  out.HTTPStatus=resp.StatusCode
  location:=resp.Header.Get("Location")
  resp.Body.Close()
  if redirectCode(out.HTTPStatus){
   if location==""{out.Status=StatusRedirectError;out.Reason="missing_location";return out}
   base,_:=url.Parse(current)
   next,err:=base.Parse(location)
   if err!=nil{out.Status=StatusRedirectError;out.Reason="invalid_location";return out}
   nextURL,err:=destination(next.String())
   if err!=nil{out.Status=StatusBlocked;out.Reason="unsafe_redirect";return out}
   out.Hops=append(out.Hops,Hop{From:current,To:nextURL,Status:out.HTTPStatus})
   nextHost,_:=url.Parse(nextURL)
   if !allowCrossHost && !strings.EqualFold(base.Hostname(),nextHost.Hostname()) {out.Status=StatusExternalRedirect;out.Reason="external_redirect_not_followed";return out}
   if seen[nextURL]{out.Status=StatusRedirectError;out.Reason="redirect_loop";return out}
   if len(out.Hops)>MaxRedirects{out.Status=StatusRedirectError;out.Reason="redirect_limit";return out}
   seen[nextURL]=true;current=nextURL
   continue
  }
  if out.Method==http.MethodHead&&(out.HTTPStatus==404||out.HTTPStatus==410||out.HTTPStatus==405||out.HTTPStatus==501){
   out.Method=http.MethodGet
   // The next request verifies the same destination, not a new hop.
   continue
  }
  out.Status=classify(out.HTTPStatus,len(out.Hops)>0)
  return out
 }
 out.Status=StatusRedirectError;out.Reason="request_budget"
 return out
}
