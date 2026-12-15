package pageaudit

// PotentialIndexStatus describes the observed technical eligibility of a URL,
// not its presence in a search engine index.
type PotentialIndexStatus string

const (
 PotentialIndexable PotentialIndexStatus = "indexable"
 PotentialNoindex PotentialIndexStatus = "noindex"
 PotentialCrawlBlocked PotentialIndexStatus = "crawl_blocked"
 PotentialNoncanonical PotentialIndexStatus = "noncanonical"
 PotentialRedirect PotentialIndexStatus = "redirect"
 PotentialUnavailable PotentialIndexStatus = "unavailable"
 PotentialUnknown PotentialIndexStatus = "unknown"
)

type PotentialIndexDecision struct {
 Status PotentialIndexStatus
 Reasons []string
 Incomplete bool
}

type PotentialIndexability struct {
 All, Googlebot, Yandex PotentialIndexDecision
}

// AnalyzePotentialIndexability classifies each crawler independently using
// source URL evidence. Generic rules are not substituted for named crawlers.
// A positive result requires a direct successful response, known redirect
// state, complete applicable directives and confirmed crawl permission.
func AnalyzePotentialIndexability(in ConflictInput) PotentialIndexability {
 var all,google,yandex *RobotsScopeDiagnosis
 if in.Robots!=nil{
  all=&in.Robots.All
  google=&in.Robots.Googlebot
  yandex=&in.Robots.Yandex
 }
 return PotentialIndexability{
  All:potentialDecision(in,in.Crawl.All,all),
  Googlebot:potentialDecision(in,in.Crawl.Googlebot,google),
  Yandex:potentialDecision(in,in.Crawl.Yandex,yandex),
 }
}

func potentialDecision(in ConflictInput,crawl CrawlSignal,rules *RobotsScopeDiagnosis) PotentialIndexDecision{
 d:=PotentialIndexDecision{Status:PotentialUnknown,Reasons:[]string{}}
 add:=func(reason string){d.Reasons=append(d.Reasons,reason)}
 source,se:=NormalizePageURL(in.URL)
 final,fe:=NormalizePageURL(in.ResponseURL)
 same:=se==nil&&fe==nil&&source.URL==final.URL
 own:=in.ResponseKnown&&same&&!in.Redirected&&in.HTTPStatus>=200&&in.HTTPStatus<300
 crawlKnown:=!crawl.Incomplete&&(crawl.Status=="allowed"||crawl.Status=="blocked")
 blocked:=crawlKnown&&crawl.Status=="blocked"
 noindex:=own&&rules!=nil&&rules.Combined.Noindex
 robotsKnown:=own&&rules!=nil&&!rules.Incomplete&&(rules.IndexStatus=="allowed"||rules.IndexStatus=="unspecified"||rules.IndexStatus=="blocked")
 canonicalKnown:=false
 other:=false
 if own&&in.Canonical!=nil&&!in.Canonical.Incomplete{
  switch in.Canonical.Status{
  case CanonicalMissing:canonicalKnown=true
  case CanonicalSelf,CanonicalOther:
   target,e:=NormalizePageURL(in.Canonical.Target)
   if e==nil{
    other=in.Canonical.Status==CanonicalOther&&target.URL!=source.URL
    canonicalKnown=other||in.Canonical.Status==CanonicalSelf&&target.URL==source.URL
   }
  }
 }
 d.Incomplete=!own||!in.RedirectKnown||!crawlKnown||!robotsKnown||!canonicalKnown
 if in.RedirectKnown&&in.RedirectLoop{add("redirect_loop")}
 if in.RedirectKnown&&in.RedirectLimit{add("redirect_limit")}
 if in.RedirectKnown&&in.Redirected{add("redirect_observed")}
 if in.ResponseKnown&&in.HTTPStatus>=400&&in.HTTPStatus<=599{add("http_error")}
 if blocked{add("crawl_blocked")}
 if noindex{add("noindex")}
 if other{add("canonical_other")}
 if !own{add("direct_response_unknown")}
 if !in.RedirectKnown{add("redirect_unknown")}
 if !crawlKnown{add("crawl_unknown")}
 if !robotsKnown{add("robots_unknown")}
 if !canonicalKnown{add("canonical_unknown")}
 switch{
 case in.RedirectKnown&&in.RedirectLoop:
  d.Status=PotentialUnavailable
 case in.ResponseKnown&&in.HTTPStatus>=400&&in.HTTPStatus<=599:
  d.Status=PotentialUnavailable
 case in.RedirectKnown&&(in.Redirected||in.RedirectLimit):
  d.Status=PotentialRedirect
 case blocked:
  d.Status=PotentialCrawlBlocked
 case noindex:
  d.Status=PotentialNoindex
 case other:
  d.Status=PotentialNoncanonical
 case !d.Incomplete:
  d.Status=PotentialIndexable
 }
 return d
}
