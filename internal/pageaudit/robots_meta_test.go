package pageaudit

import (
 "net/http"
 "testing"
)

func TestMetaRobotsScopes(t *testing.T){
 body:=`<html><head>
 <meta NAME="ROBOTS" content="INDEX, FOLLOW">
 <meta name="googlebot" content="NOINDEX">
 <meta name="googlebot" content="nofollow">
 <meta name="yandex" content="all">
 <meta name="yandexbot" content="none">
 <meta name="bingbot" content="none">
 <meta name="robots">
 <!-- <meta name="robots" content="noindex"> -->
 <script>let a='<meta name="robots" content="none">';</script>
 <template><meta name="robots" content="none"></template>
 </head><body><meta name="robots" content="noindex"></body></html>`
 got:=ParseSEO(body,http.Header{"X-Robots-Tag":[]string{"noindex"}})
 r:=got.MetaRobots
 if r.Count!=7||r.OutsideHead!=1||r.Empty!=1||r.Incomplete||!r.All.Index||!r.All.Follow||r.All.Noindex||!r.Googlebot.Noindex||!r.Googlebot.Nofollow||!r.Yandex.Index||!r.Yandex.Noindex||!r.OutsideAll.Noindex||!got.HeaderRobots.All.Noindex{t.Fatalf("unexpected %+v",got)}
}
func TestMetaRobotsDateAndScope(t *testing.T){
 got:=ParseSEO("<meta name='robots' content='follow, unavailable_after: Wed, 03 Dec 2026 12:00:00 GMT, noindex'><meta name='googlebot' content='max-snippet: 20, noindex'><meta name='yandex' content='googlebot: noindex, follow'>",nil).MetaRobots
 if !got.Incomplete||!got.All.Follow||got.All.Noindex||!got.Googlebot.Noindex||got.Yandex.Noindex||!got.Yandex.Follow{t.Fatalf("unexpected %+v",got)}
}
func TestMetaRobotsAbsent(t *testing.T){
 got:=ParseSEO("<title>Example</title>",nil).MetaRobots
 if got!=(MetaRobotsResult{}){t.Fatalf("unexpected %+v",got)}
}

func TestMetaRobotsExactTokens(t *testing.T){
 got:=ParseSEO("<meta name='robots' content='x-noindex, noindexing, follow'><meta name='googlebot' content='max-snippet: noindex, index'>",nil).MetaRobots
 if got.All.Noindex||!got.All.Follow||got.Googlebot.Noindex||!got.Googlebot.Index{t.Fatalf("unexpected %+v",got)}
}
