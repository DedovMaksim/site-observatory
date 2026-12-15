package robots

import (
 "reflect"
 "strings"
 "testing"
)

func TestParseRulesGroups(t *testing.T){
 s:=ParseRules("\uFEFFUser-agent: Googlebot\r\nUser-agent: Yandex\r\n# comment\r\nDisallow: /Private*\r\nAllow: /Private/public$ # comment\r\nSitemap: https://example.com/sitemap.xml\r\nUser-agent: *\r\nDisallow: /\r\nUser-agent: googlebot\r\nDisallow: /other\r\n")
 if s.Incomplete||len(s.Groups)!=3{t.Fatalf("groups %+v",s)}
 want:=[]Rule{{Pattern:"/Private*"},{Allow:true,Pattern:"/Private/public$"},{Pattern:"/other"}}
 if got:=s.RulesFor("GOOGLEBOT");!reflect.DeepEqual(got,want){t.Fatalf("googlebot %+v",got)}
 if got:=s.RulesFor("yandex");!reflect.DeepEqual(got,want[:2]){t.Fatalf("yandex %+v",got)}
 if got:=s.RulesFor("otherbot");!reflect.DeepEqual(got,[]Rule{{Pattern:"/"}}){t.Fatalf("fallback %+v",got)}
}

func TestParseRulesEmptySpecificGroup(t *testing.T){
 s:=ParseRules("Disallow: /orphan\nUser-agent: Googlebot\nDisallow:\nUser-agent: *\nDisallow: /\n")
 if len(s.Groups)!=2||len(s.RulesFor("googlebot"))!=0||len(s.RulesFor("yandex"))!=1{t.Fatalf("unexpected %+v",s)}
}

func TestParseRulesUnknownRecords(t *testing.T){
 s:=ParseRules("User-agent: Googlebot\nSitemap: https://example.com/sitemap.xml\nUser-agent: Yandex\nDisallow: /a%23b?x=1\nAllow: invalid\n")
 if len(s.Groups)!=1||len(s.RulesFor("googlebot"))!=1||len(s.RulesFor("yandex"))!=1||s.Groups[0].Rules[0].Pattern!="/a%23b?x=1"{t.Fatalf("unexpected %+v",s)}
}
func TestParseRulesBounds(t *testing.T){
 for _,raw:=range []string{strings.Repeat("x",(512<<10)+1),string([]byte{255})}{
  if s:=ParseRules(raw);!s.Incomplete||len(s.Groups)!=0{t.Fatalf("invalid input accepted")}
 }
}

func TestParseRulesHTMLResponse(t *testing.T){
 for _,source:=range []string{"<!doctype html><html>error</html>"," \n<html>login</html>"}{
  if got:=ParseRules(source).Evaluator("googlebot").Evaluate("https://example.com/");got.Status!="unknown"||!got.Incomplete{t.Fatalf("HTML response %+v",got)}
 }
}
