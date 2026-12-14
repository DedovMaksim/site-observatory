package storage

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
)

// QueueDailyReport atomically records the local calendar day and enqueues all
// report parts. A restart cannot enqueue the same day again.
func (d *DB) QueueDailyReport(ctx context.Context, now time.Time, relay bool, publicURL string) (bool, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil { return false, err }
	defer tx.Rollback()
	day := now.Format("2006-01-02")
	var exists int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM daily_reports WHERE report_date=?`, day).Scan(&exists); err != nil { return false, err }
	if exists != 0 { return true, nil }
	var enabled int
	var chat, token string
	if err = tx.QueryRowContext(ctx, `SELECT enabled,chat_id,token_ciphertext FROM telegram_settings WHERE id=1`).Scan(&enabled,&chat,&token); err != nil { return false, err }
	if enabled != 1 || (!relay && (chat == "" || token == "")) { return false, nil }
	lines, err := dailyReportLines(ctx, tx, now, publicURL)
	if err != nil { return false, err }
	stamp := now.UTC().Format(time.RFC3339)
	if _, err = tx.ExecContext(ctx, `INSERT INTO daily_reports(report_date,queued_at) VALUES(?,?)`,day,stamp); err != nil { return false, err }
	for _, part := range splitDailyReport(lines) {
		if _, err = tx.ExecContext(ctx, `INSERT INTO telegram_outbox(message,next_attempt_at) VALUES(?,?)`,part,stamp); err != nil { return false, err }
	}
	if err = tx.Commit(); err != nil { return false, err }
	return true, nil
}

func dailyReportLines(ctx context.Context, tx *sql.Tx, now time.Time, publicURL string) ([]string,error) {
	var total,up,down,unknown,paused int
	rows, err := tx.QueryContext(ctx,`SELECT m.id,m.name,m.url,m.enabled,m.status,m.last_error,m.last_code,m.last_latency,COALESCE(s.active,0),COALESCE(s.threshold_ms,2000) FROM monitors m LEFT JOIN slow_monitoring s ON s.monitor_id=m.id ORDER BY m.name,m.id`)
	if err != nil { return nil,err }
	var unavailable, slowSites []string
 var observedIDs []int64
	for rows.Next() {
		var name,url,status,reason string
		var enabled,code,slow,threshold int
		var latency,id int64
		if err = rows.Scan(&id,&name,&url,&enabled,&status,&reason,&code,&latency,&slow,&threshold); err != nil { rows.Close(); return nil,err }
		total++
		if enabled==1{observedIDs=append(observedIDs,id)}
		switch {
		case enabled == 0: paused++
		case status == "UP": up++; if slow==1 {slowSites=append(slowSites,fmt.Sprintf("• %s (%s) — %d мс, порог %d мс",name,url,latency,threshold))}
		case status == "DOWN":
			down++
			unavailable = append(unavailable, fmt.Sprintf("• %s (%s) — %s", name,url,notificationReason(reason,code)))
		default: unknown++
		}
	}
	err = rows.Err(); rows.Close()
	if err != nil { return nil,err }
	lines := []string{"📊 Site Observatory — ежедневный отчёт", notificationTime(now.UTC().Format(time.RFC3339)), "", "🌐 Доступность сайтов",
		fmt.Sprintf("Всего: %d",total),fmt.Sprintf("🟢 Доступны: %d",up),fmt.Sprintf("🔴 Недоступны: %d",down),fmt.Sprintf("⚪ Нет подтверждённого статуса: %d",unknown),fmt.Sprintf("⏸ Приостановлены: %d",paused)}
	// Date-only registration expiry uses the local calendar day, not UTC midnight.
	today := time.Date(now.Year(),now.Month(),now.Day(),0,0,0,0,time.UTC)
	type expiry struct { name,date string; days int }
	var expiring []expiry
	var missing []string
	rows,err = tx.QueryContext(ctx,`SELECT d.domain, d.manual_date, d.rdap_date FROM domain_expiry d WHERE EXISTS (SELECT 1 FROM monitor_domains md WHERE md.domain=d.domain) ORDER BY d.domain`)
	if err != nil { return nil,err }
	for rows.Next() {
		var domain,manual,auto string
		if err=rows.Scan(&domain,&manual,&auto);err!=nil { rows.Close();return nil,err }
		date:=auto; if manual!="" {date=manual}
		t,e:=time.Parse("2006-01-02",date)
		if e!=nil {missing=append(missing,domain);continue}
		days:=int(t.Sub(today).Hours()/24)
		if days<=30 {expiring=append(expiring,expiry{domain,date,days})}
	}
	err=rows.Err();rows.Close();if err!=nil{return nil,err}
	sort.SliceStable(expiring,func(i,j int)bool{return expiring[i].days<expiring[j].days})
	lines=append(lines,"","📅 Домены: срок регистрации до 30 дней")
	if len(expiring)==0 {lines=append(lines,"Нет доменов с известным сроком окончания в этом диапазоне.")}
	for _,v:=range expiring {lines=append(lines,fmt.Sprintf("%s %s — %s (%s)",expiryIcon(v.days),v.name,expiryLabel(v.days),notificationDate(v.date)))}
	lines=append(lines,"","❔ Домены без известной даты окончания")
	if len(missing)==0 {lines=append(lines,"Нет.")} else {for _,name:=range missing {lines=append(lines,"• "+name)}}
	since:=now.Add(-24*time.Hour).UTC().Format(time.RFC3339)
	until:=now.UTC().Format(time.RFC3339)
	var avg sql.NullFloat64
	if err=tx.QueryRowContext(ctx,`SELECT AVG(rate) FROM (SELECT AVG(100.0*c.success) AS rate FROM checks c JOIN monitors m ON m.id=c.monitor_id WHERE m.enabled=1 AND c.checked_at>=? AND c.checked_at<=? GROUP BY c.monitor_id)`,since,until).Scan(&avg);err!=nil{return nil,err}
	var started,resolved,active int
	if err=tx.QueryRowContext(ctx,`SELECT COUNT(CASE WHEN started_at>=? AND started_at<=? THEN 1 END),COUNT(CASE WHEN ended_at>=? AND ended_at<=? THEN 1 END),COUNT(CASE WHEN ended_at='' THEN 1 END) FROM incidents`,since,until,since,until).Scan(&started,&resolved,&active);err!=nil{return nil,err}
	lines=append(lines,"","📈 За последние 24 часа")
	if avg.Valid {lines=append(lines,fmt.Sprintf("Средний Uptime (по проверкам): %.2f%%",avg.Float64))} else {lines=append(lines,"Uptime: пока нет данных.")}
	var observed,available,window int64
 for _,id:=range observedIDs {
  o,e:=observationBetween(ctx,tx,id,now.Add(-24*time.Hour),now);if e!=nil{return nil,e}
  observed+=o.ObservedSeconds;available+=o.AvailableSeconds;window+=o.WindowSeconds
 }
 if observed>0 {lines=append(lines,fmt.Sprintf("Доступность по времени наблюдения (оценка): %.2f%%",100*float64(available)/float64(observed)))}else{lines=append(lines,"Доступность по времени: недостаточно данных.")}
 if window>0 {lines=append(lines,fmt.Sprintf("Покрытие наблюдением: %.2f%%",100*float64(observed)/float64(window)))}
 lines=append(lines,fmt.Sprintf("Новых инцидентов: %d",started),fmt.Sprintf("Устранено: %d",resolved),fmt.Sprintf("Активных инцидентов: %d",active))
	var transient,mass int
 if err=tx.QueryRowContext(ctx,`SELECT COUNT(*) FROM transient_failures WHERE recovered_at>=? AND recovered_at<=?`,since,until).Scan(&transient);err!=nil{return nil,err}
 if err=tx.QueryRowContext(ctx,`SELECT COUNT(*) FROM mass_failures WHERE started_at<=? AND (ended_at='' OR ended_at>=?)`,until,since).Scan(&mass);err!=nil{return nil,err}
 lines=append(lines,fmt.Sprintf("Кратковременных сбоев: %d",transient),fmt.Sprintf("Возможных массовых сбоев: %d",mass))
 lines=append(lines,"","🔴 Недоступные сайты")
	if len(unavailable)==0 {lines=append(lines,"Нет.")} else {lines=append(lines,unavailable...)}
	lines=append(lines,"","🟠 Медленные сайты")
	if len(slowSites)==0 {lines=append(lines,"Нет.")} else {lines=append(lines,slowSites...)}
	lines,err=appendSlowHistory(ctx,tx,lines,since,until);if err!=nil{return nil,err}
	rows,err=tx.QueryContext(ctx,`SELECT m.name,m.url,d.tls_expiry FROM diagnostic_results d JOIN monitors m ON m.id=d.monitor_id WHERE m.enabled=1 AND d.tls_expiry<>'' AND NOT EXISTS(SELECT 1 FROM ssl_diagnostics_disabled x WHERE x.monitor_id=m.id) ORDER BY d.tls_expiry,m.name`)
	if err!=nil{return nil,err}
	lines=append(lines,"","🔐 SSL-сертификаты: срок до 30 дней")
	n:=0
	for rows.Next(){
		var name,url,raw string
		if err=rows.Scan(&name,&url,&raw);err!=nil{rows.Close();return nil,err}
		t,e:=time.Parse(time.RFC3339,raw);if e!=nil{continue}
		remaining:=t.Sub(now)
		if remaining>30*24*time.Hour{continue}
		days:=int(remaining.Hours()/24)
		label:=expiryLabel(days)
		if remaining<0{label="срок истёк"}else if days==0{label="менее суток"}
		lines=append(lines,fmt.Sprintf("%s %s (%s) — %s (%s)",expiryIcon(days),name,url,label,t.In(now.Location()).Format("02.01.2006")))
		n++
	}
	err=rows.Err();rows.Close();if err!=nil{return nil,err}
	if n==0{lines=append(lines,"Нет известных сертификатов с близким сроком окончания.")}
	hostingLines,e:=hostingReportLines(ctx,tx,now);if e!=nil{return nil,e}
 lines=append(lines,hostingLines...)
 seoLines,e:=pageSEOReportLines(ctx,tx);if e!=nil{return nil,e}
 lines=append(lines,seoLines...)
 if publicURL!=""{lines=append(lines,"","🔗 Панель мониторинга",publicURL)}
	return lines,nil
}

func expiryIcon(days int)string{
	switch{case days<=1:return "🔴";case days<=7:return "🟠";default:return "🟡"}
}
func expiryLabel(days int)string{
	if days<0{return fmt.Sprintf("просрочен на %d дн.",-days)}
	if days==0{return "истекает сегодня"}
	return fmt.Sprintf("осталось %d дн.",days)
}

// Use UTF-16 units conservatively below Telegram's 4096-character limit.
func splitDailyReport(lines []string)[]string{
	const limit=3500
	const header="📊 Site Observatory — продолжение отчёта\n"
	var parts []string
	var b strings.Builder
	units:=0
	for _,line:=range lines{
		for _,r:=range line+"\n"{
			n:=utf16.RuneLen(r)
			if units+n>limit{
				parts=append(parts,strings.TrimSpace(b.String()))
				b.Reset();b.WriteString(header);units=len(utf16.Encode([]rune(header)))
			}
			b.WriteRune(r);units+=n
		}
	}
	if b.Len()>0{parts=append(parts,strings.TrimSpace(b.String()))}
	return parts
}

 // Use the threshold recorded at check time, not the current configuration.
 // Old checks without samples cannot be classified retrospectively.
func appendSlowHistory(ctx context.Context,tx *sql.Tx,lines []string,since,until string)([]string,error){
 rows,e:=tx.QueryContext(ctx,`SELECT m.name,m.url,COUNT(*),MAX(c.latency_ms),MIN(s.threshold_ms),MAX(s.threshold_ms),MAX(s.critical_confirmed)
 FROM slow_check_samples s JOIN checks c ON c.id=s.check_id JOIN monitors m ON m.id=c.monitor_id
 WHERE c.checked_at>=? AND c.checked_at<=? GROUP BY m.id ORDER BY MAX(s.critical_confirmed) DESC,MAX(c.latency_ms) DESC,m.id`,since,until)
 if e!=nil{return nil,e};defer rows.Close()
 var details []string
 critical:=0
 for rows.Next(){
  var name,url string;var count,peak,lo,hi,confirmed int
  if e=rows.Scan(&name,&url,&count,&peak,&lo,&hi,&confirmed);e!=nil{return nil,e}
  if confirmed==1{critical++}
  threshold:=fmt.Sprintf("%d",lo)
  if lo!=hi{threshold=fmt.Sprintf("%d–%d",lo,hi)}
  mark:="•";if confirmed==1{mark="🟠"}
  details=append(details,fmt.Sprintf("%s %s (%s) — максимум %d мс; порог %s мс; медленных проверок: %d",mark,name,url,peak,threshold,count))
 }
 if e=rows.Err();e!=nil{return nil,e}
 lines=append(lines,"","⏱ Скорость ответа за 24 часа",fmt.Sprintf("Сайтов с превышением порога: %d",len(details)),fmt.Sprintf("Сайтов с подтверждённым критическим замедлением: %d",critical))
 if len(details)==0{lines=append(lines,"Нет зарегистрированных превышений.")}else{lines=append(lines,details...)}
 return lines,nil
}
