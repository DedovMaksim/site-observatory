package pageaudit

import (
 "net/http"
 "testing"
)

func TestHeaderRobotsScopes(t *testing.T){
 h:=http.Header{"X-Robots-Tag":[]string{"Googlebot: noindex, nofollow","Yandex: index, follow","bingbot: none","max-snippet: 20, follow"}}
 got:=ParseHeaderRobots(h)
 if !got.Present||got.Incomplete||got.All.Noindex||!got.All.Follow||!got.Googlebot.Noindex||!got.Googlebot.Nofollow||got.Yandex.Noindex||!got.Yandex.Index||!got.Yandex.Follow{t.Fatalf("unexpected %+v",got)}
}
func TestHeaderRobotsAliasesAndConflicts(t *testing.T){
 got:=ParseHeaderRobots(http.Header{"X-Robots-Tag":[]string{"all, none","googlebot: index"}})
 if !got.All.Index||!got.All.Noindex||!got.All.Follow||!got.All.Nofollow||!got.Googlebot.Merge(got.All).Noindex{t.Fatalf("unexpected %+v",got)}
}
func TestHeaderRobotsDateAndAbsent(t *testing.T){
 got:=ParseHeaderRobots(http.Header{"X-Robots-Tag":[]string{"unavailable_after: Wed, 03 Dec 2026 12:00:00 GMT, noindex","yandex: noindex"}})
 if !got.Incomplete||got.All.Noindex||!got.Yandex.Noindex{t.Fatalf("unexpected %+v",got)}
 if got:=ParseHeaderRobots(nil);got.Present||got.Incomplete{t.Fatalf("unexpected %+v",got)}
}

func TestHeaderRobotsScopedParametersAndExactTokens(t *testing.T){
 got:=ParseHeaderRobots(http.Header{"X-Robots-Tag":[]string{
  "googlebot: max-snippet: 20, noindex",
  "yandex: max-video-preview: noindex, follow",
  "googlebot-image: none",
  "x-noindex, noindexing",
 }})
 if got.Incomplete||got.All.Noindex||!got.Googlebot.Noindex||got.Googlebot.Nofollow||got.Yandex.Noindex||!got.Yandex.Follow{t.Fatalf("unexpected %+v",got)}
 got=ParseHeaderRobots(http.Header{"X-Robots-Tag":[]string{"googlebot: unavailable_after : Wed, 03 Dec 2026 12:00:00 GMT, noindex","yandex: noindex"}})
 if !got.Incomplete||got.Googlebot.Noindex||!got.Yandex.Noindex{t.Fatalf("unexpected %+v",got)}
}
