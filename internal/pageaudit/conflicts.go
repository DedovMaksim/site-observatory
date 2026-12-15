package pageaudit

// ConflictScope identifies the affected crawler, not a search engine verdict.
type ConflictScope string

const (
 ScopePage ConflictScope = "page"
 ScopeAll ConflictScope = "all"
 ScopeGooglebot ConflictScope = "googlebot"
 ScopeYandex ConflictScope = "yandex"
)

// Conflict is an observed inconsistency between independent signals.
// Codes are stable identifiers for future API and UI consumers.
type Conflict struct {
 Code string
 Scope ConflictScope
 URL string
 RelatedURL string
}

// CrawlSignal distinguishes unknown observations from allowed or blocked access.
type CrawlSignal struct {
 Status string
 Incomplete bool
}
type CrawlSignals struct {
 All, Googlebot, Yandex CrawlSignal
}

// ConflictTarget is evidence about the declared canonical target. Its robots
// directives must belong to that URL, not a response reached after redirect.
type ConflictTarget struct {
 URL string
 HTTPKnown bool
 HTTPStatus int
 RedirectKnown bool
 Redirect bool
 RedirectLoop bool
 RedirectLimit bool
 Robots *RobotsDiagnosis
 Crawl CrawlSignals
}

type ConflictInput struct {
 URL string
 ResponseURL string
 ResponseKnown bool
 FetchFailed bool
 HTTPStatus int
 InSitemap bool
 Canonical *CanonicalDiagnosis
 Robots *RobotsDiagnosis
 Crawl CrawlSignals
 Target *ConflictTarget
 RedirectKnown bool
 Redirected bool
 RedirectLoop bool
 RedirectLimit bool
 RedirectMalformed bool
}

// ConflictAnalysis reports only supported findings. Missing evidence is not
// equivalent to a clean page. It does not predict actual search indexing.
type ConflictAnalysis struct {
 Findings []Conflict
 Incomplete bool
 Severity ConflictSeveritySummary
}

type conflictContext struct {
 input ConflictInput
 result ConflictAnalysis
 ownResponse bool
}

func AnalyzeConflicts(in ConflictInput) ConflictAnalysis {
 c:=conflictContext{input:in,result:ConflictAnalysis{Findings:[]Conflict{}}}
 source,se:=NormalizePageURL(in.URL)
 response,re:=NormalizePageURL(in.ResponseURL)
 c.ownResponse=in.ResponseKnown&&!in.FetchFailed&&!in.Redirected&&!in.RedirectLoop&&!in.RedirectLimit&&!in.RedirectMalformed&&in.HTTPStatus>=200&&in.HTTPStatus<300&&in.HTTPStatus!=204&&in.HTTPStatus!=205&&in.HTTPStatus!=206&&se==nil&&re==nil&&source.URL==response.URL
 c.result.Incomplete=!c.ownResponse||in.Canonical==nil||in.Robots==nil||!in.RedirectKnown
 if in.Canonical!=nil&&in.Canonical.Incomplete{c.result.Incomplete=true}
 if in.Robots!=nil&&in.Robots.Incomplete{c.result.Incomplete=true}
 for _,v:=range []CrawlSignal{in.Crawl.All,in.Crawl.Googlebot,in.Crawl.Yandex}{
  if v.Incomplete||(v.Status!="allowed"&&v.Status!="blocked"){c.result.Incomplete=true}
 }
 if in.Canonical!=nil&&in.Canonical.Status==CanonicalOther&&in.Target==nil{c.result.Incomplete=true}
 c.analyzeDeclarations()
 c.analyzeCanonicalNoindex()
 c.analyzeCrawlDirectives()
 c.analyzeCanonicalRedirects()
 c.analyzeSitemap()
 c.result.Severity=SummarizeConflictSeverity(c.result.Findings)
 return c.result
}

// add keeps one finding per code, scope and related URL, in rule order.
func(c *conflictContext) add(code string,scope ConflictScope,related string){
 f:=Conflict{Code:code,Scope:scope,URL:c.input.URL,RelatedURL:related}
 for _,prior:=range c.result.Findings{if prior==f{return}}
 c.result.Findings=append(c.result.Findings,f)
}

// The first rules reuse already observed contradictions. Cross-signal rules
// are added separately; response-level evidence is never assigned to the
// original URL when it was obtained after a redirect.
func(c *conflictContext) analyzeDeclarations(){
 if !c.ownResponse{return}
 in:=c.input
 if in.Canonical!=nil&&in.Canonical.Status==CanonicalConflict{
  c.add("canonical_conflicting_targets",ScopePage,"")
 }
 if in.Robots==nil{return}
 for _,v:=range []struct{scope ConflictScope; rules RobotsScopeDiagnosis}{
  {ScopeAll,in.Robots.All},{ScopeGooglebot,in.Robots.Googlebot},{ScopeYandex,in.Robots.Yandex},
 }{
  if v.rules.IndexConflict{c.add("robots_index_conflict",v.scope,"")}
  if v.rules.FollowConflict{c.add("robots_follow_conflict",v.scope,"")}
 }
}
