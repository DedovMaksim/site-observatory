package hosting

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "math"
 "net/http"
 "net/url"
 "regexp"
 "time"
)

type Timeweb struct{ client *http.Client }
type TimewebInfo struct {
 Balance float64
 AvailableBalance float64
 MonthlyFee float64
 DaysLeft float64
 PlanExpiresDate string
 Blocked bool
 PlanID int
}
var timewebLogin = regexp.MustCompile("^[a-zA-Z0-9_-]{1,150}$")
func NewTimeweb()*Timeweb{
 return &Timeweb{client:&http.Client{Timeout:10*time.Second,Transport:&http.Transport{Proxy:nil},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}}
}
func(t *Timeweb) request(ctx context.Context,method,path,appkey,token,login,password string,out any)error{
 if !validSpaceWebToken(appkey)|| (token!=""&&!validSpaceWebToken(token)){return errors.New("invalid Timeweb credentials")}
 req,e:=http.NewRequestWithContext(ctx,method,"https://api.timeweb.ru"+path,nil)
 if e!=nil{return errors.New("cannot create Timeweb request")}
 req.Header.Set("Accept","application/json")
 req.Header.Set("X-App-Key",appkey)
 if token!=""{req.Header.Set("Authorization","Bearer "+token)}else{req.SetBasicAuth(login,password)}
 resp,e:=t.client.Do(req);if e!=nil{return errors.New("Timeweb connection failed")}
 defer resp.Body.Close()
 if resp.StatusCode==401||resp.StatusCode==403{return errors.New("Timeweb authorization rejected")}
 if resp.StatusCode<200||resp.StatusCode>=300{return errors.New("Timeweb HTTP error")}
 data,e:=io.ReadAll(io.LimitReader(resp.Body,2*1024*1024+1))
 if e!=nil||len(data)>2*1024*1024{return errors.New("Timeweb response too large or unreadable")}
 if json.Unmarshal(data,out)!=nil{return errors.New("invalid Timeweb response")}
 return nil
}
func(t *Timeweb) GetToken(ctx context.Context,login,password,appkey string)(string,error){
 if !timewebLogin.MatchString(login)||password==""||len(password)>1024{return "",errors.New("invalid Timeweb login or password")}
 var v struct{Token string `json:"token"`}
 if e:=t.request(ctx,http.MethodPost,"/v1.2/access",appkey,"",login,password,&v);e!=nil{return "",e}
 if !validSpaceWebToken(v.Token){return "",errors.New("invalid Timeweb token response")}
 return v.Token,nil
}
func(t *Timeweb) Account(ctx context.Context,login,appkey,token string)(TimewebInfo,error){
 if !timewebLogin.MatchString(login)||!validSpaceWebToken(token){return TimewebInfo{},errors.New("invalid Timeweb credentials")}
 var s struct{
 Days *float64 `json:"days_left"`
 Blocked *bool `json:"blocked"`
 Expiry string `json:"plan_expires_date"`
 PlanID int `json:"plan_id"`
 }
 var f struct{
 Balance *float64 `json:"balance"`
 Available *float64 `json:"available_balance"`
 Monthly *float64 `json:"monthly_fee"`
 Currency string `json:"currency"`
 }
 if e:=t.request(ctx,http.MethodGet,"/v1.1/accounts/"+url.PathEscape(login)+"/status",appkey,token,"","",&s);e!=nil{return TimewebInfo{},e}
 if e:=t.request(ctx,http.MethodGet,"/v1.1/finances/accounts/"+url.PathEscape(login),appkey,token,"","",&f);e!=nil{return TimewebInfo{},e}
 finite:=func(v *float64)bool{return v!=nil&&!math.IsNaN(*v)&&!math.IsInf(*v,0)}
 if !finite(s.Days)||!finite(f.Balance)||!finite(f.Available)||!finite(f.Monthly)||s.Blocked==nil||f.Currency!="RUB"||*s.Days < -365000||*s.Days>365000||*f.Monthly<0{return TimewebInfo{},errors.New("invalid Timeweb billing fields")}
 expiry:=""
 if s.Expiry!=""{v,e:=time.Parse(time.RFC3339,s.Expiry);if e!=nil{return TimewebInfo{},errors.New("invalid Timeweb plan expiry")};expiry=v.Format("2006-01-02")}
 return TimewebInfo{Balance:*f.Balance,AvailableBalance:*f.Available,MonthlyFee:*f.Monthly,DaysLeft:*s.Days,PlanExpiresDate:expiry,Blocked:*s.Blocked,PlanID:s.PlanID},nil
}
