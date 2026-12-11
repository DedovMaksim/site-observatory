package storage

import (
 "database/sql"
 "errors"
 "strings"
 "time"
)

type FirstVDSLink struct {
 ServiceID int64
 RemoteID string
 Found bool
 Remote FirstVDSService
}

var ErrFirstVDSAlreadyLinked=errors.New("FirstVDS service already linked")
var ErrFirstVDSSnapshotStale=errors.New("FirstVDS snapshot unavailable or stale")
var ErrFirstVDSUnmappedLocal=errors.New("map existing local VPS service first")

func(d *DB) FirstVDSLinks(aid int64)([]FirstVDSLink,error){
 rows,e:=d.Query(`SELECT l.service_id,l.remote_id,COALESCE(r.remote_id,''),COALESCE(r.name,''),COALESCE(r.domain,''),COALESCE(r.ip,''),COALESCE(r.plan,''),COALESCE(r.status,''),COALESCE(r.status_message,''),COALESCE(r.cost,''),COALESCE(r.expiration_date,'') FROM hosting_firstvds_links l JOIN hosting_services s ON s.id=l.service_id AND s.account_id=l.account_id LEFT JOIN hosting_firstvds_services r ON r.account_id=l.account_id AND r.remote_id=l.remote_id WHERE l.account_id=? ORDER BY l.service_id`,aid)
 if e!=nil{return nil,e};defer rows.Close()
 out:=[]FirstVDSLink{}
 for rows.Next(){
  var l FirstVDSLink
  if e=rows.Scan(&l.ServiceID,&l.RemoteID,&l.Remote.RemoteID,&l.Remote.Name,&l.Remote.Domain,&l.Remote.IP,&l.Remote.Plan,&l.Remote.Status,&l.Remote.StatusMessage,&l.Remote.Cost,&l.Remote.ExpirationDate);e!=nil{return nil,e}
  l.Found=l.Remote.RemoteID!=""
  out=append(out,l)
 }
 return out,rows.Err()
}
func requireFirstVDSFresh(tx *sql.Tx,aid int64,now time.Time)error{
 var checked,lastError string
 e:=tx.QueryRow("SELECT checked_at,last_error FROM hosting_billing WHERE account_id=? AND EXISTS(SELECT 1 FROM hosting_firstvds_details WHERE account_id=?)",aid,aid).Scan(&checked,&lastError)
 if errors.Is(e,sql.ErrNoRows){return ErrFirstVDSSnapshotStale}
 if e!=nil{return e}
 at,e:=time.Parse(time.RFC3339,checked)
 if e!=nil||lastError!=""||at.After(now)||now.Sub(at)>36*time.Hour{return ErrFirstVDSSnapshotStale}
 return nil
}
func(d *DB) SetFirstVDSLink(aid,sid int64,remoteID string,now time.Time)error{
 tx,e:=d.Begin();if e!=nil{return e};defer tx.Rollback()
 result,e:=tx.Exec(`UPDATE hosting_services SET name=name WHERE id=? AND account_id=? AND kind='vps' AND EXISTS(SELECT 1 FROM hosting_accounts a WHERE a.id=hosting_services.account_id AND a.provider='firstvds')`,sid,aid)
 if e!=nil{return e}
 n,e:=result.RowsAffected();if e!=nil{return e};if n==0{return sql.ErrNoRows}
 if e=requireFirstVDSFresh(tx,aid,now);e!=nil{return e}
 var exists int
 if e=tx.QueryRow("SELECT COUNT(*) FROM hosting_firstvds_services WHERE account_id=? AND remote_id=?",aid,remoteID).Scan(&exists);e!=nil{return e}
 if exists==0{return sql.ErrNoRows}
 if e=tx.QueryRow("SELECT COUNT(*) FROM hosting_firstvds_links WHERE account_id=? AND remote_id=? AND service_id<>?",aid,remoteID,sid).Scan(&exists);e!=nil{return e}
 if exists!=0{return ErrFirstVDSAlreadyLinked}
 if _,e=tx.Exec("INSERT INTO hosting_firstvds_links(service_id,account_id,remote_id) VALUES(?,?,?) ON CONFLICT(service_id) DO UPDATE SET remote_id=excluded.remote_id",sid,aid,remoteID);e!=nil{return e}
 return tx.Commit()
}
func(d *DB) DeleteFirstVDSLink(aid,sid int64)error{
 result,e:=d.Exec("DELETE FROM hosting_firstvds_links WHERE account_id=? AND service_id=?",aid,sid)
 if e!=nil{return e}
 n,e:=result.RowsAffected();if e!=nil{return e};if n==0{return sql.ErrNoRows}
 return nil
}
func(d *DB) ImportFirstVDSService(aid int64,remoteID string,now time.Time)(int64,error){
 tx,e:=d.Begin();if e!=nil{return 0,e};defer tx.Rollback()
 result,e:=tx.Exec("UPDATE hosting_accounts SET name=name WHERE id=? AND provider='firstvds'",aid)
 if e!=nil{return 0,e}
 n,e:=result.RowsAffected();if e!=nil{return 0,e};if n==0{return 0,sql.ErrNoRows}
 if e=requireFirstVDSFresh(tx,aid,now);e!=nil{return 0,e}
 var name,domain,ip string
 e=tx.QueryRow("SELECT name,domain,ip FROM hosting_firstvds_services WHERE account_id=? AND remote_id=?",aid,remoteID).Scan(&name,&domain,&ip)
 if e!=nil{return 0,e}
 var exists int
 if e=tx.QueryRow("SELECT COUNT(*) FROM hosting_firstvds_links WHERE account_id=? AND remote_id=?",aid,remoteID).Scan(&exists);e!=nil{return 0,e}
 if exists!=0{return 0,ErrFirstVDSAlreadyLinked}
 if e=tx.QueryRow("SELECT COUNT(*) FROM hosting_services s WHERE s.account_id=? AND s.kind='vps' AND NOT EXISTS(SELECT 1 FROM hosting_firstvds_links l WHERE l.service_id=s.id)",aid).Scan(&exists);e!=nil{return 0,e}
 if exists!=0{return 0,ErrFirstVDSUnmappedLocal}
 label:="FirstVDS "+remoteID
 for _,candidate:=range []string{name,domain,ip}{if strings.TrimSpace(candidate)!=""{label=strings.TrimSpace(candidate)+" — "+label;break}}
 if len(label)>150{label="FirstVDS "+remoteID}
 result,e=tx.Exec("INSERT INTO hosting_services(account_id,name,kind,manual_expiry) VALUES(?,?,'vps','')",aid,label)
 if e!=nil{return 0,e}
 sid,e:=result.LastInsertId();if e!=nil{return 0,e}
 if _,e=tx.Exec("INSERT INTO hosting_firstvds_links(service_id,account_id,remote_id) VALUES(?,?,?)",sid,aid,remoteID);e!=nil{return 0,e}
 if e=tx.Commit();e!=nil{return 0,e}
 return sid,nil
}
