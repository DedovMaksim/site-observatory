package robots

import "testing"

func TestRuleMatching(t *testing.T){
 for _,tc:=range []struct{pattern,path string;want bool}{
  {"/private/","/private/a",true},
  {"/private/","/Private/a",false},
  {"/*.pdf$","/docs/a.pdf",true},
  {"/*.pdf$","/docs/a.pdf?q=1",false},
  {"/*?sort=*","/catalog?sort=price",true},
  {"/a%2Fb","/a/b",false},
  {"/a%2fb","/a%2Fb",true},
  {"/%7Euser","/~user",true},
  {"/чай","/%D1%87%D0%B0%D0%B9",true},
  {"/a%2Ab$","/axxb",false},
  {"/a%2Ab$","/a%2ab",true},
  {"/a%24$","/a%24",true},
  {"/","/",true},
  {"/a$","/ab",false},
 }{
  r,ok:=CompileRule(Rule{Pattern:tc.pattern})
  p,valid:=URLPathQuery("https://example.com"+tc.path)
  if !ok||!valid||r.Matches(p)!=tc.want{t.Fatalf("%q %q: compiled=%v valid=%v match=%v",tc.pattern,tc.path,ok,valid,r.Matches(p))}
 }
}

func TestRuleMatchingInvalid(t *testing.T){
 for _,p:=range []string{"","invalid","/a%ZZ","/a%"}{
  if _,ok:=CompileRule(Rule{Pattern:p});ok{t.Fatalf("accepted %q",p)}
 }
 for _,raw:=range []string{"ftp://example.com/a","/a","https://example.com/a?x=%ZZ"}{
  if _,ok:=URLPathQuery(raw);ok{t.Fatalf("accepted %q",raw)}
 }
 if p,ok:=URLPathQuery("https://example.com#fragment");!ok||p!="/"{t.Fatalf("root %q %v",p,ok)}
}
