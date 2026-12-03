package hosting

import (
 "context"
 "encoding/json"
 "io"
 "net/http"
 "strings"
 "testing"
)
func TestSpaceWebGetToken(t *testing.T){
 for _,tc:=range []struct{body string;ok bool}{
 {`{"jsonrpc":"2.0","id":1,"result":"sample-token"}`,true},
 {`{"jsonrpc":"2.0","id":1,"error":{"message":"secret-password"}}`,false},
 {`{"jsonrpc":"2.0","id":1,"result":{}}`,false},
 {`{"jsonrpc":"2.0","id":1,"result":"bad token"}`,false},
 }{
 s:=NewSpaceWeb()
 s.client.Transport=roundTripFunc(func(r *http.Request)(*http.Response,error){
 if r.Method!="POST"||r.URL.String()!="https://api.sweb.ru/notAuthorized/"||r.Header.Get("Authorization")!=""{t.Fatal("unexpected auth request")}
 var p struct{Method string;Params map[string]string}
 if json.NewDecoder(r.Body).Decode(&p)!=nil||p.Method!="getToken"||p.Params["login"]!="demo"||p.Params["password"]!="secret-password"{t.Fatal("invalid auth payload")}
 return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(tc.body)),Header:make(http.Header)},nil
 })
 token,e:=s.GetToken(context.Background(),"demo","secret-password")
 if (e==nil)!=tc.ok{t.Fatal("unexpected authorization result")}
 if tc.ok&&token!="sample-token"{t.Fatal("wrong token")}
 if !tc.ok&&(token!=""||strings.Contains(e.Error(),"secret-password")){t.Fatal("credential leaked")}
 }
}
