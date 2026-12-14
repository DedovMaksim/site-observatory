package pageaudit

import "strings"

type CanonicalStatus string

const (
 CanonicalUnknown CanonicalStatus = "unknown"
 CanonicalMissing CanonicalStatus = "missing"
 CanonicalSelf CanonicalStatus = "self"
 CanonicalOther CanonicalStatus = "other"
 CanonicalInvalid CanonicalStatus = "invalid"
 CanonicalConflict CanonicalStatus = "conflict"
)

// CanonicalDiagnosis describes declarations, not search-engine canonical selection.
// Target is populated only when the effective declaration is unambiguous.
type CanonicalDiagnosis struct {
 Status CanonicalStatus
 Target string
 HTMLCount, HeaderCount, OutsideHead int
 Empty, Invalid, Relative, External, HTTPDowngrade, Fragment, Anchored int
 Multiple, Duplicate, HTMLHTTPConflict, Incomplete bool
}

// DiagnoseCanonical is a pure analysis of a fetched response. The caller must
// establish that the response was successfully obtained and supply its final URL.
// htmlKnown distinguishes a successfully parsed HTML document from other media
// or incomplete HTML. For non-HTML responses, only header declarations apply;
// absence of a header is deliberately not reported as missing.
func DiagnoseCanonical(responseURL string, meta SEO, htmlKnown bool) CanonicalDiagnosis {
 d:=CanonicalDiagnosis{Status:CanonicalUnknown,HeaderCount:meta.HeaderCanonicals.Count}
 page,err:=NormalizePageURL(responseURL)
 if err!=nil {d.Incomplete=true;return d}
 d.Incomplete=meta.HeaderCanonicals.Malformed||meta.HeaderCanonicals.Truncated
 targets:=map[string]bool{}
 htmlTargets:=map[string]bool{}
 headerTargets:=map[string]bool{}
 add:=func(href,base string,oversized,anchored bool,source map[string]bool){
  if anchored {d.Anchored++;d.Incomplete=true;return}
  if oversized {d.Invalid++;d.Incomplete=true;return}
  if strings.TrimSpace(href)=="" {d.Empty++;return}
  u,e:=ResolveCanonical(responseURL,base,href)
  if e!=nil {d.Invalid++;return}
  if u.Relative {d.Relative++}
  if u.Host!=page.Host {d.External++}
  if page.Scheme=="https"&&u.Scheme=="http" {d.HTTPDowngrade++}
  if u.Fragment {d.Fragment++}
  if targets[u.URL] {d.Duplicate=true}
  targets[u.URL]=true
  source[u.URL]=true
 }
 if htmlKnown {
  d.HTMLCount=meta.HTMLCanonicalCount
  d.OutsideHead=meta.HTMLCanonicalOutsideHead
  d.Incomplete=d.Incomplete||meta.HTMLCanonicalsTruncated
  for _,link:=range meta.HTMLCanonicals {add(link.Href,meta.HTMLBaseHref,link.Oversized,false,htmlTargets)}
 }
 for _,link:=range meta.HeaderCanonicals.Links {add(link.Href,"",link.Oversized,link.Anchored,headerTargets)}
 d.Multiple=d.HTMLCount+d.HeaderCount>1
 if len(htmlTargets)>0&&len(headerTargets)>0 {
  for h:=range htmlTargets {for x:=range headerTargets {if h!=x {d.HTMLHTTPConflict=true}}}
 }
 switch {
 case len(targets)>1:
  d.Status=CanonicalConflict
 case d.Incomplete:
  d.Status=CanonicalUnknown
 case d.Invalid>0||d.Empty>0:
  d.Status=CanonicalInvalid
 case len(targets)==1:
  for target:=range targets {d.Target=target}
  if d.Target==page.URL {d.Status=CanonicalSelf}else{d.Status=CanonicalOther}
 case htmlKnown:
  d.Status=CanonicalMissing
 }
 return d
}
