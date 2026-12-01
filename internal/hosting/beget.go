package hosting

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/url"
 "strconv"
 "strings"
 "time"
 "math"
)

type AccountInfo struct {
 Plan string
 Balance float64
 DaysToBlock int
}

type Beget struct { client *http.Client }
func NewBeget() *Beget {
 return &Beget{client:&http.Client{Timeout:10*time.Second,Transport:&http.Transport{Proxy:nil},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}}
}
func (b *Beget) call(ctx context.Context,method,login,password string)(json.RawMessage,error){
 if strings.TrimSpace(login)==""||password==""{return nil,errors.New("Beget credentials required")}
 if method!="user/getAccountInfo" && method!="site/getList"{return nil,errors.New("unsupported Beget method")}
 form:=url.Values{"login":{login},"passwd":{password},"output_format":{"json"}}
 req,err:=http.NewRequestWithContext(ctx,http.MethodPost,"https://api.beget.com/api/"+method,strings.NewReader(form.Encode()))
 if err!=nil{return nil,errors.New("cannot create Beget request")}
 req.Header.Set("Content-Type","application/x-www-form-urlencoded")
 resp,err:=b.client.Do(req)
 if err!=nil{return nil,errors.New("Beget connection failed")}
 defer resp.Body.Close()
 if resp.StatusCode!=200{return nil,errors.New("Beget HTTP error")}
 data,err:=io.ReadAll(io.LimitReader(resp.Body,2*1024*1024+1))
 if err!=nil||len(data)>2*1024*1024{return nil,errors.New("Beget response too large or unreadable")}
 var envelope struct{
 Status string `json:"status"`
 Answer struct{Status string `json:"status"`;Result json.RawMessage `json:"result"`} `json:"answer"`
 }
 if json.Unmarshal(data,&envelope)!=nil||envelope.Status!="success"||envelope.Answer.Status!="success"||len(envelope.Answer.Result)==0{return nil,errors.New("Beget API rejected request or returned invalid data")}
 return envelope.Answer.Result,nil
}
func number(raw json.RawMessage)(float64,error){
 s:=string(raw)
 if len(s)>0&&s[0]=='"'{if err:=json.Unmarshal(raw,&s);err!=nil{return 0,err}}
 n,err:=strconv.ParseFloat(s,64)
 if err!=nil||math.IsNaN(n)||math.IsInf(n,0){return 0,errors.New("invalid numeric field")}
 return n,nil
}
func (b *Beget) Account(ctx context.Context,login,password string)(AccountInfo,error){
 raw,err:=b.call(ctx,"user/getAccountInfo",login,password);if err!=nil{return AccountInfo{},err}
 var v struct{Plan string `json:"plan_name"`;Balance json.RawMessage `json:"user_balance"`;Days json.RawMessage `json:"user_days_to_block"`}
 if json.Unmarshal(raw,&v)!=nil{return AccountInfo{},errors.New("invalid Beget account response")}
 balance,e:=number(v.Balance);days,e2:=number(v.Days)
 if e!=nil||e2!=nil||days!=math.Trunc(days)||days < -365000||days>365000{return AccountInfo{},errors.New("invalid Beget billing fields")}
 return AccountInfo{Plan:v.Plan,Balance:balance,DaysToBlock:int(days)},nil
}
func (b *Beget) Domains(ctx context.Context,login,password string)([]string,error){
 raw,err:=b.call(ctx,"site/getList",login,password);if err!=nil{return nil,err}
 var sites []struct{Domains []struct{FQDN string `json:"fqdn"`} `json:"domains"`}
 if json.Unmarshal(raw,&sites)!=nil||sites==nil{return nil,errors.New("invalid Beget sites response")}
 out:=[]string{};seen:=map[string]bool{}
 for _,s:=range sites{for _,d:=range s.Domains{host:=strings.ToLower(strings.TrimSuffix(strings.TrimSpace(d.FQDN),"."));if host!=""&&!seen[host]{seen[host]=true;out=append(out,host)}}}
 return out,nil
}
