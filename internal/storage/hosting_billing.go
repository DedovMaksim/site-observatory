package storage

import (
 "time"
 "database/sql"
)

type HostingBilling struct {
 Connected bool
 Plan string
 Balance float64
 Days int
 CheckedAt,LastError string
}
type HostingCredential struct {
 AccountID int64
 Login string
 Ciphertext string
}
func(d *DB) HostingBilling(id int64)(HostingBilling,error){
 var b HostingBilling
 e:=d.QueryRow(`SELECT plan,balance,days,checked_at,last_error FROM hosting_billing WHERE account_id=?`,id).Scan(&b.Plan,&b.Balance,&b.Days,&b.CheckedAt,&b.LastError)
 b.Connected=e==nil
 return b,e
}
func(d *DB) BegetAccountForMonitor(mid,aid int64)(HostingAccount,error){
 var a HostingAccount
 e:=d.QueryRow(`SELECT a.id,a.provider,a.name,a.login FROM hosting_accounts a WHERE a.id=? AND a.provider='beget' AND EXISTS(SELECT 1 FROM hosting_services s JOIN monitor_hosting m ON m.service_id=s.id WHERE s.account_id=a.id AND s.kind='shared' AND m.monitor_id=?)`,aid,mid).Scan(&a.ID,&a.Provider,&a.Name,&a.Login)
 return a,e
}
func(d *DB) ConnectHostingBilling(id int64,cipher,plan string,balance float64,days int,now time.Time)error{
 at:=now.UTC().Format(time.RFC3339)
 _,e:=d.Exec(`INSERT INTO hosting_billing(account_id,ciphertext,plan,balance,days,checked_at,attempted_at) VALUES(?,?,?,?,?,?,?) ON CONFLICT(account_id) DO UPDATE SET ciphertext=excluded.ciphertext,plan=excluded.plan,balance=excluded.balance,days=excluded.days,checked_at=excluded.checked_at,attempted_at=excluded.attempted_at,last_error=''`,id,cipher,plan,balance,days,at,at)
 return e
}
func(d *DB) DisconnectHostingBilling(id int64)error{
 _,e:=d.Exec(`DELETE FROM hosting_billing WHERE account_id=?`,id);return e
}
func(d *DB) HostingCredential(id int64)(HostingCredential,error){
 var c HostingCredential
 e:=d.QueryRow(`SELECT a.id,a.login,b.ciphertext FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id WHERE a.id=? AND a.provider='beget'`,id).Scan(&c.AccountID,&c.Login,&c.Ciphertext)
 return c,e
}
func(d *DB) DueHostingAccounts(now time.Time)([]int64,error){
 rows,e:=d.Query(`SELECT b.account_id FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id WHERE a.provider='beget' AND b.attempted_at<=? ORDER BY b.attempted_at,b.account_id LIMIT 100`,now.UTC().Add(-24*time.Hour).Format(time.RFC3339))
 if e!=nil{return nil,e};defer rows.Close()
 ids:=[]int64{}
 for rows.Next(){var id int64;if e=rows.Scan(&id);e!=nil{return nil,e};ids=append(ids,id)}
 return ids,rows.Err()
}
func(d *DB) SaveHostingRefresh(c HostingCredential,plan string,balance float64,days int,now time.Time,failed bool)error{
 at:=now.UTC().Format(time.RFC3339)
 if failed{_,e:=d.Exec(`UPDATE hosting_billing SET attempted_at=?,last_error='Ошибка синхронизации Beget' WHERE account_id=? AND ciphertext=?`,at,c.AccountID,c.Ciphertext);return e}
 _,e:=d.Exec(`UPDATE hosting_billing SET plan=?,balance=?,days=?,checked_at=?,attempted_at=?,last_error='' WHERE account_id=? AND ciphertext=?`,plan,balance,days,at,at,c.AccountID,c.Ciphertext)
 return e
}

func (d *DB) HostingAccountByID(id int64)(HostingAccount,error){
 var a HostingAccount
 err:=d.QueryRow("SELECT id,provider,name,login FROM hosting_accounts WHERE id=?",id).Scan(&a.ID,&a.Provider,&a.Name,&a.Login)
 return a,err
}

// Save a verified Beget connection only if the account identity still matches.
func (d *DB) ConnectVerifiedBeget(a HostingAccount,cipher,plan string,balance float64,days int,now time.Time)error{
 at:=now.UTC().Format(time.RFC3339)
 result,err:=d.Exec(`INSERT INTO hosting_billing(account_id,ciphertext,plan,balance,days,checked_at,attempted_at)
 SELECT id,?,?,?,?,?,? FROM hosting_accounts WHERE id=? AND provider='beget' AND login=?
 ON CONFLICT(account_id) DO UPDATE SET ciphertext=excluded.ciphertext,plan=excluded.plan,balance=excluded.balance,days=excluded.days,checked_at=excluded.checked_at,attempted_at=excluded.attempted_at,last_error=''`,cipher,plan,balance,days,at,at,a.ID,a.Login)
 if err!=nil{return err}
 n,err:=result.RowsAffected();if err!=nil{return err};if n==0{return sql.ErrNoRows}
 return nil
}
