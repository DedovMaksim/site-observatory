package linkcheck

import (
 "context"
 "errors"
 "io"
 "net"
 "net/http"
 "net/netip"
 "strings"
 "testing"
)

type roundTripFunc func(*http.Request)(*http.Response,error)
func(f roundTripFunc)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}

func fakeChecker(t *testing.T,fn func(*http.Request)(int,string))*Checker{
 t.Helper()
 return &Checker{transport:roundTripFunc(func(r *http.Request)(*http.Response,error){
   if r.Header.Get("Authorization")!=""||r.Header.Get("Cookie")!=""||r.Header.Get("Referer")!=""{t.Fatal("unexpected credential/referrer")}
   code,location:=fn(r)
   h:=http.Header{}
   if location!=""{h.Set("Location",location)}
   return &http.Response{StatusCode:code,Header:h,Body:io.NopCloser(strings.NewReader("body")),Request:r},nil
  }),
 }
}

func TestProbeRedirectAndMissingVerification(t *testing.T){
 var calls []string
 c:=fakeChecker(t,func(r *http.Request)(int,string){
  calls=append(calls,r.Method+" "+r.URL.Path)
  switch r.URL.Path{
  case "/start":return 301,"/old"
  case "/old":if r.Method=="GET"&&r.Header.Get("Range")!="bytes=0-0"{t.Fatal("missing range")};return 404,""
  default:t.Fatal(r.URL);return 500,""
  }
 })
 got:=c.Probe(context.Background(),"https://example.com/start",false)
 if got.Status!=StatusMissing||got.HTTPStatus!=404||got.Method!="GET"||got.FinalURL!="https://example.com/old"||len(got.Hops)!=1||strings.Join(calls,",")!="HEAD /start,HEAD /old,GET /old"{t.Fatal(got,calls)}
}

func TestProbeSafetyAndClassification(t *testing.T){
 for _,tc:=range []struct{name,raw,location string;code int;allow bool;want string;calls int}{
  {"private initial","http://127.0.0.1/","",200,true,StatusBlocked,0},
  {"credentials","https://u:p@example.com/","",200,true,StatusBlocked,0},
  {"port","https://example.com:8080/","",200,true,StatusBlocked,0},
  {"private redirect","https://example.com/","http://169.254.169.254/",302,true,StatusBlocked,1},
  {"external redirect optout","https://example.com/","https://other.example/",302,false,StatusExternalRedirect,1},
  {"loop","https://example.com/","/",301,true,StatusRedirectError,1},
  {"missing location","https://example.com/","",302,true,StatusRedirectError,1},
  {"invalid location","https://example.com/","http://[",302,true,StatusRedirectError,1},
  {"restricted","https://example.com/","",403,true,StatusRestricted,1},
  {"limit","https://example.com/","",429,true,StatusRateLimited,1},
  {"server error","https://example.com/","",503,true,StatusTemporary,1},
  {"ok","https://example.com/","",200,true,StatusOK,1},
 }{
  t.Run(tc.name,func(t *testing.T){
   n:=0
   c:=fakeChecker(t,func(*http.Request)(int,string){n++;return tc.code,tc.location})
   got:=c.Probe(context.Background(),tc.raw,tc.allow)
   if got.Status!=tc.want||n!=tc.calls{t.Fatal(got,n)}
  })
 }
}

func TestProbeHeadUnsupportedAndFalseMissing(t *testing.T){
 for _,code:=range []int{405,501,404,410}{
  n:=0
  c:=fakeChecker(t,func(r *http.Request)(int,string){n++;if r.Method=="HEAD"{return code,""};return 206,""})
  got:=c.Probe(context.Background(),"https://example.com/",false)
  if got.Status!=StatusOK||got.Method!="GET"||n!=2{t.Fatal(got,n)}
 }
}

func TestGuardedDialRejectsMixedDNSAndPinsPublicAddress(t *testing.T){
 for _,value:=range []string{"127.0.0.1","10.0.0.1","169.254.169.254","100.64.0.1","192.0.2.1","::1","fc00::1","::ffff:127.0.0.1","64:ff9b::a00:1","2002:7f00:1::","168.63.129.16"}{
  if publicAddress(netip.MustParseAddr(value)){t.Errorf("accepted %s",value)}
 }
 ctx:=context.Background()
 calls:=0
 sentinel:=errors.New("dial seam")
 dial:=func(_ context.Context,_,addr string)(net.Conn,error){calls++;if addr!="8.8.8.8:443"{t.Fatal(addr)};return nil,sentinel}
 mixed:=func(context.Context,string,string)([]netip.Addr,error){
  return []netip.Addr{netip.MustParseAddr("8.8.8.8"),netip.MustParseAddr("10.0.0.1")},nil
 }
 if _,err:=guardedDial(ctx,"tcp","example.com:443",mixed,dial);!errors.Is(err,errBlocked)||calls!=0{t.Fatal(err,calls)}
 good:=func(_ context.Context,network,host string)([]netip.Addr,error){
  if network!="ip"||host!="example.com."{t.Fatal(network,host)}
  return []netip.Addr{netip.MustParseAddr("8.8.8.8")},nil
 }
 if _,err:=guardedDial(ctx,"tcp","example.com:443",good,dial);!errors.Is(err,sentinel)||calls!=1{t.Fatal(err,calls)}
}

func TestProbeRedirectLimitsAndCrossHost(t *testing.T){
 n:=0
 c:=fakeChecker(t,func(r *http.Request)(int,string){
  n++
  if r.URL.Host=="example.com"{return 302,"https://other.example/final"}
  return 200,""
 })
 got:=c.Probe(context.Background(),"https://example.com/start",true)
 if got.Status!=StatusRedirect||got.FinalURL!="https://other.example/final"||n!=2{t.Fatal(got,n)}
 n=0
 c=fakeChecker(t,func(r *http.Request)(int,string){n++;return 301,r.URL.Path+"/next"})
 got=c.Probe(context.Background(),"https://example.com/start",true)
 if got.Status!=StatusRedirectError||got.Reason!="redirect_limit"||n!=MaxRedirects+1{t.Fatal(got,n)}
}
