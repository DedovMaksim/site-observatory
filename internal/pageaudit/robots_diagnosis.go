package pageaudit

// RobotsScopeDiagnosis retains explicit rules from each source. A restriction
// takes precedence over an explicit permission in this conservative diagnostic.
// It does not claim that a search engine has actually indexed the resource.
type RobotsScopeDiagnosis struct {
 HTML, HTTP, OutsideHead, Combined RobotsRules
 IndexConflict, FollowConflict bool
 HTMLHTTPIndexConflict, HTMLHTTPFollowConflict bool
 IndexStatus, FollowStatus string
 IndexRestrictionSource, FollowRestrictionSource string
 Incomplete bool
}

type RobotsDiagnosis struct {
 All, Googlebot, Yandex RobotsScopeDiagnosis
 HTMLKnown, HeaderKnown bool
 HTMLCount, OutsideHeadCount, EmptyCount int
 HeaderPresent bool
 Incomplete bool
}

func restrictionSource(html,header bool)string{
 switch {
 case html&&header:return "both"
 case html:return "html"
 case header:return "http"
 default:return ""
 }
}

func directiveStatus(allow,deny,incomplete bool)string{
 switch{
 case deny:return "blocked"
 case incomplete:return "unknown"
 case allow:return "allowed"
 default:return "unspecified"
 }
}

func diagnoseRobotsScope(html,header,outside RobotsRules,incomplete bool)RobotsScopeDiagnosis{
 combined:=html.Merge(header)
 incomplete=incomplete||outside.Noindex||outside.Nofollow||outside.Index||outside.Follow
 return RobotsScopeDiagnosis{
  HTML:html,HTTP:header,OutsideHead:outside,Combined:combined,
  IndexConflict:combined.Index&&combined.Noindex,
  FollowConflict:combined.Follow&&combined.Nofollow,
  HTMLHTTPIndexConflict:html.Index&&header.Noindex||html.Noindex&&header.Index,
  HTMLHTTPFollowConflict:html.Follow&&header.Nofollow||html.Nofollow&&header.Follow,
  IndexStatus:directiveStatus(combined.Index,combined.Noindex,incomplete),
  FollowStatus:directiveStatus(combined.Follow,combined.Nofollow,incomplete),
  IndexRestrictionSource:restrictionSource(html.Noindex,header.Noindex),
  FollowRestrictionSource:restrictionSource(html.Nofollow,header.Nofollow),
  Incomplete:incomplete,
 }
}

// DiagnoseRobots combines global and crawler-specific declarations while
// preserving their source. htmlApplicable is false for non-HTML resources;
// htmlKnown is true only when their HTML was successfully observed.
// A successful response is required for callers to set headerKnown.
func DiagnoseRobots(meta SEO,htmlApplicable,htmlKnown,headerKnown bool)RobotsDiagnosis{
 m,h:=meta.MetaRobots,meta.HeaderRobots
 if !htmlApplicable||!htmlKnown{m=MetaRobotsResult{}}
 if !headerKnown{h=HeaderRobots{}}
 incomplete:=htmlApplicable&&!htmlKnown||!headerKnown||m.Incomplete||h.Incomplete
 d:=RobotsDiagnosis{
  HTMLKnown:htmlApplicable&&htmlKnown,HeaderKnown:headerKnown,
  HTMLCount:m.Count,OutsideHeadCount:m.OutsideHead,EmptyCount:m.Empty,
  HeaderPresent:h.Present,
 }
 d.All=diagnoseRobotsScope(m.All,h.All,m.OutsideAll,incomplete)
 d.Googlebot=diagnoseRobotsScope(m.All.Merge(m.Googlebot),h.All.Merge(h.Googlebot),m.OutsideAll.Merge(m.OutsideGooglebot),incomplete)
 d.Yandex=diagnoseRobotsScope(m.All.Merge(m.Yandex),h.All.Merge(h.Yandex),m.OutsideAll.Merge(m.OutsideYandex),incomplete)
 d.Incomplete=d.All.Incomplete||d.Googlebot.Incomplete||d.Yandex.Incomplete
 return d
}
