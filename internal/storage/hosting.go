package storage

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

type HostingAccount struct {
	ID int64
	Provider string
	Name string
	Login string
}

type HostingService struct {
	ID, AccountID int64
	Name, Kind, ManualExpiry string
 HasDate bool
 DaysLeft int
}

type HostingBinding struct {
	Account HostingAccount
	Service HostingService
 Billing HostingBilling
 Timeweb TimewebBilling
 SpaceWeb SpaceWebBilling
 FirstVDSLink FirstVDSLink
 FirstVDSDate HostingService
 RegruLink RegruLink
 RegruCurrency string
 RegruDate HostingService
 APIState string
}

// Credentials will be stored separately when the encrypted API adapter is
// introduced. The account model deliberately contains no secret fields.
func (d *DB) MigrateHosting() error {
	_, err := d.Exec(`CREATE TABLE IF NOT EXISTS hosting_accounts (
		id INTEGER PRIMARY KEY,
		provider TEXT NOT NULL CHECK(length(trim(provider))>0),
		name TEXT NOT NULL CHECK(length(trim(name))>0),
		login TEXT NOT NULL DEFAULT ''
	);
	CREATE TABLE IF NOT EXISTS hosting_services (
		id INTEGER PRIMARY KEY,
		account_id INTEGER NOT NULL REFERENCES hosting_accounts(id) ON DELETE CASCADE,
		name TEXT NOT NULL CHECK(length(trim(name))>0),
		kind TEXT NOT NULL CHECK(kind IN ('shared','vps','dedicated','other')),
		manual_expiry TEXT NOT NULL DEFAULT ''
	);
	CREATE INDEX IF NOT EXISTS idx_hosting_services_account ON hosting_services(account_id);
	CREATE TABLE IF NOT EXISTS monitor_hosting (
		monitor_id INTEGER NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
		service_id INTEGER NOT NULL REFERENCES hosting_services(id) ON DELETE CASCADE,
		PRIMARY KEY(monitor_id,service_id)
	);
	CREATE INDEX IF NOT EXISTS idx_monitor_hosting_service ON monitor_hosting(service_id);
 CREATE TABLE IF NOT EXISTS hosting_alert_state (scope TEXT NOT NULL, entity_id INTEGER NOT NULL, cycle TEXT NOT NULL, level INTEGER NOT NULL, PRIMARY KEY(scope,entity_id));
 CREATE TABLE IF NOT EXISTS hosting_billing (account_id INTEGER PRIMARY KEY REFERENCES hosting_accounts(id) ON DELETE CASCADE, ciphertext TEXT NOT NULL, plan TEXT NOT NULL, balance REAL NOT NULL, days INTEGER NOT NULL, checked_at TEXT NOT NULL, attempted_at TEXT NOT NULL, last_error TEXT NOT NULL DEFAULT '');
	CREATE TABLE IF NOT EXISTS hosting_spaceweb_details (
 account_id INTEGER PRIMARY KEY REFERENCES hosting_billing(account_id) ON DELETE CASCADE,
 bonus_balance REAL,
 account_status TEXT NOT NULL,
 block_date TEXT NOT NULL
 );
 CREATE TABLE IF NOT EXISTS hosting_timeweb_details (
 account_id INTEGER PRIMARY KEY REFERENCES hosting_billing(account_id) ON DELETE CASCADE,
 available_balance REAL NOT NULL,
 monthly_fee REAL NOT NULL,
 plan_expires_date TEXT NOT NULL,
 blocked INTEGER NOT NULL
 );
 CREATE TABLE IF NOT EXISTS hosting_firstvds_details (
 account_id INTEGER PRIMARY KEY REFERENCES hosting_billing(account_id) ON DELETE CASCADE
 );
 CREATE TABLE IF NOT EXISTS hosting_firstvds_services (
 account_id INTEGER NOT NULL REFERENCES hosting_firstvds_details(account_id) ON DELETE CASCADE,
 remote_id TEXT NOT NULL,
 name TEXT NOT NULL,
 domain TEXT NOT NULL,
 ip TEXT NOT NULL,
 plan TEXT NOT NULL,
 status TEXT NOT NULL,
 status_message TEXT NOT NULL,
 cost TEXT NOT NULL,
 expiration_date TEXT NOT NULL DEFAULT '',
 PRIMARY KEY(account_id,remote_id)
 );
 CREATE TABLE IF NOT EXISTS hosting_regru_details (
 account_id INTEGER PRIMARY KEY REFERENCES hosting_billing(account_id) ON DELETE CASCADE,
 currency TEXT NOT NULL
 );
 CREATE TABLE IF NOT EXISTS hosting_regru_services (
 account_id INTEGER NOT NULL REFERENCES hosting_regru_details(account_id) ON DELETE CASCADE,
 remote_id TEXT NOT NULL,
 domain TEXT NOT NULL,
 service_type TEXT NOT NULL,
 subtype TEXT NOT NULL,
 state TEXT NOT NULL,
 expiration_date TEXT NOT NULL DEFAULT '',
 PRIMARY KEY(account_id,remote_id)
 );
 CREATE TABLE IF NOT EXISTS hosting_firstvds_links (
 service_id INTEGER PRIMARY KEY REFERENCES hosting_services(id) ON DELETE CASCADE,
 account_id INTEGER NOT NULL REFERENCES hosting_accounts(id) ON DELETE CASCADE,
 remote_id TEXT NOT NULL,
 UNIQUE(account_id,remote_id)
 );
 CREATE TABLE IF NOT EXISTS hosting_regru_links (
 service_id INTEGER PRIMARY KEY REFERENCES hosting_services(id) ON DELETE CASCADE,
 account_id INTEGER NOT NULL REFERENCES hosting_accounts(id) ON DELETE CASCADE,
 remote_id TEXT NOT NULL,
 UNIQUE(account_id,remote_id)
 );
 `)
	return err
}

func (d *DB) CreateHostingAccount(a HostingAccount) (int64,error) {
	a.Provider = strings.ToLower(strings.TrimSpace(a.Provider))
	a.Name = strings.TrimSpace(a.Name)
	a.Login = strings.TrimSpace(a.Login)
	if a.Provider=="" || a.Name=="" { return 0,errors.New("provider and account name required") }
	r,err:=d.Exec(`INSERT INTO hosting_accounts(provider,name,login) VALUES(?,?,?)`,a.Provider,a.Name,a.Login)
	if err!=nil{return 0,err}
	return r.LastInsertId()
}

func (d *DB) HostingAccounts() ([]HostingAccount,error) {
	rows,err:=d.Query(`SELECT id,provider,name,login FROM hosting_accounts ORDER BY provider,name,id`)
	if err!=nil{return nil,err}
	defer rows.Close()
	out:=[]HostingAccount{}
	for rows.Next(){
		var a HostingAccount
		if err=rows.Scan(&a.ID,&a.Provider,&a.Name,&a.Login);err!=nil{return nil,err}
		out=append(out,a)
	}
	return out,rows.Err()
}

func (d *DB) CreateHostingService(s HostingService) (int64,error) {
	s.Name=strings.TrimSpace(s.Name)
	if s.ManualExpiry!="" {
		if _,err:=time.Parse("2006-01-02",s.ManualExpiry);err!=nil{return 0,errors.New("invalid expiry date")}
	}
	r,err:=d.Exec(`INSERT INTO hosting_services(account_id,name,kind,manual_expiry) VALUES(?,?,?,?)`,s.AccountID,s.Name,s.Kind,s.ManualExpiry)
	if err!=nil{return 0,err}
	return r.LastInsertId()
}

func (d *DB) SetHostingManualExpiry(id int64,date string) error {
	if date!="" {
		if _,err:=time.Parse("2006-01-02",date);err!=nil{return errors.New("invalid expiry date")}
	}
	r,err:=d.Exec(`UPDATE hosting_services SET manual_expiry=? WHERE id=?`,date,id)
	if err!=nil{return err}
	n,err:=r.RowsAffected()
	if err!=nil{return err}
	if n==0{return sql.ErrNoRows}
	return nil
}

func (d *DB) LinkMonitorHosting(monitorID,serviceID int64) error {
	_,err:=d.Exec(`INSERT INTO monitor_hosting(monitor_id,service_id) VALUES(?,?) ON CONFLICT(monitor_id,service_id) DO NOTHING`,monitorID,serviceID)
	return err
}

func (d *DB) UnlinkMonitorHosting(monitorID,serviceID int64) error {
	_,err:=d.Exec(`DELETE FROM monitor_hosting WHERE monitor_id=? AND service_id=?`,monitorID,serviceID)
	return err
}

func (d *DB) HostingForMonitor(id int64) ([]HostingBinding,error) {
	rows,err:=d.Query(`SELECT a.id,a.provider,a.name,a.login,s.id,s.account_id,s.name,s.kind,s.manual_expiry
		FROM monitor_hosting m JOIN hosting_services s ON s.id=m.service_id
		JOIN hosting_accounts a ON a.id=s.account_id WHERE m.monitor_id=? ORDER BY a.name,s.name,s.id`,id)
	if err!=nil{return nil,err}
	defer rows.Close()
	out:=[]HostingBinding{}
	for rows.Next(){
		var b HostingBinding
		if err=rows.Scan(&b.Account.ID,&b.Account.Provider,&b.Account.Name,&b.Account.Login,&b.Service.ID,&b.Service.AccountID,&b.Service.Name,&b.Service.Kind,&b.Service.ManualExpiry);err!=nil{return nil,err}
		b.Service.Calculate(time.Now().UTC())
 out=append(out,b)
	}
	return out,rows.Err()
}

func (d *DB) HostingServices() ([]HostingBinding,error) {
 rows,err:=d.Query(`SELECT a.id,a.provider,a.name,a.login,s.id,s.account_id,s.name,s.kind,s.manual_expiry
 FROM hosting_services s JOIN hosting_accounts a ON a.id=s.account_id ORDER BY a.provider,a.name,a.id,s.name,s.id`)
 if err!=nil{return nil,err}
 defer rows.Close()
 out:=[]HostingBinding{}
 for rows.Next(){
  var b HostingBinding
  if err=rows.Scan(&b.Account.ID,&b.Account.Provider,&b.Account.Name,&b.Account.Login,&b.Service.ID,&b.Service.AccountID,&b.Service.Name,&b.Service.Kind,&b.Service.ManualExpiry);err!=nil{return nil,err}
  b.Service.Calculate(time.Now().UTC())
  out=append(out,b)
 }
 return out,rows.Err()
}

// Create and attach atomically, so a deleted monitor cannot leave an orphan account.
func (d *DB) CreateMonitorHosting(monitorID int64,a HostingAccount,s HostingService) error {
 a.Provider=strings.ToLower(strings.TrimSpace(a.Provider))
 a.Name=strings.TrimSpace(a.Name)
 a.Login=strings.TrimSpace(a.Login)
 s.Name=strings.TrimSpace(s.Name)
 if a.Provider==""||a.Name==""||s.Name==""{return errors.New("required hosting fields")}
 if !ValidHostingDate(s.ManualExpiry){return errors.New("invalid expiry date")}
 tx,err:=d.Begin();if err!=nil{return err}
 defer tx.Rollback()
 r,err:=tx.Exec(`INSERT INTO hosting_accounts(provider,name,login) VALUES(?,?,?)`,a.Provider,a.Name,a.Login)
 if err!=nil{return err}
 aid,err:=r.LastInsertId();if err!=nil{return err}
 r,err=tx.Exec(`INSERT INTO hosting_services(account_id,name,kind,manual_expiry) VALUES(?,?,?,?)`,aid,s.Name,s.Kind,s.ManualExpiry)
 if err!=nil{return err}
 sid,err:=r.LastInsertId();if err!=nil{return err}
 if _,err=tx.Exec(`INSERT INTO monitor_hosting(monitor_id,service_id) VALUES(?,?)`,monitorID,sid);err!=nil{return err}
 return tx.Commit()
}

func ValidHostingDate(date string) bool {
 if date=="" {return true}
 t,err:=time.Parse("2006-01-02",date)
 return err==nil && t.Year()>=1 && t.Format("2006-01-02")==date
}

func (s *HostingService) Calculate(now time.Time) {
 s.HasDate=false
 s.DaysLeft=0
 if s.ManualExpiry=="" || !ValidHostingDate(s.ManualExpiry){return}
 expiry,_:=time.Parse("2006-01-02",s.ManualExpiry)
 today:=time.Date(now.Year(),now.Month(),now.Day(),0,0,0,0,time.UTC)
 s.DaysLeft=int((expiry.Unix()-today.Unix())/86400)
 s.HasDate=true
}

// Restrict modifications to services attached to this monitor in one SQL statement.
func (d *DB) SetMonitorHostingExpiry(monitorID,serviceID int64,date string) error {
 if !ValidHostingDate(date){return errors.New("invalid expiry date")}
 r,err:=d.Exec(`UPDATE hosting_services SET manual_expiry=? WHERE id=? AND EXISTS (SELECT 1 FROM monitor_hosting WHERE monitor_id=? AND service_id=?)`,date,serviceID,monitorID,serviceID)
 if err!=nil{return err}
 n,err:=r.RowsAffected();if err!=nil{return err}
 if n==0{return sql.ErrNoRows}
 return nil
}

// ErrHostingIdentityLocked prevents changing credentials' identity while API is connected.
var ErrHostingIdentityLocked = errors.New("hosting API identity is locked")

func (d *DB) UpdateHostingAccount(a HostingAccount) error {
 a.Provider = strings.ToLower(strings.TrimSpace(a.Provider))
 a.Name = strings.TrimSpace(a.Name)
 a.Login = strings.TrimSpace(a.Login)
 if a.ID <= 0 || a.Provider == "" || a.Name == "" || len(a.Provider)>100 || len(a.Name)>150 || len(a.Login)>150 { return errors.New("invalid hosting account") }
 // The guard is part of the UPDATE, not a separate check before the write.
 result, err := d.Exec(`UPDATE hosting_accounts SET provider=?,name=?,login=? WHERE id=? AND ((provider=? AND login=?) OR (NOT EXISTS (SELECT 1 FROM hosting_billing WHERE account_id=hosting_accounts.id) AND NOT EXISTS (SELECT 1 FROM hosting_regru_links WHERE account_id=hosting_accounts.id) AND NOT EXISTS (SELECT 1 FROM hosting_firstvds_links WHERE account_id=hosting_accounts.id)))`,a.Provider,a.Name,a.Login,a.ID,a.Provider,a.Login)
 if err != nil { return err }
 n, err := result.RowsAffected()
 if err != nil { return err }
 if n != 0 { return nil }
 var exists int
 if err = d.QueryRow("SELECT COUNT(*) FROM hosting_accounts WHERE id=?",a.ID).Scan(&exists); err != nil { return err }
 if exists == 0 { return sql.ErrNoRows }
 return ErrHostingIdentityLocked
}

var ErrHostingAccountLinked = errors.New("hosting account has linked monitors")

// DeleteHostingAccount removes only an unused account and its dependent data.
// The first write is guarded by the same link predicate as the final deletion.
func (d *DB) DeleteHostingAccount(aid int64) error {
 tx, err := d.Begin()
 if err != nil { return err }
 defer tx.Rollback()
 result, err := tx.Exec(`UPDATE hosting_accounts SET name=name WHERE id=? AND NOT EXISTS (SELECT 1 FROM hosting_services s JOIN monitor_hosting m ON m.service_id=s.id WHERE s.account_id=hosting_accounts.id)`,aid)
 if err != nil { return err }
 n, err := result.RowsAffected()
 if err != nil { return err }
 if n==0 {
  var exists int
  if err=tx.QueryRow("SELECT COUNT(*) FROM hosting_accounts WHERE id=?",aid).Scan(&exists);err!=nil{return err}
  if exists==0{return sql.ErrNoRows}
  return ErrHostingAccountLinked
 }
 for _,query := range []string{
  "DELETE FROM hosting_alert_state WHERE scope='manual' AND entity_id IN (SELECT id FROM hosting_services WHERE account_id=?)",
  "DELETE FROM hosting_alert_state WHERE (scope IN ('beget','spaceweb','timeweb') OR scope LIKE 'regru:%' OR scope LIKE 'firstvds:%') AND entity_id=?",
  "DELETE FROM hosting_spaceweb_details WHERE account_id=?",
  "DELETE FROM hosting_billing WHERE account_id=?",
  "DELETE FROM hosting_services WHERE account_id=?",
  "DELETE FROM hosting_accounts WHERE id=?",
 } {
  if _,err=tx.Exec(query,aid);err!=nil{return err}
 }
 return tx.Commit()
}

func (d *DB) UpdateHostingService(s HostingService) error {
 s.Name=strings.TrimSpace(s.Name)
 if s.ID<=0 || s.AccountID<=0 || s.Name=="" || len(s.Name)>150 || !ValidHostingDate(s.ManualExpiry) {return errors.New("invalid hosting service")}
 switch s.Kind {case "shared","vps","dedicated","other":default:return errors.New("invalid hosting kind")}
 result,err:=d.Exec(`UPDATE hosting_services SET name=?,kind=?,manual_expiry=? WHERE id=? AND account_id=? AND (?='shared' OR NOT EXISTS (SELECT 1 FROM hosting_regru_links WHERE service_id=hosting_services.id)) AND (?='vps' OR NOT EXISTS (SELECT 1 FROM hosting_firstvds_links WHERE service_id=hosting_services.id))`,s.Name,s.Kind,s.ManualExpiry,s.ID,s.AccountID,s.Kind,s.Kind)
 if err!=nil{return err}
 n,err:=result.RowsAffected();if err!=nil{return err};if n==0{return sql.ErrNoRows}
 return nil
}

// ChangeHostingServiceMonitor restricts the mutation to a service of the
// specified account. No monitor or monitoring history is deleted.
func (d *DB) ChangeHostingServiceMonitor(aid,sid,mid int64,link bool) error {
 tx,err:=d.Begin();if err!=nil{return err}
 defer tx.Rollback()
 // Acquire the write lock and verify ownership before changing the binding.
 result,err:=tx.Exec("UPDATE hosting_services SET name=name WHERE id=? AND account_id=?",sid,aid)
 if err!=nil{return err}
 n,err:=result.RowsAffected();if err!=nil{return err};if n==0{return sql.ErrNoRows}
 var exists int
 if err=tx.QueryRow("SELECT COUNT(*) FROM monitors WHERE id=?",mid).Scan(&exists);err!=nil{return err}
 if exists==0{return sql.ErrNoRows}
 if link {
  _,err=tx.Exec("INSERT INTO monitor_hosting(monitor_id,service_id) VALUES(?,?) ON CONFLICT(monitor_id,service_id) DO NOTHING",mid,sid)
 }else{
  _,err=tx.Exec("DELETE FROM monitor_hosting WHERE monitor_id=? AND service_id=?",mid,sid)
 }
 if err!=nil{return err}
 return tx.Commit()
}

var ErrHostingServiceLinked = errors.New("hosting service has linked monitors")

// DeleteHostingService removes an unused service and its manual alert state.
// Account-level billing and other services are intentionally preserved.
func (d *DB) DeleteHostingService(aid,sid int64) error {
 tx,err:=d.Begin();if err!=nil{return err}
 defer tx.Rollback()
 result,err:=tx.Exec(`DELETE FROM hosting_services WHERE id=? AND account_id=? AND NOT EXISTS (SELECT 1 FROM monitor_hosting WHERE service_id=hosting_services.id)`,sid,aid)
 if err!=nil{return err}
 n,err:=result.RowsAffected();if err!=nil{return err}
 if n==0 {
  var exists int
  if err=tx.QueryRow("SELECT COUNT(*) FROM hosting_services WHERE id=? AND account_id=?",sid,aid).Scan(&exists);err!=nil{return err}
  if exists==0{return sql.ErrNoRows}
  return ErrHostingServiceLinked
 }
 if _,err=tx.Exec("DELETE FROM hosting_alert_state WHERE scope='manual' AND entity_id=?",sid);err!=nil{return err}
 return tx.Commit()
}
