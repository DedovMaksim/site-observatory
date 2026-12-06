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
