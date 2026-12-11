package hostingwatch

import (
 "context"
 "encoding/json"
 "math"
 "strconv"
 "errors"
 "os"
 "path/filepath"
 "sync"
 "time"
 "example.com/site-observatory/internal/hosting"
 "example.com/site-observatory/internal/storage"
)

type regruClient interface {
 Account(context.Context,string,string)(hosting.RegruInfo,error)
}

type firstvdsClient interface {
 Services(context.Context,string,string)([]hosting.FirstVDSService,error)
}

type Runner struct {
 db *storage.DB
 vault *hosting.Vault
 api *hosting.Beget
 spaceweb *hosting.SpaceWeb
 timeweb *hosting.Timeweb
 regru regruClient
 firstvds firstvdsClient
 mu sync.Mutex
}
func New(db *storage.DB,dir string)(*Runner,error){
 if _,e:=os.Stat(filepath.Join(dir,"hosting.key"));os.IsNotExist(e){
  var count int
  if e=db.QueryRow("SELECT COUNT(*) FROM hosting_billing").Scan(&count);e!=nil{return nil,e}
  if count>0{return nil,errors.New("hosting.key missing; restore matching key from backup")}
 }else if e!=nil{return nil,e}
 v,e:=hosting.OpenVault(dir);if e!=nil{return nil,e}
 return &Runner{db:db,vault:v,api:hosting.NewBeget(),spaceweb:hosting.NewSpaceWeb(),timeweb:hosting.NewTimeweb(),regru:hosting.NewRegru(),firstvds:hosting.NewFirstVDS()},nil
}
func(r *Runner) Connect(ctx context.Context,a storage.HostingAccount,password string)error{
 if a.Provider!="beget"||a.Login==""{return errors.New("invalid Beget account")}
 r.mu.Lock();defer r.mu.Unlock()
 info,e:=r.api.Account(ctx,a.Login,password);if e!=nil{return e}
 cipher,e:=r.vault.Seal(a.ID,password);if e!=nil{return e}
 return r.db.ConnectVerifiedBeget(a,cipher,info.Plan,info.Balance,info.DaysToBlock,time.Now())
}
func(r *Runner) Disconnect(id int64)error{
 r.mu.Lock();defer r.mu.Unlock()
 return r.db.DisconnectHostingBilling(id)
}
func(r *Runner) Refresh(ctx context.Context,id int64)error{
 r.mu.Lock();defer r.mu.Unlock()
 c,e:=r.db.HostingCredential(id);if e!=nil{return e}
 pass,e:=r.vault.Unseal(id,c.Ciphertext)
 if e!=nil{_ = r.db.SaveHostingRefresh(c,"",0,0,time.Now(),true);return e}
 info,e:=r.api.Account(ctx,c.Login,pass)
 if e!=nil{_ = r.db.SaveHostingRefresh(c,"",0,0,time.Now(),true);return e}
 return r.db.SaveHostingRefresh(c,info.Plan,info.Balance,info.DaysToBlock,time.Now(),false)
}
func(r *Runner) Run(ctx context.Context){
 ticker:=time.NewTicker(time.Minute);defer ticker.Stop()
 for {
  ids,e:=r.db.DueHostingAccounts(time.Now())
  if e==nil{for _,id:=range ids{if ctx.Err()!=nil{return};_ = r.Refresh(ctx,id)}}
  sw,e:=r.db.DueSpaceWebAccounts(time.Now())
  if e==nil{for _,id:=range sw{if ctx.Err()!=nil{return};_ = r.RefreshSpaceWeb(ctx,id)}}
  tw,e:=r.db.DueTimewebAccounts(time.Now())
  if e==nil{for _,id:=range tw{if ctx.Err()!=nil{return};_ = r.RefreshTimeweb(ctx,id)}}
  r.refreshDueRegru(ctx,time.Now())
  r.refreshDueFirstVDS(ctx,time.Now())
  select{case <-ctx.Done():return;case <-ticker.C:}
 }
}

func(r *Runner) Matches(ctx context.Context,aid,sid int64)([]Match,error){
 r.mu.Lock()
 c,e:=r.db.HostingCredential(aid)
 if e!=nil{r.mu.Unlock();return nil,e}
 pass,e:=r.vault.Unseal(aid,c.Ciphertext)
 if e!=nil{r.mu.Unlock();return nil,e}
 names,e:=r.api.Domains(ctx,c.Login,pass)
 r.mu.Unlock()
 if e!=nil{return nil,e}
 return r.matchNames(names,sid)
}
func(r *Runner) matchNames(names []string,sid int64)([]Match,error){
 monitors,e:=r.db.Monitors();if e!=nil{return nil,e}
 matches:=MatchDomains(names,monitors)
 for i:=range matches{
  bindings,e:=r.db.HostingForMonitor(matches[i].ID);if e!=nil{return nil,e}
  for _,b:=range bindings{if b.Service.ID==sid{matches[i].Linked=true}else{matches[i].OtherHosting=true}}
 }
 return matches,nil
}

func spaceWebSnapshot(info hosting.SpaceWebInfo)storage.SpaceWebBilling{
 return storage.SpaceWebBilling{HostingBilling:storage.HostingBilling{Balance:info.Balance,Days:info.DaysToBlock},BonusBalance:info.BonusBalance,Status:info.Status,BlockDate:info.BlockDate}
}
func(r *Runner) ConnectSpaceWeb(ctx context.Context,a storage.HostingAccount,token string)error{
 if a.Provider!="spaceweb"{return errors.New("not a SpaceWeb account")}
 r.mu.Lock();defer r.mu.Unlock()
 info,e:=r.spaceweb.Account(ctx,token);if e!=nil{return e}
 cipher,e:=r.vault.Seal(a.ID,token);if e!=nil{return e}
 return r.db.ConnectVerifiedSpaceWeb(a,cipher,spaceWebSnapshot(info),time.Now())
}
func(r *Runner) RefreshSpaceWeb(ctx context.Context,id int64)error{
 r.mu.Lock();defer r.mu.Unlock()
 c,e:=r.db.SpaceWebCredential(id);if e!=nil{return e}
 token,e:=r.vault.Unseal(id,c.Ciphertext)
 if e!=nil{_ = r.db.SaveSpaceWebRefresh(c,storage.SpaceWebBilling{},time.Now(),true);return e}
 info,e:=r.spaceweb.Account(ctx,token)
 if e!=nil{_ = r.db.SaveSpaceWebRefresh(c,storage.SpaceWebBilling{},time.Now(),true);return e}
 return r.db.SaveSpaceWebRefresh(c,spaceWebSnapshot(info),time.Now(),false)
}
func(r *Runner) MatchesSpaceWeb(ctx context.Context,aid,sid int64)([]Match,error){
 r.mu.Lock()
 c,e:=r.db.SpaceWebCredential(aid)
 if e!=nil{r.mu.Unlock();return nil,e}
 token,e:=r.vault.Unseal(aid,c.Ciphertext)
 if e!=nil{r.mu.Unlock();return nil,e}
 names,e:=r.spaceweb.TechnicalDomains(ctx,token)
 r.mu.Unlock()
 if e!=nil{return nil,e}
 return r.matchNames(names,sid)
}

 // ConnectSpaceWebLogin obtains a token once and delegates to the existing
 // verified, encrypted token storage path. It never saves the password.
func(r *Runner) ConnectSpaceWebLogin(ctx context.Context,a storage.HostingAccount,login,password string)error{
 if a.Provider!="spaceweb"{return errors.New("not a SpaceWeb account")}
 if a.Login!=""&&a.Login!=login{return errors.New("SpaceWeb login mismatch")}
 token,e:=r.spaceweb.GetToken(ctx,login,password)
 if e!=nil{return e}
 return r.ConnectSpaceWeb(ctx,a,token)
}

func regruSnapshot(info hosting.RegruInfo)storage.RegruBilling{
 b:=storage.RegruBilling{HostingBilling:storage.HostingBilling{Balance:info.Balance.Balance},Currency:info.Balance.Currency,Services:make([]storage.RegruService,0,len(info.Services))}
 for _,s:=range info.Services{b.Services=append(b.Services,storage.RegruService{RemoteID:s.ID,Domain:s.Domain,Type:s.Type,Subtype:s.Subtype,State:s.State,ExpirationDate:s.ExpirationDate})}
 return b
}
func(r *Runner) ConnectRegru(ctx context.Context,a storage.HostingAccount,password string)error{
 if a.Provider!="reg.ru"||a.Login==""{return errors.New("invalid REG.RU account")}
 r.mu.Lock();defer r.mu.Unlock()
 info,e:=r.regru.Account(ctx,a.Login,password);if e!=nil{return e}
 cipher,e:=r.vault.Seal(a.ID,password);if e!=nil{return e}
 return r.db.ConnectVerifiedRegru(a,cipher,regruSnapshot(info),time.Now())
}
func(r *Runner) RefreshRegru(ctx context.Context,id int64)error{
 r.mu.Lock();defer r.mu.Unlock()
 return r.refreshRegruLocked(ctx,id)
}
func(r *Runner) refreshRegruLocked(ctx context.Context,id int64)error{
 if e:=ctx.Err();e!=nil{return e}
 c,e:=r.db.RegruCredential(id);if e!=nil{return e}
 pass,e:=r.vault.Unseal(id,c.Ciphertext)
 if e!=nil{_ = r.db.SaveRegruRefresh(c,storage.RegruBilling{},time.Now(),true);return e}
 info,e:=r.regru.Account(ctx,c.Login,pass)
 if ctx.Err()!=nil{return ctx.Err()}
 if e!=nil{_ = r.db.SaveRegruRefresh(c,storage.RegruBilling{},time.Now(),true);return e}
 e=r.db.SaveRegruRefresh(c,regruSnapshot(info),time.Now(),false)
 if e!=nil{_ = r.db.SaveRegruRefresh(c,storage.RegruBilling{},time.Now(),true)}
 return e
}
func(r *Runner) DisconnectRegru(a storage.HostingAccount)error{
 r.mu.Lock();defer r.mu.Unlock()
 return r.db.DisconnectVerifiedRegru(a)
}

 // Recheck the due list after taking the shared mutex so a simultaneous
 // manual refresh or credential replacement does not cause a duplicate call.
func(r *Runner) refreshDueRegru(ctx context.Context,now time.Time){
 if ctx.Err()!=nil{return}
 ids,e:=r.db.DueRegruAccounts(now);if e!=nil{return}
 for _,id:=range ids{
  if ctx.Err()!=nil{return}
  r.mu.Lock()
  var due int
  e=r.db.QueryRow("SELECT COUNT(*) FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id JOIN hosting_regru_details x ON x.account_id=b.account_id WHERE a.provider='reg.ru' AND b.account_id=? AND b.attempted_at<=?",id,now.UTC().Add(-24*time.Hour).Format(time.RFC3339)).Scan(&due)
  if e==nil&&due==1&&ctx.Err()==nil{_ = r.refreshRegruLocked(ctx,id)}
  r.mu.Unlock()
 }
}

type timewebSecrets struct{
 AppKey string
 Token string
}
func timewebSnapshot(info hosting.TimewebInfo)storage.TimewebBilling{
 return storage.TimewebBilling{HostingBilling:storage.HostingBilling{Plan:strconv.Itoa(info.PlanID),Balance:info.Balance,Days:int(math.Floor(info.DaysLeft))},AvailableBalance:info.AvailableBalance,MonthlyFee:info.MonthlyFee,PlanExpiresDate:info.PlanExpiresDate,Blocked:info.Blocked}
}
func(r *Runner) ConnectTimeweb(ctx context.Context,a storage.HostingAccount,appkey,token string)error{
 if a.Provider!="timeweb"||a.Login==""{return errors.New("invalid Timeweb account")}
 r.mu.Lock();defer r.mu.Unlock()
 info,e:=r.timeweb.Account(ctx,a.Login,appkey,token);if e!=nil{return e}
 raw,e:=json.Marshal(timewebSecrets{AppKey:appkey,Token:token});if e!=nil{return errors.New("cannot encode Timeweb credentials")}
 cipher,e:=r.vault.Seal(a.ID,string(raw));if e!=nil{return e}
 return r.db.ConnectVerifiedTimeweb(a,cipher,timewebSnapshot(info),time.Now())
}
func(r *Runner) ConnectTimewebLogin(ctx context.Context,a storage.HostingAccount,appkey,password string)error{
 if a.Provider!="timeweb"||a.Login==""{return errors.New("invalid Timeweb account")}
 token,e:=r.timeweb.GetToken(ctx,a.Login,password,appkey);if e!=nil{return e}
 return r.ConnectTimeweb(ctx,a,appkey,token)
}
func(r *Runner) RefreshTimeweb(ctx context.Context,id int64)error{
 r.mu.Lock();defer r.mu.Unlock()
 c,e:=r.db.TimewebCredential(id);if e!=nil{return e}
 raw,e:=r.vault.Unseal(id,c.Ciphertext)
 var secrets timewebSecrets
 if e!=nil||json.Unmarshal([]byte(raw),&secrets)!=nil{
  _=r.db.SaveTimewebRefresh(c,storage.TimewebBilling{},time.Now(),true)
  return errors.New("cannot decrypt Timeweb credentials")
 }
 info,e:=r.timeweb.Account(ctx,c.Login,secrets.AppKey,secrets.Token)
 if ctx.Err()!=nil{return ctx.Err()}
 if e!=nil{_ = r.db.SaveTimewebRefresh(c,storage.TimewebBilling{},time.Now(),true);return e}
 return r.db.SaveTimewebRefresh(c,timewebSnapshot(info),time.Now(),false)
}


func firstvdsSnapshot(services []hosting.FirstVDSService)storage.FirstVDSBilling{
 var b storage.FirstVDSBilling
 if services==nil{return b}
 b.Services=make([]storage.FirstVDSService,0,len(services))
 for _,s:=range services{
  b.Services=append(b.Services,storage.FirstVDSService{RemoteID:s.ID,Name:s.Name,Domain:s.Domain,IP:s.IP,Plan:s.Plan,Status:s.Status,StatusMessage:s.StatusMessage,Cost:s.Cost,ExpirationDate:s.ExpirationDate})
 }
 return b
}
func(r *Runner) ConnectFirstVDS(ctx context.Context,a storage.HostingAccount,password string)error{
 if a.Provider!="firstvds"||a.Login==""||password==""{return errors.New("invalid FirstVDS account")}
 r.mu.Lock();defer r.mu.Unlock()
 if e:=ctx.Err();e!=nil{return e}
 services,e:=r.firstvds.Services(ctx,a.Login,password);if e!=nil{return e}
 if e=ctx.Err();e!=nil{return e}
 cipher,e:=r.vault.Seal(a.ID,password);if e!=nil{return e}
 return r.db.ConnectVerifiedFirstVDS(a,cipher,firstvdsSnapshot(services),time.Now())
}
func(r *Runner) RefreshFirstVDS(ctx context.Context,id int64)error{
 r.mu.Lock();defer r.mu.Unlock()
 return r.refreshFirstVDSLocked(ctx,id)
}
func(r *Runner) refreshFirstVDSLocked(ctx context.Context,id int64)error{
 if e:=ctx.Err();e!=nil{return e}
 c,e:=r.db.FirstVDSCredential(id);if e!=nil{return e}
 fail:=func(err error)error{
  if saveErr:=r.db.SaveFirstVDSRefresh(c,storage.FirstVDSBilling{},time.Now(),true);saveErr!=nil{return errors.Join(err,saveErr)}
  return err
 }
 pass,e:=r.vault.Unseal(id,c.Ciphertext)
 if e!=nil{return fail(errors.New("cannot decrypt FirstVDS credentials"))}
 services,e:=r.firstvds.Services(ctx,c.Login,pass)
 if ctx.Err()!=nil{return ctx.Err()}
 if e!=nil{return fail(e)}
 e=r.db.SaveFirstVDSRefresh(c,firstvdsSnapshot(services),time.Now(),false)
 if e!=nil{return fail(e)}
 return nil
}
func(r *Runner) DisconnectFirstVDS(a storage.HostingAccount)error{
 r.mu.Lock();defer r.mu.Unlock()
 return r.db.DisconnectVerifiedFirstVDS(a)
}
func(r *Runner) refreshDueFirstVDS(ctx context.Context,now time.Time){
 if ctx.Err()!=nil{return}
 ids,e:=r.db.DueFirstVDSAccounts(now);if e!=nil{return}
 for _,id:=range ids{
  if ctx.Err()!=nil{return}
  r.mu.Lock()
  var due int
  e=r.db.QueryRow("SELECT COUNT(*) FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id JOIN hosting_firstvds_details x ON x.account_id=b.account_id WHERE a.provider='firstvds' AND b.account_id=? AND b.attempted_at<=?",id,now.UTC().Add(-24*time.Hour).Format(time.RFC3339)).Scan(&due)
  if e==nil&&due==1&&ctx.Err()==nil{_ = r.refreshFirstVDSLocked(ctx,id)}
  r.mu.Unlock()
 }
}
