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

func TestPageTraceRedirectLength(t *testing.T){
 for _,count:=range []int{0,1,2,3,4,5,6}{
  t.Run(fmt.Sprint(count),func(t *testing.T){
   calls:=0
   routes:=map[string]struct{code int;location string}{}
   for i:=0;i<count;i++{routes[fmt.Sprintf("https://example.com/p%d",i)]=struct{code int;location string}{301,fmt.Sprintf("/p%d",i+1)}}
   routes[fmt.Sprintf("https://example.com/p%d",count)]=struct{code int;location string}{200,""}
   got,err:=fetchPageTrace(context.Background(),"https://example.com/p0",traceClient(routes,&calls))
   d:=got.RedirectLength()
   if count<=MaxRedirects{
    if err!=nil||d.Observed!=count||d.Followed!=count||d.LimitReached||got.Status!=200||calls!=count+1{t.Fatalf("trace %+v length %+v calls %d err %v",got,d,calls,err)}
   }else{
    if !errors.Is(err,ErrRedirectLimit)||!d.LimitReached||d.Observed!=MaxRedirects+1||d.Followed!=MaxRedirects||calls!=MaxRedirects+1||got.Loop{t.Fatalf("trace %+v length %+v calls %d err %v",got,d,calls,err)}
   }
   if d.Long!=(count>=LongRedirectThreshold){t.Fatalf("unexpected long flag %+v",d)}
  })
 }
}
func TestPageTracePolicyRejectionIsNotLimit(t *testing.T){
 calls:=0
 c:=traceClient(map[string]struct{code int;location string}{"https://example.com/a":{301,"https://other.example/b"}},&calls)
 got,err:=fetchPageTrace(context.Background(),"https://example.com/a",c)
 d:=got.RedirectLength()
 if err==nil||d.LimitReached||d.Long||d.Observed!=1||d.Followed!=0{t.Fatalf("trace %+v length %+v err %v",got,d,err)}
}

func TestPageTraceMalformedLocation(t *testing.T){
 calls:=0
 c:=traceClient(map[string]struct{code int;location string}{
  "https://example.com/a":{301,"/b"},
  "https://example.com/b":{302,"/bad%ZZ"},
 },&calls)
 got,err:=fetchPageTrace(context.Background(),"https://example.com/a",c)
 if err==nil||calls!=2||!got.MalformedLocation||got.LastResponseStatus!=302||got.LastResponseURL!="https://example.com/b"||len(got.Hops)!=2||got.Hops[1].To!=""||got.Hops[1].Followed||got.Status!=0{t.Fatalf("trace %+v calls %d err %v",got,calls,err)}
 if codes:=got.RedirectCodes();!codes.Mixed||codes.Permanent!=1||codes.Temporary!=1{t.Fatalf("codes %+v",codes)}
}
func TestPageTraceTransportFailureAfterRedirect(t *testing.T){
 calls:=0
 c:=traceClient(map[string]struct{code int;location string}{"https://example.com/a":{301,"/missing"}},&calls)
 got,err:=fetchPageTrace(context.Background(),"https://example.com/a",c)
 if err==nil||calls!=2||got.LastResponseStatus!=301||got.LastResponseURL!="https://example.com/a"||got.FinalURL!=""||got.MalformedLocation||len(got.Hops)!=1||!got.Hops[0].Followed{t.Fatalf("trace %+v calls %d err %v",got,calls,err)}
}
