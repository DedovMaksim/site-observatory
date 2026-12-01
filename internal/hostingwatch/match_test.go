package hostingwatch
import("testing";"example.com/site-observatory/internal/storage")
func TestMatchDomains(t *testing.T){
 monitors:=[]storage.Monitor{
 {ID:1,URL:"https://WWW.Example.com/a"},
 {ID:2,URL:"https://example.com:443"},
 {ID:3,URL:"https://sub.example.com"},
 {ID:4,URL:"https://example.com.evil.org"},
 {ID:5,URL:"https://another.org"},
 {ID:6,URL:"https://example.com@evil.org"},
 }
 got:=MatchDomains([]string{"example.com.","EXAMPLE.COM","www.another.org"},monitors)
 if len(got)!=3||got[0].ID!=1||got[1].ID!=2||got[2].ID!=5{t.Fatalf("%+v",got)}
}
