package hosting

import (
 "context"
 "io"
 "net/http"
 "strings"
 "testing"
)

func TestFirstVDSResponses(t *testing.T){
 for _,tc:=range []struct{name,body string;status,count int;wantErr bool}{
  {"services",`{"doc":{"elem":[{"id":{"$":"123"},"serverid":{"$":"web"},"ip":{"$":"192.0.2.1"},"pricelist":{"$":"VDS"},"cost":{"$":"500 RUB"},"expiredate":{"$":"2027-01-15"}},{"id":{"$":"124"}}]}}`,200,2,false},
  {"empty",`{"doc":{"elem":[]}}`,200,0,false},
  {"missing",`{"doc":{}}`,200,0,true},
  {"null",`{"doc":{"elem":null}}`,200,0,true},
  {"api-error",`{"doc":{"error":{"message":"secret-marker"},"elem":[]}}`,200,0,true},
  {"auth", "secret-marker",403,0,true},
  {"redirect","",302,0,true},
  {"invalid-json","<html>secret-marker</html>",200,0,true},
  {"duplicate",`{"doc":{"elem":[{"id":{"$":"1"}},{"id":{"$":"01"}}]}}`,200,0,true},
  {"bad-id",`{"doc":{"elem":[{"id":{"$":"0"}}]}}`,200,0,true},
  {"bad-date",`{"doc":{"elem":[{"id":{"$":"1"},"expiredate":{"$":"2027-02-30"}}]}}`,200,0,true},
 }{
  t.Run(tc.name,func(t *testing.T){
   c:=NewFirstVDS()
   c.client.Transport=regruTestTransport(func(req *http.Request)(*http.Response,error){
    if req.Method!="POST"||req.URL.String()!="https://my.firstvds.ru/billmgr"{t.Fatal("unexpected destination")}
    if e:=req.ParseForm();e!=nil{t.Fatal(e)}
    if req.PostForm.Get("authinfo")!="demo:p&+%test"||req.PostForm.Get("func")!="vds"||req.PostForm.Get("out")!="json"{t.Fatal("incorrect read-only request")}
    return &http.Response{StatusCode:tc.status,Body:io.NopCloser(strings.NewReader(tc.body)),Header:make(http.Header)},nil
   })
   got,e:=c.Services(context.Background(),"demo","p&+%test")
   if tc.wantErr{
    if e==nil||got!=nil||strings.Contains(e.Error(),"secret-marker"){t.Fatal("unsafe or missing error")}
    return
   }
   if e!=nil||got==nil||len(got)!=tc.count{t.Fatalf("unexpected snapshot: %+v %v",got,e)}
   if tc.name=="services"&&(got[0].ID!="123"||got[0].Name!="web"||got[0].IP!="192.0.2.1"||got[0].Cost!="500 RUB"||got[0].ExpirationDate!="2027-01-15"||got[1].ExpirationDate!=""){t.Fatal("service fields lost")}
  })
 }
}
