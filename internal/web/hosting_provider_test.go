package web

import "testing"

func TestResolveHostingProvider(t *testing.T){
 for _,tc:=range []struct{value,custom,want string;ok bool}{
 {"beget","","beget",true},
 {" SpaceWeb ","ignored","spaceweb",true},
 {"reg.ru","","reg.ru",true},
 {"timeweb","","timeweb",true},
 {"firstvds","","firstvds",true},
 {"machost","","machost",true},
 {"hostland","","hostland",true},
 {"other"," Custom Hosting ","custom hosting",true},
 {"other","","",false},
 {"unknown","","",false},
 {"","","",false},
 }{
  got,e:=resolveHostingProvider(tc.value,tc.custom)
  if (e==nil)!=tc.ok||got!=tc.want{t.Fatalf("%q/%q: got %q, err=%v",tc.value,tc.custom,got,e)}
 }
}
