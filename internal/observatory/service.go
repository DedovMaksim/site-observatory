// Package observatory provides read-only views shared by REST and MCP transports.
package observatory

import (
 "database/sql"
 "errors"
 "strings"
 "time"

 "example.com/site-observatory/internal/storage"
)

type Service struct {DB *storage.DB}
func New(db *storage.DB)*Service{return &Service{DB:db}}

type Monitor struct {
 ID int64 `json:"id"`
 Name string `json:"name"`
 URL string `json:"url"`
 Status string `json:"status"`
 Enabled bool `json:"enabled"`
 LastCode int `json:"last_code"`
 LastLatencyMS int64 `json:"last_latency_ms"`
 LastChecked string `json:"last_checked"`
 LastError string `json:"last_error"`
}
func presentMonitor(m storage.Monitor)Monitor{
 return Monitor{ID:m.ID,Name:m.Name,URL:m.URL,Status:m.Status,Enabled:m.Enabled,LastCode:m.LastCode,LastLatencyMS:m.LastLatency,LastChecked:m.LastChecked,LastError:m.LastError}
}
func(s *Service) Monitors()([]Monitor,error){
 list,err:=s.DB.Monitors();if err!=nil{return nil,err}
 out:=make([]Monitor,0,len(list))
 for _,m:=range list{out=append(out,presentMonitor(m))}
 return out,nil
}
type Summary struct {
 Total int `json:"total"`
 Up int `json:"up"`
 Down int `json:"down"`
 Unknown int `json:"unknown"`
 OpenIncidents int `json:"open_incidents"`
}
func(s *Service) Summary()(Summary,error){
 monitors,err:=s.DB.Monitors();if err!=nil{return Summary{},err}
 result:=Summary{Total:len(monitors)}
 for _,m:=range monitors{switch m.Status{case "UP":result.Up++;case "DOWN":result.Down++;default:result.Unknown++}}
 err=s.DB.QueryRow(`SELECT COUNT(*) FROM incidents WHERE ended_at=''`).Scan(&result.OpenIncidents)
 return result,err
}
type Check struct{
 CheckedAt string `json:"checked_at"`
 HTTPCode int `json:"http_code"`
 LatencyMS int64 `json:"latency_ms"`
 Success bool `json:"success"`
 Error string `json:"error"`
}
type Incident struct{
 ID int64 `json:"id"`
 MonitorID int64 `json:"monitor_id"`
 StartedAt string `json:"started_at"`
 EndedAt string `json:"ended_at"`
 Reason string `json:"reason"`
}
func(s *Service) Incidents(monitorID int64,limit int)([]Incident,error){
 if limit<1||limit>100{return nil,errors.New("limit must be 1..100")}
 if monitorID!=0 {if _,err:=s.DB.Monitor(monitorID);err!=nil{return nil,err}}
 rows,err:=s.DB.Incidents(monitorID,limit);if err!=nil{return nil,err}
 out:=make([]Incident,0,len(rows))
 for _,x:=range rows{out=append(out,Incident{ID:x.ID,MonitorID:x.MonitorID,StartedAt:x.StartedAt,EndedAt:x.EndedAt,Reason:x.Reason})}
 return out,nil
}
type Diagnostic struct{
 CheckedAt string `json:"checked_at"`
 TLSStatus string `json:"tls_status"`
 TLSDays int `json:"tls_days_remaining"`
 TLSExpiry string `json:"tls_expiry"`
 DNSAddresses string `json:"dns_addresses"`
 DNSChanged bool `json:"dns_changed"`
 Title string `json:"title"`
 Canonical string `json:"canonical"`
 Robots string `json:"robots"`
 SEOStatus string `json:"seo_status"`
 Error string `json:"error"`
}
type Domain struct{
 Name string `json:"name"`
 ExpiryDate string `json:"expiry_date"`
 DaysRemaining int `json:"days_remaining"`
 Source string `json:"source"`
 HasExpiry bool `json:"has_expiry"`
 LastChecked string `json:"last_checked"`
 LastError string `json:"last_error"`
}
type Sitemap struct{
 Enabled bool `json:"enabled"`
 URL string `json:"url"`
 Status string `json:"status"`
 TotalURLs int `json:"total_urls"`
 Added int `json:"added"`
 Removed int `json:"removed"`
 XMLFiles int `json:"xml_files"`
 LastChecked string `json:"last_checked"`
 Error string `json:"error"`
}
type Robots struct{
 Enabled bool `json:"enabled"`
 Status string `json:"status"`
 LastChecked string `json:"last_checked"`
 RootBlocks string `json:"root_blocks"`
 SitemapDirectives string `json:"sitemap_directives"`
 Error string `json:"error"`
}
type PageAudit struct{
 Enabled bool `json:"enabled"`
 Total int `json:"total"`
 Checked int `json:"checked"`
 HTTPErrors int `json:"http_errors"`
 Noindex int `json:"noindex"`
 MissingTitle int `json:"missing_title"`
 MissingCanonical int `json:"missing_canonical"`
 OtherCanonical int `json:"other_canonical"`
 PendingAlerts int `json:"pending_alerts"`
 ActiveAlerts int `json:"active_alerts"`
 ExtendedKnown int `json:"extended_known"`
 MissingDescription int `json:"missing_description"`
 MissingH1 int `json:"missing_h1"`
 MultipleDescription int `json:"multiple_description"`
 MultipleH1 int `json:"multiple_h1"`
 EmptyHeadings int `json:"pages_with_empty_headings"`
 HeadingSkips int `json:"pages_with_heading_skips"`
 Manual ManualProgress `json:"manual_recrawl"`
}
type ManualProgress struct{
 StartedAt string `json:"started_at"`
 FinishedAt string `json:"finished_at"`
 Total int `json:"total"`
 Completed int `json:"completed"`
 Skipped int `json:"skipped"`
 Pending int `json:"pending"`
 FullSite bool `json:"full_site"`
 Paused bool `json:"paused"`
}
type MonitorDetail struct{
 Monitor Monitor `json:"monitor"`
 Checks []Check `json:"checks"`
 Incidents []Incident `json:"incidents"`
 Uptime24h storage.UptimeStats `json:"uptime_24h"`
 Diagnostic *Diagnostic `json:"diagnostic,omitempty"`
 Domain *Domain `json:"domain,omitempty"`
 Sitemap *Sitemap `json:"sitemap,omitempty"`
 Robots *Robots `json:"robots,omitempty"`
 PageAudit PageAudit `json:"page_audit"`
}
func(s *Service) MonitorDetail(id int64)(MonitorDetail,error){
 m,err:=s.DB.Monitor(id);if err!=nil{return MonitorDetail{},err}
 v:=MonitorDetail{Monitor:presentMonitor(m),Checks:[]Check{},Incidents:[]Incident{}}
 checks,err:=s.DB.Checks(id,20);if err!=nil{return v,err}
 for _,c:=range checks{v.Checks=append(v.Checks,Check{CheckedAt:c.CheckedAt,HTTPCode:c.Code,LatencyMS:c.Latency,Success:c.Success,Error:c.Error})}
 v.Incidents,err=s.Incidents(id,20);if err!=nil{return v,err}
 v.Uptime24h,err=s.DB.Uptime(id,time.Now().Add(-24*time.Hour));if err!=nil{return v,err}
 d,err:=s.DB.Diagnostic(id)
 if err==nil{v.Diagnostic=&Diagnostic{CheckedAt:d.CheckedAt,TLSStatus:d.TLSStatus,TLSDays:d.TLSDays,TLSExpiry:d.TLSExpiry,DNSAddresses:d.DNSSummary,DNSChanged:d.DNSChanged,Title:d.Title,Canonical:d.Canonical,Robots:d.Robots,SEOStatus:d.SEOStatus,Error:d.Error}}else if !errors.Is(err,sql.ErrNoRows){return v,err}
 domain,err:=s.DB.DomainForMonitor(id)
 if err==nil{v.Domain=&Domain{Name:domain.Domain,ExpiryDate:domain.EffectiveDate,DaysRemaining:domain.DaysLeft,Source:domain.Source,HasExpiry:domain.HasDate,LastChecked:domain.LastChecked,LastError:domain.LastError}}else if !errors.Is(err,sql.ErrNoRows){return v,err}
 sitemap,err:=s.DB.SitemapForMonitor(id)
 if err==nil{v.Sitemap=&Sitemap{Enabled:sitemap.Enabled,URL:sitemap.URL,Status:sitemap.Status,TotalURLs:sitemap.Total,Added:sitemap.Added,Removed:sitemap.Removed,XMLFiles:sitemap.Files,LastChecked:sitemap.LastChecked,Error:sitemap.Error}}else if !errors.Is(err,sql.ErrNoRows){return v,err}
 robots,err:=s.DB.RobotsForMonitor(id)
 if err==nil{v.Robots=&Robots{Enabled:robots.Enabled,Status:robots.Status,LastChecked:robots.LastChecked,RootBlocks:robots.RootBlocks,SitemapDirectives:robots.SitemapList,Error:robots.LastError}}else if !errors.Is(err,sql.ErrNoRows){return v,err}
 config,err:=s.DB.PageAuditConfigs();if err!=nil{return v,err}
 for _,c:=range config{if c.MonitorID==id{v.PageAudit=PageAudit{Enabled:c.Enabled,Total:c.Total,Checked:c.Checked,HTTPErrors:c.Errors,Noindex:c.Noindex};break}}
 issues,err:=s.DB.PageAuditIssueCounts(id);if err!=nil{return v,err}
 v.PageAudit.MissingTitle=issues.Title;v.PageAudit.MissingCanonical=issues.Canonical;v.PageAudit.OtherCanonical=issues.CanonicalMismatch
 v.PageAudit.ExtendedKnown=issues.ExtendedKnown
 v.PageAudit.MissingDescription=issues.Description;v.PageAudit.MissingH1=issues.H1
 v.PageAudit.MultipleDescription=issues.MultipleDescription;v.PageAudit.MultipleH1=issues.MultipleH1
 v.PageAudit.EmptyHeadings=issues.EmptyHeadings;v.PageAudit.HeadingSkips=issues.HeadingSkips
 p,err:=s.DB.PageAuditManualProgress(id);if err!=nil{return v,err}
 v.PageAudit.Manual=ManualProgress{StartedAt:p.StartedAt,FinishedAt:p.FinishedAt,Total:p.Total,Completed:p.Completed,Skipped:p.Skipped,Pending:p.Pending,FullSite:p.FullSite,Paused:p.Paused}
 v.PageAudit.PendingAlerts,v.PageAudit.ActiveAlerts,err=s.DB.PageAuditAlertSummary(id)
 return v,err
}
type SEOIssue struct{
 URL string `json:"url"`
 HTTPStatus int `json:"http_status"`
 Title string `json:"title"`
 Canonical string `json:"canonical"`
 Noindex bool `json:"noindex"`
 MissingTitle bool `json:"missing_title"`
 MissingCanonical bool `json:"missing_canonical"`
 CanonicalMismatch bool `json:"canonical_mismatch"`
 Error string `json:"error"`
 CheckedAt string `json:"checked_at"`
 Extended *ExtendedSEO `json:"extended"`
}
type ExtendedSEO struct{
 Description string `json:"description"`
 DescriptionCount int `json:"description_count"`
 DescriptionLength int `json:"description_length"`
 H1 string `json:"h1"`
 HeadingCounts [6]int `json:"heading_counts"`
 EmptyHeadings int `json:"empty_headings"`
 HeadingLevelSkips int `json:"heading_level_skips"`
}
// SEOIssues keeps the legacy service interface for existing callers.
func(s *Service) SEOIssues(id int64,limit int)([]SEOIssue,error){
 page,err:=s.SEOIssuesPage(id,SEOFilter{Limit:limit})
 return page.Issues,err
}
type SEOFilter struct{
 Limit,Offset int
 Canonical,Title string
 Description,H1,ExtendedIssue string
 HTTPStatus *int
 Noindex *bool
}
type PageInfo struct{
 Total int `json:"total"`
 Limit int `json:"limit"`
 Offset int `json:"offset"`
 Returned int `json:"returned"`
 HasMore bool `json:"has_more"`
 NextOffset *int `json:"next_offset"`
}
func pageInfo(total,limit,offset,returned int)PageInfo{
 p:=PageInfo{Total:total,Limit:limit,Offset:offset,Returned:returned}
 if returned>0&&offset+returned<total{p.HasMore=true;n:=offset+returned;p.NextOffset=&n}
 return p
}
type SEOPage struct{
 PageInfo
 Issues []SEOIssue `json:"issues"`
}
func SEOExtendedFiltersValid(f SEOFilter)bool{
 switch f.Description{case "","missing","present","multiple":default:return false}
 switch f.H1{case "","missing","present","multiple":default:return false}
 switch f.ExtendedIssue{case "","empty-headings","heading-skips","unknown","all":default:return false}
 return true
}
func(s *Service) SEOIssuesPage(id int64,f SEOFilter)(SEOPage,error){
 if f.Limit<1||f.Limit>1000||f.Offset<0||f.Offset>10000000{return SEOPage{},errors.New("invalid pagination")}
 if f.Canonical!=""&&f.Canonical!="missing"&&f.Canonical!="mismatch"&&f.Canonical!="present"{return SEOPage{},errors.New("invalid canonical filter")}
 if f.Title!=""&&f.Title!="missing"&&f.Title!="present"{return SEOPage{},errors.New("invalid title filter")}
 if !SEOExtendedFiltersValid(f){return SEOPage{},errors.New("invalid extended SEO filter")}
 if _,err:=s.DB.Monitor(id);err!=nil{return SEOPage{},err}
 tx,err:=s.DB.Begin();if err!=nil{return SEOPage{},err};defer tx.Rollback()
 // Preserve the existing issue definition for unfiltered requests.
 const missingTitle="TRIM(p.title)=''"
 const missingCanonical="TRIM(p.canonical)=''"
 const mismatch="(TRIM(p.canonical)<>'' AND LOWER(RTRIM(p.canonical,'/'))<>LOWER(RTRIM(p.url,'/')))"
 const metadataEligible="p.http_status>=200 AND p.http_status<300 AND p.last_error=''"
 from:=" FROM page_audit_results p JOIN sitemap_urls u ON p.monitor_id=u.monitor_id AND p.url=u.url LEFT JOIN page_audit_extended x ON x.monitor_id=p.monitor_id AND x.url=p.url AND x.checked_at=p.checked_at WHERE p.monitor_id=?"
 args:=[]any{id}
 if f.Canonical==""&&f.Title==""&&f.HTTPStatus==nil&&f.Noindex==nil&&f.Description==""&&f.H1==""&&f.ExtendedIssue==""{
  from+=" AND (p.http_status=0 OR p.http_status>=400 OR p.last_error<>'' OR p.noindex=1 OR "+missingTitle+" OR "+missingCanonical+" OR "+mismatch+" OR (x.monitor_id IS NOT NULL AND (x.description_length=0 OR x.description_count>1 OR x.h1_count<>1 OR TRIM(x.h1)='' OR x.empty_headings>0 OR x.heading_level_skips>0)))"
 }
 if f.Canonical!=""||f.Title!=""{from+=" AND "+metadataEligible}
 switch f.Canonical{case "missing":from+=" AND "+missingCanonical;case "present":from+=" AND TRIM(p.canonical)<>''";case "mismatch":from+=" AND "+mismatch}
 switch f.Title{case "missing":from+=" AND "+missingTitle;case "present":from+=" AND TRIM(p.title)<>''"}
 if f.Description!=""||f.H1!=""{from+=" AND x.monitor_id IS NOT NULL"}
 switch f.Description{case "missing":from+=" AND x.description_length=0";case "present":from+=" AND x.description_length>0";case "multiple":from+=" AND x.description_count>1"}
 switch f.H1{case "missing":from+=" AND (x.h1_count=0 OR TRIM(x.h1)='')";case "present":from+=" AND x.h1_count>0 AND TRIM(x.h1)<>''";case "multiple":from+=" AND x.h1_count>1"}
 switch f.ExtendedIssue{case "empty-headings":from+=" AND x.empty_headings>0";case "heading-skips":from+=" AND x.heading_level_skips>0";case "unknown":from+=" AND x.monitor_id IS NULL"}
 if f.HTTPStatus!=nil{from+=" AND p.http_status=?";args=append(args,*f.HTTPStatus)}
 if f.Noindex!=nil{from+=" AND p.noindex=?";args=append(args,*f.Noindex)}
 var total int
 if err=tx.QueryRow("SELECT COUNT(*)"+from,args...).Scan(&total);err!=nil{return SEOPage{},err}
 // URL order is stable across rechecks that only update checked_at.
 rows,err:=tx.Query("SELECT p.url,p.http_status,p.title,p.canonical,p.noindex,p.last_error,p.checked_at,x.monitor_id IS NOT NULL,COALESCE(x.description,''),COALESCE(x.description_count,0),COALESCE(x.description_length,0),COALESCE(x.h1,''),COALESCE(x.h1_count,0),COALESCE(x.h2_count,0),COALESCE(x.h3_count,0),COALESCE(x.h4_count,0),COALESCE(x.h5_count,0),COALESCE(x.h6_count,0),COALESCE(x.empty_headings,0),COALESCE(x.heading_level_skips,0)"+from+" ORDER BY p.url ASC LIMIT ? OFFSET ?",append(args,f.Limit,f.Offset)...)
 if err!=nil{return SEOPage{},err};defer rows.Close()
 out:=[]SEOIssue{}
 for rows.Next(){
  var x SEOIssue;var noindex int;var known bool;var ext ExtendedSEO
  if err=rows.Scan(&x.URL,&x.HTTPStatus,&x.Title,&x.Canonical,&noindex,&x.Error,&x.CheckedAt,&known,&ext.Description,&ext.DescriptionCount,&ext.DescriptionLength,&ext.H1,&ext.HeadingCounts[0],&ext.HeadingCounts[1],&ext.HeadingCounts[2],&ext.HeadingCounts[3],&ext.HeadingCounts[4],&ext.HeadingCounts[5],&ext.EmptyHeadings,&ext.HeadingLevelSkips);err!=nil{return SEOPage{},err}
  x.Noindex=noindex==1;x.MissingTitle=strings.TrimSpace(x.Title)=="";x.MissingCanonical=strings.TrimSpace(x.Canonical)==""
  x.CanonicalMismatch=!x.MissingCanonical&&!strings.EqualFold(strings.TrimRight(x.Canonical,"/"),strings.TrimRight(x.URL,"/"))
  if known{x.Extended=&ext}
  out=append(out,x)
 }
 err=rows.Err();rows.Close();if err!=nil{return SEOPage{},err}
 if err=tx.Commit();err!=nil{return SEOPage{},err}
 return SEOPage{PageInfo:pageInfo(total,f.Limit,f.Offset,len(out)),Issues:out},nil
}
func(s *Service) Domains()([]Domain,error){
 domains,err:=s.DB.Domains();if err!=nil{return nil,err}
 out:=make([]Domain,0,len(domains))
 for _,d:=range domains{out=append(out,Domain{Name:d.Domain,ExpiryDate:d.EffectiveDate,DaysRemaining:d.DaysLeft,Source:d.Source,HasExpiry:d.HasDate,LastChecked:d.LastChecked,LastError:d.LastError})}
 return out,nil
}

type IncidentPage struct{
 PageInfo
 Incidents []Incident `json:"incidents"`
}
func(s *Service) IncidentsPage(id int64,limit,offset int)(IncidentPage,error){
 if limit<1||limit>1000||offset<0||offset>10000000{return IncidentPage{},errors.New("invalid pagination")}
 if id!=0{if _,e:=s.DB.Monitor(id);e!=nil{return IncidentPage{},e}}
 tx,e:=s.DB.Begin();if e!=nil{return IncidentPage{},e};defer tx.Rollback()
 var total int
 if e=tx.QueryRow("SELECT COUNT(*) FROM incidents WHERE (?=0 OR monitor_id=?)",id,id).Scan(&total);e!=nil{return IncidentPage{},e}
 rows,e:=tx.Query("SELECT id,monitor_id,started_at,ended_at,reason FROM incidents WHERE (?=0 OR monitor_id=?) ORDER BY started_at DESC,id DESC LIMIT ? OFFSET ?",id,id,limit,offset)
 if e!=nil{return IncidentPage{},e};defer rows.Close()
 out:=[]Incident{}
 for rows.Next(){var v Incident;if e=rows.Scan(&v.ID,&v.MonitorID,&v.StartedAt,&v.EndedAt,&v.Reason);e!=nil{return IncidentPage{},e};out=append(out,v)}
 e=rows.Err();rows.Close();if e!=nil{return IncidentPage{},e}
 if e=tx.Commit();e!=nil{return IncidentPage{},e}
 return IncidentPage{PageInfo:pageInfo(total,limit,offset,len(out)),Incidents:out},nil
}
