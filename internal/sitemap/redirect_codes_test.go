package sitemap

import (
 "context"
 "testing"
)

func TestRedirectCodesClassification(t *testing.T){
 p:=PageTrace{Status:200,Hops:[]RedirectHop{
  {Status:301,Followed:true},{Status:308,Followed:true},
  {Status:302,Followed:true},{Status:303,Followed:true},
  {Status:307,Followed:false},
 }}
 d:=p.RedirectCodes()
 if d.Permanent!=2||d.Temporary!=3||d.MovedPermanently!=1||d.PermanentRedirect!=1||d.Found!=1||d.SeeOther!=1||d.TemporaryRedirect!=1||!d.Mixed||d.Unknown!=0||d.TerminalRedirect{t.Fatalf("codes %+v",d)}
}
func TestRedirectCodesSingleClass(t *testing.T){
 for _,tc:=range []struct{code,permanent,temporary,unknown int}{
  {301,1,0,0},{308,1,0,0},{302,0,1,0},{303,0,1,0},{307,0,1,0},{0,0,0,1},
 }{
  d:=(PageTrace{Hops:[]RedirectHop{{Status:tc.code}}}).RedirectCodes()
  if d.Mixed||d.Permanent!=tc.permanent||d.Temporary!=tc.temporary||d.Unknown!=tc.unknown{t.Fatalf("%d: %+v",tc.code,d)}
 }
 if d:=(PageTrace{Status:304}).RedirectCodes();d.TerminalRedirect||d.Mixed||d.Permanent!=0||d.Temporary!=0{t.Fatalf("304 %+v",d)}
}
func TestRedirectCodesTerminalWithoutLocation(t *testing.T){
 calls:=0
 c:=traceClient(map[string]struct{code int;location string}{
  "https://example.com/a":{301,"/b"},
  "https://example.com/b":{302,""},
 },&calls)
 got,err:=fetchPageTrace(context.Background(),"https://example.com/a",c)
 d:=got.RedirectCodes()
 if err!=nil||calls!=2||!d.TerminalRedirect||d.TerminalStatus!=302||d.Permanent!=1||d.Temporary!=0||d.Mixed{t.Fatalf("trace %+v codes %+v err %v",got,d,err)}
}
