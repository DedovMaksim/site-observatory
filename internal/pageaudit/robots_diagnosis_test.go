package pageaudit

import (
 "net/http"
 "testing"
)

func TestDiagnoseRobotsSourcesAndConflicts(t *testing.T){
 m:=ParseSEO("<meta name='robots' content='index, follow'><meta name='yandex' content='noindex'>",http.Header{"X-Robots-Tag":[]string{"googlebot: noindex, nofollow","yandex: noindex"}})
 d:=DiagnoseRobots(m,true,true,true)
 if d.All.IndexStatus!="allowed"||d.All.IndexConflict||d.All.IndexRestrictionSource!=""{t.Fatalf("global %+v",d.All)}
 if d.Googlebot.IndexStatus!="blocked"||d.Googlebot.FollowStatus!="blocked"||!d.Googlebot.IndexConflict||!d.Googlebot.FollowConflict||!d.Googlebot.HTMLHTTPIndexConflict||!d.Googlebot.HTMLHTTPFollowConflict||d.Googlebot.IndexRestrictionSource!="http"{t.Fatalf("googlebot %+v",d.Googlebot)}
 if d.Yandex.IndexStatus!="blocked"||d.Yandex.IndexRestrictionSource!="both"||d.Yandex.FollowStatus!="allowed"{t.Fatalf("yandex %+v",d.Yandex)}
}

func TestDiagnoseRobotsUnknownAndNonHTML(t *testing.T){
 m:=ParseSEO("<meta name='robots' content='none'>",nil)
 d:=DiagnoseRobots(m,true,false,true)
 if d.All.IndexStatus!="unknown"||d.All.Combined.Noindex||!d.Incomplete{t.Fatalf("unknown %+v",d)}
 d=DiagnoseRobots(m,false,false,true)
 if d.All.IndexStatus!="unspecified"||d.Incomplete||d.All.Combined.Noindex{t.Fatalf("non HTML %+v",d)}
 d=DiagnoseRobots(ParseSEO("",http.Header{"X-Robots-Tag":[]string{"noindex"}}),false,false,true)
 if d.All.IndexStatus!="blocked"||d.Googlebot.IndexStatus!="blocked"||d.Yandex.IndexStatus!="blocked"||d.All.IndexRestrictionSource!="http"{t.Fatalf("header %+v",d)}
 d=DiagnoseRobots(SEO{},true,true,false)
 if d.All.IndexStatus!="unknown"||!d.Incomplete{t.Fatalf("unknown header %+v",d)}
}

func TestDiagnoseRobotsOutsideHead(t *testing.T){
 d:=DiagnoseRobots(ParseSEO("<html><head><meta name='robots' content='index'></head><body><meta name='googlebot' content='noindex'></body></html>",nil),true,true,true)
 if d.All.IndexStatus!="allowed"||d.Googlebot.IndexStatus!="unknown"||!d.Googlebot.OutsideHead.Noindex||d.Googlebot.Combined.Noindex||d.Yandex.IndexStatus!="allowed"||!d.Incomplete{t.Fatalf("outside head %+v",d)}
}

func TestDiagnoseRobotsRestrictionSurvivesIncomplete(t *testing.T){
 d:=DiagnoseRobots(ParseSEO("",http.Header{"X-Robots-Tag":[]string{"noindex, unavailable_after: Wed, 03 Dec 2026 12:00:00 GMT"}}),false,false,true)
 if !d.Incomplete||d.All.IndexStatus!="blocked"||d.All.FollowStatus!="unknown"{t.Fatalf("incomplete %+v",d)}
}
