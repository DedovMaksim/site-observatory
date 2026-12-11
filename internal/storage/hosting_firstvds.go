package storage

import (
 "database/sql"
 "errors"
 "strconv"
 "strings"
 "time"
)

// FirstVDSBilling deliberately has no balance: the provider's account
// balance has not yet been verified. Deadlines belong to individual services.
type FirstVDSBilling struct {
 Connected bool
 CheckedAt, LastError string
 Services []FirstVDSService
}
type FirstVDSService struct {
 RemoteID, Name, Domain, IP, Plan, Status, StatusMessage, Cost, ExpirationDate string
}

func validFirstVDSSnapshot(b FirstVDSBilling) bool {
 if b.Services==nil{return false}
 seen:=map[string]bool{}
 for _,s:=range b.Services{
  n,e:=strconv.ParseUint(s.RemoteID,10,64)
  if e!=nil||n==0||strconv.FormatUint(n,10)!=s.RemoteID||seen[s.RemoteID]||!ValidHostingDate(s.ExpirationDate){return false}
  seen[s.RemoteID]=true
 }
 return true
}

func(d *DB) FirstVDSBilling(id int64)(FirstVDSBilling,error){
 var b FirstVDSBilling
 tx,e:=d.Begin();if e!=nil{return b,e};defer tx.Rollback()
 e=tx.QueryRow(`SELECT b.checked_at,b.last_error FROM hosting_billing b JOIN hosting_firstvds_details x ON x.account_id=b.account_id JOIN hosting_accounts a ON a.id=b.account_id WHERE a.id=? AND a.provider='firstvds'`,id).Scan(&b.CheckedAt,&b.LastError)
 if e!=nil{return FirstVDSBilling{},e}
 rows,e:=tx.Query(`SELECT remote_id,name,domain,ip,plan,status,status_message,cost,expiration_date FROM hosting_firstvds_services WHERE account_id=? ORDER BY remote_id`,id)
 if e!=nil{return FirstVDSBilling{},e}
 b.Services=make([]FirstVDSService,0)
 for rows.Next(){
  var s FirstVDSService
  if e=rows.Scan(&s.RemoteID,&s.Name,&s.Domain,&s.IP,&s.Plan,&s.Status,&s.StatusMessage,&s.Cost,&s.ExpirationDate);e!=nil{rows.Close();return FirstVDSBilling{},e}
  b.Services=append(b.Services,s)
 }
 e=rows.Err();rows.Close();if e!=nil{return FirstVDSBilling{},e}
 if e=tx.Commit();e!=nil{return FirstVDSBilling{},e}
 b.Connected=true
 return b,nil
}

// The caller must verify credentials with the provider and encrypt them
// using the hosting vault before committing a connection.
func(d *DB) ConnectVerifiedFirstVDS(a HostingAccount,cipher string,b FirstVDSBilling,now time.Time)error{
 if a.Provider!="firstvds"||strings.TrimSpace(a.Login)==""||cipher==""||!validFirstVDSSnapshot(b){return errors.New("invalid FirstVDS snapshot")}
 tx,e:=d.Begin();if e!=nil{return e};defer tx.Rollback()
 at:=now.UTC().Format(time.RFC3339)
 result,e:=tx.Exec(`INSERT INTO hosting_billing(account_id,ciphertext,plan,balance,days,checked_at,attempted_at)
 SELECT id,?,'',0,0,?,? FROM hosting_accounts WHERE id=? AND provider='firstvds' AND login=?
 ON CONFLICT(account_id) DO UPDATE SET ciphertext=excluded.ciphertext,plan='',balance=0,days=0,checked_at=excluded.checked_at,attempted_at=excluded.attempted_at,last_error=''`,cipher,at,at,a.ID,a.Login)
 if e!=nil{return e}
 n,e:=result.RowsAffected();if e!=nil{return e};if n==0{return sql.ErrNoRows}
 if e=writeFirstVDSSnapshot(tx,a.ID,b);e!=nil{return e}
 return tx.Commit()
}

func writeFirstVDSSnapshot(tx *sql.Tx,id int64,b FirstVDSBilling)error{
 if _,e:=tx.Exec("INSERT INTO hosting_firstvds_details(account_id) VALUES(?) ON CONFLICT(account_id) DO NOTHING",id);e!=nil{return e}
 if _,e:=tx.Exec("DELETE FROM hosting_firstvds_services WHERE account_id=?",id);e!=nil{return e}
 for _,s:=range b.Services{
  if _,e:=tx.Exec(`INSERT INTO hosting_firstvds_services(account_id,remote_id,name,domain,ip,plan,status,status_message,cost,expiration_date) VALUES(?,?,?,?,?,?,?,?,?,?)`,id,s.RemoteID,s.Name,s.Domain,s.IP,s.Plan,s.Status,s.StatusMessage,s.Cost,s.ExpirationDate);e!=nil{return e}
 }
 return nil
}

func(d *DB) FirstVDSCredential(id int64)(HostingCredential,error){
 var c HostingCredential
 e:=d.QueryRow(`SELECT a.id,a.login,b.ciphertext FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id JOIN hosting_firstvds_details x ON x.account_id=b.account_id WHERE a.id=? AND a.provider='firstvds'`,id).Scan(&c.AccountID,&c.Login,&c.Ciphertext)
 return c,e
}

func(d *DB) DueFirstVDSAccounts(now time.Time)([]int64,error){
 rows,e:=d.Query(`SELECT b.account_id FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id JOIN hosting_firstvds_details x ON x.account_id=b.account_id WHERE a.provider='firstvds' AND b.attempted_at<=? ORDER BY b.attempted_at,b.account_id LIMIT 100`,now.UTC().Add(-24*time.Hour).Format(time.RFC3339))
 if e!=nil{return nil,e};defer rows.Close()
 ids:=[]int64{}
 for rows.Next(){var id int64;if e=rows.Scan(&id);e!=nil{return nil,e};ids=append(ids,id)}
 return ids,rows.Err()
}

func(d *DB) SaveFirstVDSRefresh(c HostingCredential,b FirstVDSBilling,now time.Time,failed bool)error{
 if c.Ciphertext==""||(!failed&&!validFirstVDSSnapshot(b)){return errors.New("invalid FirstVDS refresh")}
 tx,e:=d.Begin();if e!=nil{return e};defer tx.Rollback()
 at:=now.UTC().Format(time.RFC3339)
 guard:=` WHERE account_id=? AND ciphertext=? AND EXISTS(SELECT 1 FROM hosting_accounts a JOIN hosting_firstvds_details x ON x.account_id=a.id WHERE a.id=hosting_billing.account_id AND a.provider='firstvds' AND a.login=?)`
 var result sql.Result
 if failed{
  result,e=tx.Exec("UPDATE hosting_billing SET attempted_at=?,last_error='Ошибка синхронизации FirstVDS'"+guard,at,c.AccountID,c.Ciphertext,c.Login)
 }else{
  result,e=tx.Exec("UPDATE hosting_billing SET checked_at=?,attempted_at=?,last_error=''"+guard,at,at,c.AccountID,c.Ciphertext,c.Login)
 }
 if e!=nil{return e}
 n,e:=result.RowsAffected();if e!=nil{return e};if n==0{return sql.ErrNoRows}
 if !failed{if e=writeFirstVDSSnapshot(tx,c.AccountID,b);e!=nil{return e}}
 return tx.Commit()
}

func(d *DB) DisconnectVerifiedFirstVDS(a HostingAccount)error{
 if a.Provider!="firstvds"{return errors.New("not a FirstVDS account")}
 result,e:=d.Exec(`DELETE FROM hosting_billing WHERE account_id=? AND EXISTS(SELECT 1 FROM hosting_accounts a WHERE a.id=hosting_billing.account_id AND a.provider='firstvds' AND a.login=?)`,a.ID,a.Login)
 if e!=nil{return e}
 n,e:=result.RowsAffected();if e!=nil{return e};if n==0{return sql.ErrNoRows}
 return nil
}
