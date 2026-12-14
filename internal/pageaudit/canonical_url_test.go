package pageaudit

import "testing"

func TestResolveCanonical(t *testing.T){
 for _,tc:=range []struct{href,base,want string; relative,fragment bool}{
  {"HTTPS://EXAMPLE.COM:443","", "https://example.com/",false,false},
  {"../Item/","", "https://example.com/Item/",true,false},
  {"item","/catalog/", "https://example.com/catalog/item",true,false},
  {"//OTHER.example:443/a","", "https://other.example/a",true,false},
  {"?b=2&a=1","", "https://example.com/dir/page?b=2&a=1",true,false},
  {"/A%2fb#part","", "https://example.com/A%2Fb",true,true},
  {"http://example.com:80/a","", "http://example.com/a",false,false},
  {"https://example.com/a","javascript:bad", "https://example.com/a",false,false},
  {"/a#","", "https://example.com/a",true,true},
 }{
  got,err:=ResolveCanonical("https://example.com/dir/page",tc.base,tc.href)
  if err!=nil||got.URL!=tc.want||got.Relative!=tc.relative||got.Fragment!=tc.fragment{t.Fatalf("%q: %+v %v",tc.href,got,err)}
 }
}

func TestCanonicalDistinctURLs(t *testing.T){
 for _,pair:=range [][2]string{
  {"https://example.com/A","https://example.com/a"},
  {"https://example.com/a","https://example.com/a/"},
  {"http://example.com/a","https://example.com/a"},
  {"https://example.com/a?x=1&y=2","https://example.com/a?y=2&x=1"},
  {"https://example.com/a%2Fb","https://example.com/a/b"},
  {"https://example.com/a","https://example.com/a?"},
  {"https://example.com:8443/a","https://example.com/a"},
 }{
  a,e:=NormalizePageURL(pair[0]);b,f:=NormalizePageURL(pair[1])
  if e!=nil||f!=nil||a.URL==b.URL{t.Fatalf("collapsed distinct URLs: %v",pair)}
 }
}

func TestCanonicalInvalid(t *testing.T){
 for _,href:=range []string{"","javascript:alert(1)","ftp://example.com/a","https://","https://user:pass@example.com/","https://example.com:99999/","/bad%ZZ","/a b","/a\\b","https://example.com:/"}{
  if _,err:=ResolveCanonical("https://example.com/a","",href);err==nil{t.Fatalf("accepted %q",href)}
 }
 if _,err:=ResolveCanonical("https://example.com/a","javascript:bad","relative");err==nil{t.Fatal("accepted invalid base")}
}

func TestCanonicalHeaderAndHTMLBaseDiffer(t *testing.T){
 a,e:=ResolveCanonical("https://example.com/dir/page","/base/","item")
 b,f:=ResolveCanonical("https://example.com/dir/page","","item")
 if e!=nil||f!=nil||a.URL!="https://example.com/base/item"||b.URL!="https://example.com/dir/item"{t.Fatalf("%+v %+v",a,b)}
}

func TestCanonicalInvalidQueryEscape(t *testing.T){
 for _,raw:=range []string{"https://example.com/a?x=%ZZ","https://example.com/a?x=%","https://example.com/a?x=%2"}{
  if _,err:=NormalizePageURL(raw);err==nil{t.Fatalf("accepted malformed query %q",raw)}
  if _,err:=ResolveCanonical("https://example.com/a","",raw);err==nil{t.Fatalf("accepted malformed canonical %q",raw)}
 }
}
