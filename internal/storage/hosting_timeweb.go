package storage

import (
 "database/sql"
 "errors"
 "math"
 "time"
)

type TimewebBilling struct {
 HostingBilling
 AvailableBalance, MonthlyFee float64
 PlanExpiresDate string
 Blocked bool
}

func validTimewebBilling(b TimewebBilling)bool{
 for _,v:=range []float64{b.Balance,b.AvailableBalance,b.MonthlyFee}{
  if math.IsNaN(v)||math.IsInf(v,0){return false}
 }
 return b.MonthlyFee>=0&&b.Days>=-365000&&b.Days<=365000&&ValidHostingDate(b.PlanExpiresDate)
}
func(d *DB) TimewebBilling(id int64)(TimewebBilling,error){
 var b TimewebBilling
 e:=d.QueryRow(`SELECT b.plan,b.balance,b.days,b.checked_at,b.last_error,x.available_balance,x.monthly_fee,x.plan_expires_date,x.blocked FROM hosting_billing b JOIN hosting_timeweb_details x ON x.account_id=b.account_id JOIN hosting_accounts a ON a.id=b.account_id WHERE a.id=? AND a.provider='timeweb'`,id).Scan(&b.Plan,&b.Balance,&b.Days,&b.CheckedAt,&b.LastError,&b.AvailableBalance,&b.MonthlyFee,&b.PlanExpiresDate,&b.Blocked)
 b.Connected=e==nil
 return b,e
}
func(d *DB) ConnectVerifiedTimeweb(a HostingAccount,cipher string,b TimewebBilling,now time.Time)error{
 if cipher==""||a.Provider!="timeweb"||a.Login==""||!validTimewebBilling(b){return errors.New("invalid Timeweb billing data")}
 tx,e:=d.Begin();if e!=nil{return e};defer tx.Rollback()
 at:=now.UTC().Format(time.RFC3339)
 result,e:=tx.Exec(`INSERT INTO hosting_billing(account_id,ciphertext,plan,balance,days,checked_at,attempted_at)
 SELECT id,?,?,?,?,?,? FROM hosting_accounts WHERE id=? AND provider='timeweb' AND login=?
 ON CONFLICT(account_id) DO UPDATE SET ciphertext=excluded.ciphertext,plan=excluded.plan,balance=excluded.balance,days=excluded.days,checked_at=excluded.checked_at,attempted_at=excluded.attempted_at,last_error=''`,cipher,b.Plan,b.Balance,b.Days,at,at,a.ID,a.Login)
 if e!=nil{return e};n,e:=result.RowsAffected();if e!=nil{return e};if n==0{return sql.ErrNoRows}
 if e=writeTimewebDetails(tx,a.ID,b);e!=nil{return e}
 return tx.Commit()
}
func writeTimewebDetails(tx *sql.Tx,id int64,b TimewebBilling)error{
 _,e:=tx.Exec(`INSERT INTO hosting_timeweb_details(account_id,available_balance,monthly_fee,plan_expires_date,blocked) VALUES(?,?,?,?,?)
 ON CONFLICT(account_id) DO UPDATE SET available_balance=excluded.available_balance,monthly_fee=excluded.monthly_fee,plan_expires_date=excluded.plan_expires_date,blocked=excluded.blocked`,id,b.AvailableBalance,b.MonthlyFee,b.PlanExpiresDate,b.Blocked)
 return e
}
func(d *DB) TimewebCredential(id int64)(HostingCredential,error){
 var c HostingCredential
 e:=d.QueryRow(`SELECT a.id,a.login,b.ciphertext FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id JOIN hosting_timeweb_details x ON x.account_id=b.account_id WHERE a.id=? AND a.provider='timeweb'`,id).Scan(&c.AccountID,&c.Login,&c.Ciphertext)
 return c,e
}
func(d *DB) DueTimewebAccounts(now time.Time)([]int64,error){
 rows,e:=d.Query(`SELECT b.account_id FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id JOIN hosting_timeweb_details x ON x.account_id=b.account_id WHERE a.provider='timeweb' AND b.attempted_at<=? ORDER BY b.attempted_at,b.account_id LIMIT 100`,now.UTC().Add(-24*time.Hour).Format(time.RFC3339))
 if e!=nil{return nil,e};defer rows.Close()
 ids:=[]int64{};for rows.Next(){var id int64;if e=rows.Scan(&id);e!=nil{return nil,e};ids=append(ids,id)}
 return ids,rows.Err()
}
func(d *DB) SaveTimewebRefresh(c HostingCredential,b TimewebBilling,now time.Time,failed bool)error{
 if c.Ciphertext==""||(!failed&&!validTimewebBilling(b)){return errors.New("invalid Timeweb refresh")}
 tx,e:=d.Begin();if e!=nil{return e};defer tx.Rollback()
 at:=now.UTC().Format(time.RFC3339)
 var result sql.Result
 if failed{
 result,e=tx.Exec(`UPDATE hosting_billing SET attempted_at=?,last_error='Ошибка синхронизации Timeweb' WHERE account_id=? AND ciphertext=? AND EXISTS(SELECT 1 FROM hosting_accounts a WHERE a.id=hosting_billing.account_id AND a.provider='timeweb' AND a.login=?)`,at,c.AccountID,c.Ciphertext,c.Login)
 }else{
 result,e=tx.Exec(`UPDATE hosting_billing SET plan=?,balance=?,days=?,checked_at=?,attempted_at=?,last_error='' WHERE account_id=? AND ciphertext=? AND EXISTS(SELECT 1 FROM hosting_accounts a WHERE a.id=hosting_billing.account_id AND a.provider='timeweb' AND a.login=?)`,b.Plan,b.Balance,b.Days,at,at,c.AccountID,c.Ciphertext,c.Login)
 }
 if e!=nil{return e};n,e:=result.RowsAffected();if e!=nil{return e};if n==0{return sql.ErrNoRows}
 if !failed{if e=writeTimewebDetails(tx,c.AccountID,b);e!=nil{return e}}
 return tx.Commit()
}
