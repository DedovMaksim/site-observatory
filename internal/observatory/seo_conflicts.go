package observatory

import (
 "context"
 "errors"
 "sort"
 "time"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/storage"
)

var ErrInvalidConflictFilter=errors.New("invalid SEO conflict filter")

type SEOConflictFilter struct {
 Limit,Offset int
 Severity,Scope,Code string
}

// Scope matches the exact finding scope. Generic and page-level findings
// are not duplicated into each named crawler's result.
func SEOConflictFiltersValid(f SEOConflictFilter)bool{
 if f.Limit<1||f.Limit>1000||f.Offset<0||f.Offset>10000000{return false}
 switch pageaudit.ConflictSeverity(f.Severity){
 case "",pageaudit.SeverityCritical,pageaudit.SeverityWarning,pageaudit.SeverityInfo,pageaudit.SeverityUnknown:
 default:return false
 }
 switch pageaudit.ConflictScope(f.Scope){
 case "",pageaudit.ScopePage,pageaudit.ScopeAll,pageaudit.ScopeGooglebot,pageaudit.ScopeYandex:
 default:return false
 }
 // Accept bounded code identifiers, including future codes. An unmatched
 // but syntactically valid code returns an empty page.
 if len(f.Code)>128{return false}
 for _,r:=range f.Code{if !(r>='a'&&r<='z'||r>='0'&&r<='9'||r=='_'){return false}}
 return true
}

type SEOConflictPage struct{
 PageInfo
 MonitorID int64 `json:"monitor_id"`
 EvaluatedAt string `json:"evaluated_at"`
 SitemapPages int `json:"sitemap_pages"`
 IncompletePages int `json:"incomplete_pages"`
 Summary SEOConflictSummary `json:"summary"`
 Conflicts []SEOConflictFinding `json:"conflicts"`
}

func(s *Service) SEOConflicts(ctx context.Context,id int64,f SEOConflictFilter)(SEOConflictPage,error){
 if !SEOConflictFiltersValid(f){return SEOConflictPage{},ErrInvalidConflictFilter}
 if _,err:=s.DB.Monitor(id);err!=nil{return SEOConflictPage{},err}
 now:=time.Now().UTC()
 rows,err:=s.DB.PageConflictObservations(ctx,id,now)
 if err!=nil{return SEOConflictPage{},err}
 return buildSEOConflictPage(id,now,rows,f),nil
}

func conflictPriority(f pageaudit.Conflict)int{
 switch f.Severity(){
 case pageaudit.SeverityCritical:return 0
 case pageaudit.SeverityWarning:return 1
 case pageaudit.SeverityUnknown:return 2
 default:return 3
 }
}

func buildSEOConflictPage(id int64,now time.Time,rows map[string]storage.PageConflictObservation,f SEOConflictFilter)SEOConflictPage{
 out:=SEOConflictPage{MonitorID:id,EvaluatedAt:now.Format(time.RFC3339),SitemapPages:len(rows),Conflicts:[]SEOConflictFinding{}}
 matches:=[]pageaudit.Conflict{}
 for _,row:=range rows{
  if row.Analysis.Incomplete{out.IncompletePages++}
  for _,finding:=range row.Analysis.Findings{
   if f.Severity!=""&&string(finding.Severity())!=f.Severity{continue}
   if f.Scope!=""&&string(finding.Scope)!=f.Scope{continue}
   if f.Code!=""&&finding.Code!=f.Code{continue}
   matches=append(matches,finding)
  }
 }
 // Stable ordering across map iteration and unchanged stored observations.
 sort.Slice(matches,func(i,j int)bool{
  a,b:=matches[i],matches[j]
  if conflictPriority(a)!=conflictPriority(b){return conflictPriority(a)<conflictPriority(b)}
  if a.URL!=b.URL{return a.URL<b.URL}
  if a.Code!=b.Code{return a.Code<b.Code}
  if a.Scope!=b.Scope{return a.Scope<b.Scope}
  return a.RelatedURL<b.RelatedURL
 })
 out.Summary=presentConflictSummary(pageaudit.SummarizeConflictSeverity(matches))
 start:=min(f.Offset,len(matches));end:=min(start+f.Limit,len(matches))
 for _,finding:=range matches[start:end]{out.Conflicts=append(out.Conflicts,presentConflict(finding))}
 out.PageInfo=pageInfo(len(matches),f.Limit,f.Offset,len(out.Conflicts))
 return out
}
