package storage

import (
 "database/sql"
 "errors"
 "math"
 "strconv"
 "strings"
 "time"
)

// REG.RU stores service deadlines independently of local manual dates.
// HostingBilling.Days is not meaningful for REG.RU; use individual services.
type RegruBilling struct {
 HostingBilling
 Currency string
 Services []RegruService
}
type RegruService struct {
 RemoteID, Domain, Type, Subtype, State, ExpirationDate string
}

func validRegruBilling(b RegruBilling) bool {
 if math.IsNaN(b.Balance)||math.IsInf(b.Balance,0)||strings.TrimSpace(b.Currency)==""||len(b.Currency)>16||b.Services==nil{return false}
 seen:=map[string]bool{}
 for _,s:=range b.Services{
  n,e:=strconv.ParseUint(s.RemoteID,10,64)
  if e!=nil||n==0||strconv.FormatUint(n,10)!=s.RemoteID||seen[s.RemoteID]||s.Type!="srv_hosting_ispmgr"||!ValidHostingDate(s.ExpirationDate){return false}
  seen[s.RemoteID]=true
 }
 return true
}

// Read the billing and service rows in a single transaction for consistency.
func(d *DB) RegruBilling(id int64)(RegruBilling,error){
 var b RegruBilling
 tx,e:=d.Begin();if e!=nil{return b,e};defer tx.Rollback()
 e=tx.QueryRow(`SELECT b.balance,b.checked_at,b.last_error,x.currency FROM hosting_billing b JOIN hosting_regru_details x ON x.account_id=b.account_id JOIN hosting_accounts a ON a.id=b.account_id WHERE a.id=? AND a.provider='reg.ru'`,id).Scan(&b.Balance,&b.CheckedAt,&b.LastError,&b.Currency)
 if e!=nil{return RegruBilling{},e}
 rows,e:=tx.Query(`SELECT remote_id,domain,service_type,subtype,state,expiration_date FROM hosting_regru_services WHERE account_id=? ORDER BY remote_id`,id)
 if e!=nil{return RegruBilling{},e}
 b.Services=make([]RegruService,0)
 for rows.Next(){
  var s RegruService
  if e=rows.Scan(&s.RemoteID,&s.Domain,&s.Type,&s.Subtype,&s.State,&s.ExpirationDate);e!=nil{rows.Close();return RegruBilling{},e}
  b.Services=append(b.Services,s)
 }
 e=rows.Err();rows.Close()
 if e!=nil{return RegruBilling{},e}
 if e=tx.Commit();e!=nil{return RegruBilling{},e}
 b.Connected=true
 return b,nil
}

// The caller must verify credentials with the provider and seal the password
// using the existing hosting vault before calling this method.
func(d *DB) ConnectVerifiedRegru(a HostingAccount,cipher string,b RegruBilling,now time.Time)error{
 if a.Provider!="reg.ru"||strings.TrimSpace(a.Login)==""||cipher==""||!validRegruBilling(b){return errors.New("invalid REG.RU billing data")}
 tx,e:=d.Begin();if e!=nil{return e};defer tx.Rollback()
 at:=now.UTC().Format(time.RFC3339)
 result,e:=tx.Exec(`INSERT INTO hosting_billing(account_id,ciphertext,plan,balance,days,checked_at,attempted_at)
 SELECT id,?,'',?,0,?,? FROM hosting_accounts WHERE id=? AND provider='reg.ru' AND login=?
 ON CONFLICT(account_id) DO UPDATE SET ciphertext=excluded.ciphertext,plan='',balance=excluded.balance,days=0,checked_at=excluded.checked_at,attempted_at=excluded.attempted_at,last_error=''`,cipher,b.Balance,at,at,a.ID,a.Login)
 if e!=nil{return e}
 n,e:=result.RowsAffected();if e!=nil{return e};if n==0{return sql.ErrNoRows}
 if e=writeRegruSnapshot(tx,a.ID,b);e!=nil{return e}
 return tx.Commit()
}

func writeRegruSnapshot(tx *sql.Tx,id int64,b RegruBilling)error{
 if _,e:=tx.Exec(`INSERT INTO hosting_regru_details(account_id,currency) VALUES(?,?) ON CONFLICT(account_id) DO UPDATE SET currency=excluded.currency`,id,b.Currency);e!=nil{return e}
 // Replace only the provider snapshot, never local hosting services or links.
 if _,e:=tx.Exec("DELETE FROM hosting_regru_services WHERE account_id=?",id);e!=nil{return e}
 for _,s:=range b.Services{
  if _,e:=tx.Exec(`INSERT INTO hosting_regru_services(account_id,remote_id,domain,service_type,subtype,state,expiration_date) VALUES(?,?,?,?,?,?,?)`,id,s.RemoteID,s.Domain,s.Type,s.Subtype,s.State,s.ExpirationDate);e!=nil{return e}
 }
 return nil
}

func(d *DB) RegruCredential(id int64)(HostingCredential,error){
 var c HostingCredential
 e:=d.QueryRow(`SELECT a.id,a.login,b.ciphertext FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id JOIN hosting_regru_details x ON x.account_id=b.account_id WHERE a.id=? AND a.provider='reg.ru'`,id).Scan(&c.AccountID,&c.Login,&c.Ciphertext)
 return c,e
}

func(d *DB) DueRegruAccounts(now time.Time)([]int64,error){
 rows,e:=d.Query(`SELECT b.account_id FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id JOIN hosting_regru_details x ON x.account_id=b.account_id WHERE a.provider='reg.ru' AND b.attempted_at<=? ORDER BY b.attempted_at,b.account_id LIMIT 100`,now.UTC().Add(-24*time.Hour).Format(time.RFC3339))
 if e!=nil{return nil,e};defer rows.Close()
 ids:=[]int64{}
 for rows.Next(){var id int64;if e=rows.Scan(&id);e!=nil{return nil,e};ids=append(ids,id)}
 return ids,rows.Err()
}

func(d *DB) SaveRegruRefresh(c HostingCredential,b RegruBilling,now time.Time,failed bool)error{
 if c.Ciphertext==""||(!failed&&!validRegruBilling(b)){return errors.New("invalid REG.RU refresh")}
 tx,e:=d.Begin();if e!=nil{return e};defer tx.Rollback()
 at:=now.UTC().Format(time.RFC3339)
 var result sql.Result
 if failed{
  result,e=tx.Exec(`UPDATE hosting_billing SET attempted_at=?,last_error='Ошибка синхронизации REG.RU' WHERE account_id=? AND ciphertext=? AND EXISTS(SELECT 1 FROM hosting_accounts a JOIN hosting_regru_details x ON x.account_id=a.id WHERE a.id=hosting_billing.account_id AND a.provider='reg.ru' AND a.login=?)`,at,c.AccountID,c.Ciphertext,c.Login)
 }else{
  result,e=tx.Exec(`UPDATE hosting_billing SET balance=?,checked_at=?,attempted_at=?,last_error='' WHERE account_id=? AND ciphertext=? AND EXISTS(SELECT 1 FROM hosting_accounts a JOIN hosting_regru_details x ON x.account_id=a.id WHERE a.id=hosting_billing.account_id AND a.provider='reg.ru' AND a.login=?)`,b.Balance,at,at,c.AccountID,c.Ciphertext,c.Login)
 }
 if e!=nil{return e}
 n,e:=result.RowsAffected();if e!=nil{return e};if n==0{return sql.ErrNoRows}
 if !failed{if e=writeRegruSnapshot(tx,c.AccountID,b);e!=nil{return e}}
 return tx.Commit()
}

func(d *DB) DisconnectVerifiedRegru(a HostingAccount)error{
 if a.Provider!="reg.ru"{return errors.New("not a REG.RU account")}
 result,e:=d.Exec(`DELETE FROM hosting_billing WHERE account_id=? AND EXISTS(SELECT 1 FROM hosting_accounts a WHERE a.id=hosting_billing.account_id AND a.provider='reg.ru' AND a.login=?)`,a.ID,a.Login)
 if e!=nil{return e}
 n,e:=result.RowsAffected();if e!=nil{return e};if n==0{return sql.ErrNoRows}
 return nil
}

type RegruLink struct {
 ServiceID int64
 RemoteID string
 // Found means the remote ID exists in the latest saved snapshot, not that it is fresh.
 Found bool
 Remote RegruService
}

var ErrRegruAlreadyLinked = errors.New("REG.RU service already linked")
var ErrRegruSnapshotStale = errors.New("REG.RU snapshot unavailable or stale")

func(d *DB) RegruLinks(aid int64)([]RegruLink,error){
 rows,e:=d.Query(`SELECT l.service_id,l.remote_id,COALESCE(r.remote_id,''),COALESCE(r.domain,''),COALESCE(r.service_type,''),COALESCE(r.subtype,''),COALESCE(r.state,''),COALESCE(r.expiration_date,'') FROM hosting_regru_links l JOIN hosting_services s ON s.id=l.service_id AND s.account_id=l.account_id LEFT JOIN hosting_regru_services r ON r.account_id=l.account_id AND r.remote_id=l.remote_id WHERE l.account_id=? ORDER BY l.service_id`,aid)
 if e!=nil{return nil,e};defer rows.Close()
 out:=[]RegruLink{}
 for rows.Next(){
  var l RegruLink
  if e=rows.Scan(&l.ServiceID,&l.RemoteID,&l.Remote.RemoteID,&l.Remote.Domain,&l.Remote.Type,&l.Remote.Subtype,&l.Remote.State,&l.Remote.ExpirationDate);e!=nil{return nil,e}
  l.Found=l.Remote.RemoteID!=""
  out=append(out,l)
 }
 return out,rows.Err()
}

// SetRegruLink requires a fresh snapshot and a matching shared hosting service.
// An existing link may be replaced explicitly, but never stolen from another service.
func(d *DB) SetRegruLink(aid,sid int64,remoteID string,now time.Time)error{
 tx,e:=d.Begin();if e!=nil{return e};defer tx.Rollback()
 result,e:=tx.Exec(`UPDATE hosting_services SET name=name WHERE id=? AND account_id=? AND kind='shared' AND EXISTS(SELECT 1 FROM hosting_accounts a WHERE a.id=hosting_services.account_id AND a.provider='reg.ru')`,sid,aid)
 if e!=nil{return e}
 n,e:=result.RowsAffected();if e!=nil{return e};if n==0{return sql.ErrNoRows}
 var checked,lastError string
 e=tx.QueryRow(`SELECT checked_at,last_error FROM hosting_billing WHERE account_id=? AND EXISTS(SELECT 1 FROM hosting_regru_details WHERE account_id=?)`,aid,aid).Scan(&checked,&lastError)
 if errors.Is(e,sql.ErrNoRows){return ErrRegruSnapshotStale};if e!=nil{return e}
 at,e:=time.Parse(time.RFC3339,checked)
 if e!=nil||lastError!=""||at.After(now)||now.Sub(at)>36*time.Hour{return ErrRegruSnapshotStale}
 var exists int
 if e=tx.QueryRow("SELECT COUNT(*) FROM hosting_regru_services WHERE account_id=? AND remote_id=?",aid,remoteID).Scan(&exists);e!=nil{return e}
 if exists==0{return sql.ErrNoRows}
 if e=tx.QueryRow("SELECT COUNT(*) FROM hosting_regru_links WHERE account_id=? AND remote_id=? AND service_id<>?",aid,remoteID,sid).Scan(&exists);e!=nil{return e}
 if exists!=0{return ErrRegruAlreadyLinked}
 if _,e=tx.Exec(`INSERT INTO hosting_regru_links(service_id,account_id,remote_id) VALUES(?,?,?) ON CONFLICT(service_id) DO UPDATE SET remote_id=excluded.remote_id`,sid,aid,remoteID);e!=nil{return e}
 return tx.Commit()
}

// Unlinking is allowed even after API disconnect or disappearance of the remote service.
func(d *DB) DeleteRegruLink(aid,sid int64)error{
 result,e:=d.Exec(`DELETE FROM hosting_regru_links WHERE account_id=? AND service_id=?`,aid,sid)
 if e!=nil{return e}
 n,e:=result.RowsAffected();if e!=nil{return e};if n==0{return sql.ErrNoRows}
 return nil
}

// ImportRegruService creates a local shared service and its explicit mapping
// in the same transaction. It never overwrites an existing local service.
func(d *DB) ImportRegruService(aid int64,remoteID string,now time.Time)(int64,error){
 tx,e:=d.Begin();if e!=nil{return 0,e};defer tx.Rollback()
 // Obtain a write lock before reading the snapshot and checking uniqueness.
 result,e:=tx.Exec("UPDATE hosting_accounts SET name=name WHERE id=? AND provider='reg.ru'",aid)
 if e!=nil{return 0,e}
 n,e:=result.RowsAffected();if e!=nil{return 0,e};if n==0{return 0,sql.ErrNoRows}
 var checked,lastError string
 e=tx.QueryRow("SELECT checked_at,last_error FROM hosting_billing WHERE account_id=? AND EXISTS(SELECT 1 FROM hosting_regru_details WHERE account_id=?)",aid,aid).Scan(&checked,&lastError)
 if errors.Is(e,sql.ErrNoRows){return 0,ErrRegruSnapshotStale};if e!=nil{return 0,e}
 stamp,e:=time.Parse(time.RFC3339,checked)
 if e!=nil||lastError!=""||stamp.After(now)||now.Sub(stamp)>36*time.Hour{return 0,ErrRegruSnapshotStale}
 var domain,subtype string
 e=tx.QueryRow("SELECT domain,subtype FROM hosting_regru_services WHERE account_id=? AND remote_id=? AND service_type='srv_hosting_ispmgr'",aid,remoteID).Scan(&domain,&subtype)
 if e!=nil{return 0,e}
 var existing int
 if e=tx.QueryRow("SELECT COUNT(*) FROM hosting_regru_links WHERE account_id=? AND remote_id=?",aid,remoteID).Scan(&existing);e!=nil{return 0,e}
 if existing!=0{return 0,ErrRegruAlreadyLinked}
 // Avoid accidental duplicates: if a local shared service is still unmapped,
 // ask the user to map it explicitly instead of creating another service.
 if e=tx.QueryRow("SELECT COUNT(*) FROM hosting_services s WHERE s.account_id=? AND s.kind='shared' AND NOT EXISTS(SELECT 1 FROM hosting_regru_links l WHERE l.service_id=s.id)",aid).Scan(&existing);e!=nil{return 0,e}
 if existing!=0{return 0,ErrRegruUnmappedLocal}
 name:="REG.RU "+remoteID
 if strings.TrimSpace(domain)!=""{name=strings.TrimSpace(domain)+" — "+name}else if strings.TrimSpace(subtype)!=""{name=strings.TrimSpace(subtype)+" — "+name}
 if len(name)>150{name="REG.RU "+remoteID}
 result,e=tx.Exec("INSERT INTO hosting_services(account_id,name,kind,manual_expiry) VALUES(?,?,'shared','')",aid,name)
 if e!=nil{return 0,e}
 sid,e:=result.LastInsertId();if e!=nil{return 0,e}
 if _,e=tx.Exec("INSERT INTO hosting_regru_links(service_id,account_id,remote_id) VALUES(?,?,?)",sid,aid,remoteID);e!=nil{return 0,e}
 if e=tx.Commit();e!=nil{return 0,e}
 return sid,nil
}
var ErrRegruUnmappedLocal=errors.New("map existing local shared hosting service first")
