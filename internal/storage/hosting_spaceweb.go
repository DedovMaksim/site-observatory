package storage

import (
 "database/sql"
 "errors"
 "math"
 "strings"
 "time"
)

// SpaceWeb uses the existing encrypted credential row and a provider-specific
// extension. A missing bonus balance is distinct from a zero balance.
type SpaceWebBilling struct {
 HostingBilling
 BonusBalance *float64
 Status, BlockDate string
}

func (d *DB) SpaceWebAccountForMonitor(mid,aid int64)(HostingAccount,error){
 var a HostingAccount
 e:=d.QueryRow(`SELECT a.id,a.provider,a.name,a.login FROM hosting_accounts a WHERE a.id=? AND a.provider='spaceweb' AND EXISTS(SELECT 1 FROM hosting_services s JOIN monitor_hosting m ON m.service_id=s.id WHERE s.account_id=a.id AND s.kind='shared' AND m.monitor_id=?)`,aid,mid).Scan(&a.ID,&a.Provider,&a.Name,&a.Login)
 return a,e
}

func (d *DB) SpaceWebBilling(id int64)(SpaceWebBilling,error){
 var b SpaceWebBilling
 e:=d.QueryRow(`SELECT b.plan,b.balance,b.days,b.checked_at,b.last_error,x.bonus_balance,x.account_status,x.block_date FROM hosting_billing b JOIN hosting_spaceweb_details x ON x.account_id=b.account_id JOIN hosting_accounts a ON a.id=b.account_id WHERE a.id=? AND a.provider='spaceweb'`,id).Scan(&b.Plan,&b.Balance,&b.Days,&b.CheckedAt,&b.LastError,&b.BonusBalance,&b.Status,&b.BlockDate)
 b.Connected=e==nil
 return b,e
}

func validSpaceWebBilling(b SpaceWebBilling)bool{
 finite:=func(v float64)bool{return !math.IsNaN(v)&&!math.IsInf(v,0)}
 return finite(b.Balance)&&(b.BonusBalance==nil||finite(*b.BonusBalance))&&b.Days>=-365000&&b.Days<=365000&&((b.BlockDate==""&&b.Days==0)||(b.BlockDate!=""&&ValidHostingDate(b.BlockDate)))&&strings.TrimSpace(b.Status)!=""
}

// Store only ciphertext produced by the hosting vault; the caller must first
// verify the token against the provider. Both rows are committed atomically.
func (d *DB) ConnectSpaceWebBilling(id int64,cipher string,b SpaceWebBilling,now time.Time)error{
 return d.connectSpaceWebBilling(id,nil,cipher,b,now)
}

func (d *DB) ConnectVerifiedSpaceWeb(a HostingAccount,cipher string,b SpaceWebBilling,now time.Time)error{
 return d.connectSpaceWebBilling(a.ID,&a.Login,cipher,b,now)
}

func (d *DB) connectSpaceWebBilling(id int64,expectedLogin *string,cipher string,b SpaceWebBilling,now time.Time)error{
 if cipher==""||!validSpaceWebBilling(b){return errors.New("invalid SpaceWeb billing data")}
 tx,e:=d.Begin();if e!=nil{return e};defer tx.Rollback()
 var provider,login string
 if e=tx.QueryRow("SELECT provider,login FROM hosting_accounts WHERE id=?",id).Scan(&provider,&login);e!=nil{return e}
 if provider!="spaceweb"{return errors.New("not a SpaceWeb account")}
 if expectedLogin!=nil&&login!=*expectedLogin{return sql.ErrNoRows}
 at:=now.UTC().Format(time.RFC3339)
 _,e=tx.Exec(`INSERT INTO hosting_billing(account_id,ciphertext,plan,balance,days,checked_at,attempted_at) VALUES(?,?,'',?,?,?,?) ON CONFLICT(account_id) DO UPDATE SET ciphertext=excluded.ciphertext,plan='',balance=excluded.balance,days=excluded.days,checked_at=excluded.checked_at,attempted_at=excluded.attempted_at,last_error=''`,id,cipher,b.Balance,b.Days,at,at)
 if e!=nil{return e}
 if e=writeSpaceWebDetails(tx,id,b);e!=nil{return e}
 return tx.Commit()
}
func writeSpaceWebDetails(tx *sql.Tx,id int64,b SpaceWebBilling)error{
 _,e:=tx.Exec(`INSERT INTO hosting_spaceweb_details(account_id,bonus_balance,account_status,block_date) VALUES(?,?,?,?) ON CONFLICT(account_id) DO UPDATE SET bonus_balance=excluded.bonus_balance,account_status=excluded.account_status,block_date=excluded.block_date`,id,b.BonusBalance,b.Status,b.BlockDate)
 return e
}
func (d *DB) SpaceWebCredential(id int64)(HostingCredential,error){
 var c HostingCredential
 e:=d.QueryRow(`SELECT a.id,a.login,b.ciphertext FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id JOIN hosting_spaceweb_details x ON x.account_id=b.account_id WHERE a.id=? AND a.provider='spaceweb'`,id).Scan(&c.AccountID,&c.Login,&c.Ciphertext)
 return c,e
}
func (d *DB) DueSpaceWebAccounts(now time.Time)([]int64,error){
 rows,e:=d.Query(`SELECT b.account_id FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id JOIN hosting_spaceweb_details x ON x.account_id=b.account_id WHERE a.provider='spaceweb' AND b.attempted_at<=? ORDER BY b.attempted_at,b.account_id LIMIT 100`,now.UTC().Add(-24*time.Hour).Format(time.RFC3339))
 if e!=nil{return nil,e};defer rows.Close()
 ids:=[]int64{}
 for rows.Next(){var id int64;if e=rows.Scan(&id);e!=nil{return nil,e};ids=append(ids,id)}
 return ids,rows.Err()
}
func (d *DB) SaveSpaceWebRefresh(c HostingCredential,b SpaceWebBilling,now time.Time,failed bool)error{
 if c.Ciphertext==""||(!failed&&!validSpaceWebBilling(b)){return errors.New("invalid SpaceWeb refresh")}
 tx,e:=d.Begin();if e!=nil{return e};defer tx.Rollback()
 at:=now.UTC().Format(time.RFC3339)
 var result sql.Result
 if failed{
 result,e=tx.Exec(`UPDATE hosting_billing SET attempted_at=?,last_error='Ошибка синхронизации SpaceWeb' WHERE account_id=? AND ciphertext=? AND EXISTS(SELECT 1 FROM hosting_accounts a WHERE a.id=hosting_billing.account_id AND a.provider='spaceweb')`,at,c.AccountID,c.Ciphertext)
 }else{
 result,e=tx.Exec(`UPDATE hosting_billing SET balance=?,days=?,checked_at=?,attempted_at=?,last_error='' WHERE account_id=? AND ciphertext=? AND EXISTS(SELECT 1 FROM hosting_accounts a WHERE a.id=hosting_billing.account_id AND a.provider='spaceweb')`,b.Balance,b.Days,at,at,c.AccountID,c.Ciphertext)
 }
 if e!=nil{return e}
 n,e:=result.RowsAffected();if e!=nil{return e};if n==0{return sql.ErrNoRows}
 if !failed{if e=writeSpaceWebDetails(tx,c.AccountID,b);e!=nil{return e}}
 return tx.Commit()
}
