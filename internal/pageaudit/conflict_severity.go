package pageaudit

// ConflictSeverity is an internal triage policy, not a search engine verdict.
// Critical findings need attention; warnings indicate competing signals;
// informational findings describe lower-priority inconsistencies.
type ConflictSeverity string

const (
 SeverityNone ConflictSeverity = "none"
 SeverityInfo ConflictSeverity = "info"
 SeverityWarning ConflictSeverity = "warning"
 SeverityCritical ConflictSeverity = "critical"
 SeverityUnknown ConflictSeverity = "unknown"
)

// Severity is derived from the stable finding code. Keeping this policy in
// one place avoids disagreements between consumers and duplicate findings.
func(f Conflict) Severity() ConflictSeverity{
 switch f.Code{
 case "canonical_target_noindex","canonical_target_redirect_loop",
  "sitemap_noindex","sitemap_redirect_loop","sitemap_http_error":
  return SeverityCritical
 case "canonical_conflicting_targets","robots_index_conflict",
  "canonical_source_noindex","crawl_block_hides_noindex",
  "crawl_block_with_explicit_index","canonical_target_crawl_blocked",
  "canonical_target_redirect","canonical_target_redirect_limit",
  "sitemap_crawl_blocked","sitemap_noncanonical","sitemap_redirect",
  "sitemap_redirect_limit":
  return SeverityWarning
 case "robots_follow_conflict":
  return SeverityInfo
 default:
  return SeverityUnknown
 }
}

type ConflictSeveritySummary struct {
 Critical, Warning, Info, Unknown int
 Highest ConflictSeverity
}

// Counts are findings, not unique pages or affected search engines.
// Unknown codes remain visible and are never silently counted as clean.
func SummarizeConflictSeverity(findings []Conflict) ConflictSeveritySummary{
 out:=ConflictSeveritySummary{Highest:SeverityNone}
 for _,f:=range findings{
  switch f.Severity(){
  case SeverityCritical:out.Critical++
  case SeverityWarning:out.Warning++
  case SeverityInfo:out.Info++
  default:out.Unknown++
  }
 }
 switch{
 case out.Critical>0:out.Highest=SeverityCritical
 case out.Warning>0:out.Highest=SeverityWarning
 case out.Unknown>0:out.Highest=SeverityUnknown
 case out.Info>0:out.Highest=SeverityInfo
 }
 return out
}
