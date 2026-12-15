package sitemap

import (
 "context"
 "errors"
 "fmt"
 "io"
 "net/http"
 "strings"
 "testing"
)

func traceClient(routes map[string]struct{code int;location string},calls *int)*http.Client{
 c:=newClient("example.com")
 c.Transport=roundTripFunc(func(r *http.Request)(*http.Response,error){
  *calls=*calls+1
  route,ok:=routes[r.URL.String()]
  if !ok{return nil,fmt.Errorf("unexpected request %s",r.URL)}
  header:=http.Header{"Content-Type":[]string{"text/html"}}
  if route.location!=""{header.Set("Location",route.location)}
  return &http.Response{StatusCode:route.code,Header:header,Body:io.NopCloser(strings.NewReader("<title>OK</title>")),Request:r},nil
 })
 return c
}

func TestPageTraceChain(t *testing.T){
 calls:=0
 c:=traceClient(map[string]struct{code int;location string}{
  "http://example.com/a":{301,"https://example.com/b"},
  "https://example.com/b":{302,"/c?q=1"},
  "https://example.com/c?q=1":{200,""},
 },&calls)
 got,err:=fetchPageTrace(context.Background(),"http://example.com/a",c)
 if err!=nil||calls!=3||got.Status!=200||got.FinalURL!="https://example.com/c?q=1"||len(got.Hops)!=2{t.Fatalf("trace %+v calls %d err %v",got,calls,err)}
 if got.Hops[0]!=(RedirectHop{From:"http://example.com/a",To:"https://example.com/b",Status:301,Followed:true})||got.Hops[1].Status!=302||!got.Hops[1].Followed{t.Fatalf("hops %+v",got.Hops)}
}
func TestPageTraceRejectedRedirect(t *testing.T){
 calls:=0
 c:=traceClient(map[string]struct{code int;location string}{"https://example.com/a":{301,"http://127.0.0.1/private"}},&calls)
 got,err:=fetchPageTrace(context.Background(),"https://example.com/a",c)
 if err==nil||calls!=1||len(got.Hops)!=1||got.Hops[0].Followed||got.Hops[0].Status!=301||got.Status!=0{t.Fatalf("trace %+v calls %d err %v",got,calls,err)}
}
func TestPageTraceNoRedirect(t *testing.T){
 calls:=0
 c:=traceClient(map[string]struct{code int;location string}{"https://example.com/a":{404,""}},&calls)
 got,err:=fetchPageTrace(context.Background(),"https://example.com/a",c)
 if err!=nil||calls!=1||got.Status!=404||len(got.Hops)!=0{t.Fatalf("trace %+v calls %d err %v",got,calls,err)}
}

func TestPageTraceRedirectLoops(t *testing.T){
 for _,tc:=range []struct{name,start string;routes map[string]struct{code int;location string};calls int;loopURL string}{
  {"self","https://example.com/a",map[string]struct{code int;location string}{"https://example.com/a":{301,"/a"}},1,"https://example.com/a"},
  {"cycle","https://example.com/a",map[string]struct{code int;location string}{"https://example.com/a":{302,"/b"},"https://example.com/b":{307,"/a"}},2,"https://example.com/a"},
  {"default port","https://example.com/a",map[string]struct{code int;location string}{"https://example.com/a":{301,"https://EXAMPLE.com:443/a"}},1,"https://EXAMPLE.com:443/a"},
 }{
  t.Run(tc.name,func(t *testing.T){
   calls:=0
   got,err:=fetchPageTrace(context.Background(),tc.start,traceClient(tc.routes,&calls))
   if !errors.Is(err,ErrRedirectLoop)||!got.Loop||got.LoopURL!=tc.loopURL||calls!=tc.calls||len(got.Hops)!=tc.calls||got.Hops[len(got.Hops)-1].Followed{t.Fatalf("trace %+v calls %d err %v",got,calls,err)}
  })
 }
}
func TestPageTraceDistinctPathsAndQueries(t *testing.T){
 calls:=0
 c:=traceClient(map[string]struct{code int;location string}{
  "https://example.com/a":{301,"/A"},
  "https://example.com/A":{302,"/A?x=1"},
  "https://example.com/A?x=1":{302,"/A?x=2"},
  "https://example.com/A?x=2":{200,""},
 },&calls)
 got,err:=fetchPageTrace(context.Background(),"https://example.com/a",c)
 if err!=nil||got.Loop||calls!=4||len(got.Hops)!=3{t.Fatalf("trace %+v calls %d err %v",got,calls,err)}
}
