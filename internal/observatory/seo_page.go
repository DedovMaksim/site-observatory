package observatory

import (
 "context"
 "errors"
 "strings"
 "time"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/storage"
)

var ErrSEOPageNotFound=errors.New("URL is not a current sitemap member")
var ErrInvalidSEOPageURL=errors.New("invalid SEO page URL")

// SEOPageURLValid accepts an absolute HTTP(S) URL without fragments or
// credentials. Lookup uses exact stored membership, never a network request.
func SEOPageURLValid(raw string)bool{
 if strings.Contains(raw,"#"){return false}
 _,err:=pageaudit.NormalizePageURL(raw)
 return err==nil
}

type IndexabilityDecision struct{
 Status pageaudit.PotentialIndexStatus `json:"status"`
 Reasons []string `json:"reasons"`
 Incomplete bool `json:"incomplete"`
}
type PagePotentialIndexability struct{
 All IndexabilityDecision `json:"all"`
 Googlebot IndexabilityDecision `json:"googlebot"`
 Yandex IndexabilityDecision `json:"yandex"`
}
func presentIndexabilityDecision(v pageaudit.PotentialIndexDecision)IndexabilityDecision{
 return IndexabilityDecision{Status:v.Status,Reasons:v.Reasons,Incomplete:v.Incomplete}
}

type SEOConflictFinding struct{
 Code string `json:"code"`
 Scope pageaudit.ConflictScope `json:"scope"`
 URL string `json:"url"`
 RelatedURL string `json:"related_url"`
 Severity pageaudit.ConflictSeverity `json:"severity"`
}
func presentConflict(f pageaudit.Conflict)SEOConflictFinding{
 return SEOConflictFinding{Code:f.Code,Scope:f.Scope,URL:f.URL,RelatedURL:f.RelatedURL,Severity:f.Severity()}
}
type SEOConflictSummary struct{
 Critical int `json:"critical"`
 Warning int `json:"warning"`
 Info int `json:"info"`
 Unknown int `json:"unknown"`
 Highest pageaudit.ConflictSeverity `json:"highest"`
}
func presentConflictSummary(v pageaudit.ConflictSeveritySummary)SEOConflictSummary{
 return SEOConflictSummary{Critical:v.Critical,Warning:v.Warning,Info:v.Info,Unknown:v.Unknown,Highest:v.Highest}
}

type SEOPageDiagnostics struct{
 MonitorID int64 `json:"monitor_id"`
 URL string `json:"url"`
 CheckedAt string `json:"checked_at"`
 EvaluatedAt string `json:"evaluated_at"`
 Checked bool `json:"checked"`
 HTTPStatus int `json:"http_status"`
 ResponseKnown bool `json:"response_known"`
 ResponseURL string `json:"response_url"`
 FetchFailed bool `json:"fetch_failed"`
 RedirectKnown bool `json:"redirect_known"`
 Redirected bool `json:"redirected"`
 // The raw diagnostic snapshot structures retain their existing field names.
 // They refer to the response URL, which may differ from the requested URL.
 Canonical *pageaudit.CanonicalDiagnosis `json:"canonical"`
 Robots *pageaudit.RobotsDiagnosis `json:"robots"`
 CanonicalTarget *pageaudit.ConflictTarget `json:"canonical_target"`
 CrawlAccess storage.RobotsAccess `json:"crawl_access"`
 Redirects *storage.PageRedirectSnapshot `json:"redirects"`
 Potential PagePotentialIndexability `json:"potential"`
 Conflicts []SEOConflictFinding `json:"conflicts"`
 ConflictSummary SEOConflictSummary `json:"conflict_summary"`
 ConflictsIncomplete bool `json:"conflicts_incomplete"`
}

func(s *Service) SEOPageDiagnostics(ctx context.Context,id int64,raw string)(SEOPageDiagnostics,error){
 if !SEOPageURLValid(raw){return SEOPageDiagnostics{},ErrInvalidSEOPageURL}
 if _,err:=s.DB.Monitor(id);err!=nil{return SEOPageDiagnostics{},err}
 now:=time.Now().UTC()
 rows,err:=s.DB.PageConflictObservations(ctx,id,now)
 if err!=nil{return SEOPageDiagnostics{},err}
 row,ok:=rows[raw]
 if !ok{return SEOPageDiagnostics{},ErrSEOPageNotFound}
 in:=row.Input
 findings:=make([]SEOConflictFinding,0,len(row.Analysis.Findings))
 for _,f:=range row.Analysis.Findings{findings=append(findings,presentConflict(f))}
 return SEOPageDiagnostics{
  MonitorID:id,URL:raw,CheckedAt:row.CheckedAt,EvaluatedAt:now.Format(time.RFC3339),Checked:row.CheckedAt!="",
  HTTPStatus:in.HTTPStatus,ResponseKnown:in.ResponseKnown,ResponseURL:in.ResponseURL,FetchFailed:in.FetchFailed,
  RedirectKnown:in.RedirectKnown,Redirected:in.Redirected,Canonical:in.Canonical,Robots:in.Robots,CanonicalTarget:in.Target,
  CrawlAccess:row.CrawlAccess,Redirects:row.Redirects,
  Potential:PagePotentialIndexability{All:presentIndexabilityDecision(row.Potential.All),Googlebot:presentIndexabilityDecision(row.Potential.Googlebot),Yandex:presentIndexabilityDecision(row.Potential.Yandex)},
  Conflicts:findings,ConflictSummary:presentConflictSummary(row.Analysis.Severity),ConflictsIncomplete:row.Analysis.Incomplete,
 },nil
}
