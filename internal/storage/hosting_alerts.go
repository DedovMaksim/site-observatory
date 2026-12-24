package storage

import (
 "context"
 "database/sql"
 "fmt"
 "time"
 "sort"
)

type hostingExpiry struct {
 Scope string
 ID int64
 Name, Date, Error string
 Balance float64
 Status string
 Days int
 Count int
 Known bool
 RemoteID string
}

func hostingExpiries(ctx context.Context,tx *sql.Tx,now time.Time)([]hostingExpiry,error){
 out:=[]hostingExpiry{}
 rows,e:=tx.QueryContext(ctx,`SELECT s.id,a.provider,a.name,s.name,s.manual_expiry,COUNT(m.monitor_id)
 FROM hosting_services s JOIN hosting_accounts a ON a.id=s.account_id LEFT JOIN monitor_hosting m ON m.service_id=s.id
 GROUP BY s.id ORDER BY s.id`)
 if e!=nil{return nil,e}
 for rows.Next(){
  var x hostingExpiry;var provider,account,service string
  if e=rows.Scan(&x.ID,&provider,&account,&service,&x.Date,&x.Count);e!=nil{rows.Close();return nil,e}
  x.Scope="manual";x.Name=fmt.Sprintf("%s — %s / %s (#%d)",provider,account,service,x.ID)
  s:=HostingService{ManualExpiry:x.Date};s.Calculate(now);x.Known=s.HasDate;x.Days=s.DaysLeft
  out=append(out,x)
 }
 e=rows.Err();rows.Close();if e!=nil{return nil,e}
 rows,e=tx.QueryContext(ctx,`SELECT a.id,a.name,b.days,b.checked_at,b.last_error,COUNT(DISTINCT m.monitor_id)
 FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id LEFT JOIN hosting_services s ON s.account_id=a.id AND s.kind='shared'
 LEFT JOIN monitor_hosting m ON m.service_id=s.id WHERE a.provider='beget' GROUP BY a.id ORDER BY a.id`)
 if e!=nil{return nil,e}
 for rows.Next(){
  var x hostingExpiry;var name,checked string
  if e=rows.Scan(&x.ID,&name,&x.Days,&checked,&x.Error,&x.Count);e!=nil{rows.Close();return nil,e}
  x.Scope="beget";x.Name=fmt.Sprintf("Beget — %s (#%d)",name,x.ID)
  stamp,err:=time.Parse(time.RFC3339,checked)
  if err!=nil||stamp.After(now)||now.Sub(stamp)>36*time.Hour||x.Error!=""{
   if x.Error==""{x.Error="Данные API устарели"}
  }else{x.Known=true}
  out=append(out,x)
 }
 e=rows.Err();rows.Close();if e!=nil{return nil,e}
 rows,e=tx.QueryContext(ctx,`SELECT a.id,a.name,b.balance,b.days,b.checked_at,b.last_error,x.block_date,x.account_status,COUNT(DISTINCT m.monitor_id)
 FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id JOIN hosting_spaceweb_details x ON x.account_id=b.account_id
 LEFT JOIN hosting_services s ON s.account_id=a.id AND s.kind='shared' LEFT JOIN monitor_hosting m ON m.service_id=s.id
 WHERE a.provider='spaceweb' GROUP BY a.id ORDER BY a.id`)
 if e!=nil{return nil,e}
 for rows.Next(){
  var x hostingExpiry;var name,checked string
  if e=rows.Scan(&x.ID,&name,&x.Balance,&x.Days,&checked,&x.Error,&x.Date,&x.Status,&x.Count);e!=nil{rows.Close();return nil,e}
  x.Scope="spaceweb";x.Name=fmt.Sprintf("SpaceWeb — %s (#%d)",name,x.ID)
  stamp,err:=time.Parse(time.RFC3339,checked)
  if err!=nil||stamp.After(now)||now.Sub(stamp)>36*time.Hour||x.Error!=""{
   if x.Error==""{x.Error="Данные API устарели"}
  }else if x.Date!=""{if !ValidHostingDate(x.Date){x.Error="Некорректная дата блокировки API"}else{x.Known=true}}
  out=append(out,x)
 }
 e=rows.Err();rows.Close();if e!=nil{return nil,e}
 tw,e:=timewebExpiries(ctx,tx,now);if e!=nil{return nil,e}
 out=append(out,tw...)
 regru,e:=regruExpiries(ctx,tx,now);if e!=nil{return nil,e}
 out=append(out,regru...)
 first,e:=firstvdsExpiries(ctx,tx,now);if e!=nil{return nil,e}
 return append(out,first...),nil
}

func hostingThreshold(days int)int{
 switch{case days<=0:return 0;case days<=1:return 1;case days<=7:return 7;case days<=14:return 14;case days<=30:return 30;default:return 31}
}

func hostingReportLines(ctx context.Context,tx *sql.Tx,now time.Time)([]string,error){
 values,e:=hostingExpiries(ctx,tx,now);if e!=nil{return nil,e}
 sort.SliceStable(values,func(i,j int)bool{return values[i].Days<values[j].Days})
 lines:=[]string{"","🏠 Хостинг: сроки оплаты и прогноз блокировки"}
 var accounts,services,sites int
 e=tx.QueryRowContext(ctx,`SELECT (SELECT COUNT(*) FROM hosting_accounts),(SELECT COUNT(*) FROM hosting_services),(SELECT COUNT(DISTINCT monitor_id) FROM monitor_hosting)`).Scan(&accounts,&services,&sites)
 if e!=nil{return nil,e}
 type counts struct{ safe,warning,soon,critical,unknown int }
 var manual,api,spaceweb,regru,timeweb,firstvds counts
 var regruAccounts,firstvdsAccounts int
 if e=tx.QueryRowContext(ctx,`SELECT COUNT(*) FROM hosting_firstvds_details x JOIN hosting_accounts a ON a.id=x.account_id WHERE a.provider='firstvds'`).Scan(&firstvdsAccounts);e!=nil{return nil,e}
 if e=tx.QueryRowContext(ctx,`SELECT COUNT(*) FROM hosting_regru_details x JOIN hosting_accounts a ON a.id=x.account_id WHERE a.provider='reg.ru'`).Scan(&regruAccounts);e!=nil{return nil,e}
 apiAccounts,spacewebAccounts,timewebAccounts:=0,0,0
 for _,v:=range values{
  c:=&manual
  if v.Scope=="beget"{c=&api;apiAccounts++}else if v.Scope=="spaceweb"{c=&spaceweb;spacewebAccounts++}else if v.Scope=="timeweb"{c=&timeweb;timewebAccounts++}else if v.Scope=="regru"{c=&regru}else if v.Scope=="firstvds"{c=&firstvds}else if v.Scope=="regru-account"||v.Scope=="firstvds-account"{continue}
  switch{case !v.Known:c.unknown++;case v.Days>30:c.safe++;case v.Days>7:c.warning++;case v.Days>1:c.soon++;default:c.critical++}
 }
 lines=append(lines,fmt.Sprintf("Аккаунтов: %d · услуг: %d · сайтов: %d",accounts,services,sites),
 fmt.Sprintf("Аккаунтов с API Beget: %d",apiAccounts),
 fmt.Sprintf("Аккаунтов с API SpaceWeb: %d",spacewebAccounts),
 fmt.Sprintf("Аккаунтов с API REG.RU: %d",regruAccounts),
 fmt.Sprintf("Аккаунтов с API Timeweb: %d",timewebAccounts),
 fmt.Sprintf("Аккаунтов с API FirstVDS: %d",firstvdsAccounts),
 fmt.Sprintf("Ручные даты: указано %d из %d услуг",services-manual.unknown,services))
 summary:=func(name string,c counts)string{return fmt.Sprintf("%s: 🟢 >30: %d · 🟡 8–30: %d · 🟠 2–7: %d · 🔴 ≤1: %d · ⚪ нет данных: %d",name,c.safe,c.warning,c.soon,c.critical,c.unknown)}
 lines=append(lines,summary("Ручные сроки (услуги)",manual),summary("Прогноз Beget (аккаунты)",api),summary("Прогноз SpaceWeb (аккаунты)",spaceweb),summary("Сроки REG.RU (услуги API)",regru),summary("Остаток Timeweb (аккаунты)",timeweb),summary("Сроки FirstVDS (серверы API)",firstvds),"","Ближайшие сроки и проблемы:")

 n:=0
 for _,v:=range values{
  if v.Error!=""{lines=append(lines,fmt.Sprintf("⚠️ %s — %s",v.Name,v.Error));n++;continue}
  if !v.Known{
   if v.Scope=="spaceweb"{lines=append(lines,fmt.Sprintf("• %s — срок API неизвестен; баланс %.2f ₽; используйте ручную дату",v.Name,v.Balance));n++;continue}
   if v.Scope=="manual"||((v.Scope=="regru"||v.Scope=="firstvds")&&v.Date==""){lines=append(lines,fmt.Sprintf("• %s — дата оплаты не указана",v.Name));n++}
   continue
  }
  if v.Days>30&&v.Scope!="spaceweb"{continue}
  label:=expiryLabel(v.Days)
  if v.Scope=="beget"{label=fmt.Sprintf("прогноз Beget: %d дн. до блокировки (на момент проверки)",v.Days)}else if v.Scope=="spaceweb"{label=spaceWebExpiryLabel(v)}else if v.Scope=="timeweb"{label=timewebExpiryLabel(v)}else if v.Scope=="timeweb"{label=timewebExpiryLabel(v)}else{label+=" ("+notificationDate(v.Date)+")"}
  icon:=expiryIcon(v.Days);if v.Days>30{icon="🟢"}
  lines=append(lines,fmt.Sprintf("%s %s — %s; сайтов: %d",icon,v.Name,label,v.Count));n++
 }
 if n==0{lines=append(lines,"Нет услуг с близким сроком оплаты или проблемами синхронизации.")}
 return lines,nil
}

// Alert state and durable outbox are committed together. Manual dates define
// cycles; API forecasts reset only when a fresh reading returns above 30 days.
// A fluctuating balance near a threshold does not generate repeated alerts.
func(d *DB) QueueHostingAlerts(ctx context.Context,now time.Time,relay bool)error{
 tx,e:=d.BeginTx(ctx,nil);if e!=nil{return e};defer tx.Rollback()
 ready,e:=notificationReady(ctx,tx,NotificationHosting,!relay)
 if e!=nil{return e}
 if !ready{return nil}
 values,e:=hostingExpiries(ctx,tx,now);if e!=nil{return e}
 for _,v:=range values{
  if !v.Known{continue}
  level:=hostingThreshold(v.Days)
  cycle:=v.Date
  if v.Scope=="beget"||v.Scope=="spaceweb"||v.Scope=="timeweb"{cycle="api"}
  scope:=v.Scope
  if v.Scope=="regru"||v.Scope=="firstvds"{scope=v.Scope+":"+v.RemoteID}
  if v.Scope=="timeweb"&&v.Status=="blocked"{cycle="blocked"}
  var prevCycle string;var previous int
  e=tx.QueryRowContext(ctx,`SELECT cycle,level FROM hosting_alert_state WHERE scope=? AND entity_id=?`,scope,v.ID).Scan(&prevCycle,&previous)
  if e==sql.ErrNoRows{previous=31}else if e!=nil{return e}
  if prevCycle!=cycle{previous=31}
  if level==31{
   if _,e=tx.ExecContext(ctx,`DELETE FROM hosting_alert_state WHERE scope=? AND entity_id=?`,scope,v.ID);e!=nil{return e}
   continue
  }
  if level>=previous{continue}
  label:=expiryLabel(v.Days)
  if v.Scope=="beget"{label=fmt.Sprintf("Прогноз Beget: %d дн. до блокировки (по последней проверке)",v.Days)}else if v.Scope=="spaceweb"{label=spaceWebExpiryLabel(v)}else{label="Оплачен до: "+notificationDate(v.Date)+"; "+label}
  msg:=fmt.Sprintf("%s Site Observatory — хостинг\n%s\n%s\nСвязанных сайтов: %d",expiryIcon(v.Days),v.Name,label,v.Count)
  for _,part:=range splitDailyReport([]string{msg}){
   if e=enqueueNotificationAlert(ctx,tx,NotificationHosting,part,now.UTC().Format(time.RFC3339),!relay);e!=nil{return e}
  }
  if _,e=tx.ExecContext(ctx,`INSERT INTO hosting_alert_state(scope,entity_id,cycle,level) VALUES(?,?,?,?) ON CONFLICT(scope,entity_id) DO UPDATE SET cycle=excluded.cycle,level=excluded.level`,scope,v.ID,cycle,level);e!=nil{return e}
 }
 return tx.Commit()
}

func spaceWebExpiryLabel(v hostingExpiry)string{
 status:=v.Status;if status=="test"{status="тестовый"}else if status==""{status="не сообщён API"}
 return fmt.Sprintf("прогноз блокировки SpaceWeb: %s; %d дн. (на момент проверки); баланс %.2f ₽; статус: %s",notificationDate(v.Date),v.Days,v.Balance,status)
}

 // An API service is identified by account ID and remote ID, independently
 // of local mappings. Unmapped remote services are monitored as well.
func regruExpiries(ctx context.Context,tx *sql.Tx,now time.Time)([]hostingExpiry,error){
 rows,e:=tx.QueryContext(ctx,`SELECT a.id,a.name,r.remote_id,r.domain,r.subtype,r.expiration_date,b.checked_at,b.last_error,COUNT(DISTINCT m.monitor_id)
 FROM hosting_regru_services r JOIN hosting_accounts a ON a.id=r.account_id JOIN hosting_billing b ON b.account_id=a.id
 LEFT JOIN hosting_regru_links l ON l.account_id=a.id AND l.remote_id=r.remote_id
 LEFT JOIN monitor_hosting m ON m.service_id=l.service_id
 WHERE a.provider='reg.ru' GROUP BY a.id,r.remote_id ORDER BY a.id,r.remote_id`)
 if e!=nil{return nil,e}
 out:=[]hostingExpiry{}
 for rows.Next(){
  var x hostingExpiry;var account,domain,subtype,checked,lastError string
  if e=rows.Scan(&x.ID,&account,&x.RemoteID,&domain,&subtype,&x.Date,&checked,&lastError,&x.Count);e!=nil{rows.Close();return nil,e}
  x.Scope="regru"
  x.Name=fmt.Sprintf("REG.RU — %s / ID %s %s %s",account,x.RemoteID,domain,subtype)
  if regruFresh(checked,lastError,now){s:=HostingService{ManualExpiry:x.Date};s.Calculate(now);x.Known=s.HasDate;x.Days=s.DaysLeft}
  out=append(out,x)
 }
 e=rows.Err();rows.Close();if e!=nil{return nil,e}
 // Report synchronization problems once per account, including empty accounts.
 rows,e=tx.QueryContext(ctx,`SELECT a.id,a.name,b.checked_at,b.last_error FROM hosting_regru_details x JOIN hosting_accounts a ON a.id=x.account_id JOIN hosting_billing b ON b.account_id=a.id WHERE a.provider='reg.ru' ORDER BY a.id`)
 if e!=nil{return nil,e};defer rows.Close()
 for rows.Next(){
  var x hostingExpiry;var name,checked string
  if e=rows.Scan(&x.ID,&name,&checked,&x.Error);e!=nil{return nil,e}
  if regruFresh(checked,x.Error,now){continue}
  if x.Error==""{x.Error="Данные API устарели"}
  x.Scope="regru-account";x.Name=fmt.Sprintf("REG.RU — %s (#%d)",name,x.ID)
  out=append(out,x)
 }
 return out,rows.Err()
}
func regruFresh(checked,lastError string,now time.Time)bool{
 stamp,e:=time.Parse(time.RFC3339,checked)
 return e==nil&&lastError==""&&!stamp.After(now)&&now.Sub(stamp)<=36*time.Hour
}

func timewebExpiries(ctx context.Context,tx *sql.Tx,now time.Time)([]hostingExpiry,error){
 rows,e:=tx.QueryContext(ctx,`SELECT a.id,a.name,b.balance,b.days,b.checked_at,b.last_error,x.plan_expires_date,x.blocked,COUNT(DISTINCT m.monitor_id)
 FROM hosting_billing b JOIN hosting_accounts a ON a.id=b.account_id JOIN hosting_timeweb_details x ON x.account_id=b.account_id
 LEFT JOIN hosting_services s ON s.account_id=a.id AND s.kind='shared' LEFT JOIN monitor_hosting m ON m.service_id=s.id
 WHERE a.provider='timeweb' GROUP BY a.id ORDER BY a.id`)
 if e!=nil{return nil,e};defer rows.Close()
 out:=[]hostingExpiry{}
 for rows.Next(){
  var x hostingExpiry;var name,checked string;var blocked bool
  if e=rows.Scan(&x.ID,&name,&x.Balance,&x.Days,&checked,&x.Error,&x.Date,&blocked,&x.Count);e!=nil{return nil,e}
  x.Scope="timeweb";x.Name=fmt.Sprintf("Timeweb — %s (#%d)",name,x.ID)
  if !regruFresh(checked,x.Error,now){
   if x.Error==""{x.Error="Данные API устарели"}
  }else{
   x.Known=true
   if blocked{x.Status="blocked";x.Days=min(x.Days,0)}
  }
  out=append(out,x)
 }
 return out,rows.Err()
}
func timewebExpiryLabel(v hostingExpiry)string{
 if v.Status=="blocked"{return fmt.Sprintf("Аккаунт Timeweb заблокирован; баланс %.2f ₽",v.Balance)}
 return fmt.Sprintf("Остаток оплаты Timeweb: %d дн. (на момент проверки); баланс %.2f ₽",v.Days,v.Balance)
}


// Monitor all remote VPS services, including those with no local mappings.
// Unknown or stale dates never generate expiry alerts.
func firstvdsExpiries(ctx context.Context,tx *sql.Tx,now time.Time)([]hostingExpiry,error){
 rows,e:=tx.QueryContext(ctx,`SELECT a.id,a.name,r.remote_id,r.name,r.ip,r.expiration_date,b.checked_at,b.last_error,COUNT(DISTINCT m.monitor_id)
 FROM hosting_firstvds_services r JOIN hosting_accounts a ON a.id=r.account_id JOIN hosting_billing b ON b.account_id=a.id
 LEFT JOIN hosting_firstvds_links l ON l.account_id=a.id AND l.remote_id=r.remote_id
 LEFT JOIN monitor_hosting m ON m.service_id=l.service_id
 WHERE a.provider='firstvds' GROUP BY a.id,r.remote_id ORDER BY a.id,r.remote_id`)
 if e!=nil{return nil,e}
 out:=[]hostingExpiry{}
 for rows.Next(){
  var x hostingExpiry;var account,name,ip,checked,lastError string
  if e=rows.Scan(&x.ID,&account,&x.RemoteID,&name,&ip,&x.Date,&checked,&lastError,&x.Count);e!=nil{rows.Close();return nil,e}
  x.Scope="firstvds"
  x.Name=fmt.Sprintf("FirstVDS — %s / ID %s %s %s",account,x.RemoteID,name,ip)
  if regruFresh(checked,lastError,now){s:=HostingService{ManualExpiry:x.Date};s.Calculate(now);x.Known=s.HasDate;x.Days=s.DaysLeft}
  out=append(out,x)
 }
 e=rows.Err();rows.Close();if e!=nil{return nil,e}
 rows,e=tx.QueryContext(ctx,`SELECT a.id,a.name,b.checked_at,b.last_error FROM hosting_firstvds_details x JOIN hosting_accounts a ON a.id=x.account_id JOIN hosting_billing b ON b.account_id=a.id WHERE a.provider='firstvds' ORDER BY a.id`)
 if e!=nil{return nil,e};defer rows.Close()
 for rows.Next(){
  var x hostingExpiry;var name,checked string
  if e=rows.Scan(&x.ID,&name,&checked,&x.Error);e!=nil{return nil,e}
  if regruFresh(checked,x.Error,now){continue}
  if x.Error==""{x.Error="Данные API устарели"}
  x.Scope="firstvds-account";x.Name=fmt.Sprintf("FirstVDS — %s (#%d)",name,x.ID)
  out=append(out,x)
 }
 return out,rows.Err()
}
