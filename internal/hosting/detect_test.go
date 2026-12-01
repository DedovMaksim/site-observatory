package hosting

import (
	"context"
	"net"
	"testing"
)

func TestNameserverSuggestions(t *testing.T){
	for _,tc:=range []struct{names []string; provider,dns string}{
		{[]string{"NS1.Beget.COM.","ns2.beget.pro"},"beget","beget"},
		{[]string{"alice.ns.cloudflare.com.","bob.ns.cloudflare.com."},"","cloudflare"},
		{[]string{"ns1.beget.com.evil.example"},"",""},
		{[]string{"ns1.beget.com","ns.example.org"},"",""},
		{nil,"",""},
	}{
		got:=FromNameservers(tc.names)
		if got.Provider!=tc.provider || got.DNSProvider!=tc.dns {t.Fatalf("%v: %+v",tc.names,got)}
	}
}

type fakeResolver struct { calls []string }
func (r *fakeResolver) LookupNS(_ context.Context,host string)([]*net.NS,error){
	r.calls=append(r.calls,host)
	if host=="example.com." {return []*net.NS{{Host:"ns1.beget.com."},{Host:"ns2.beget.com."}},nil}
	return nil,&net.DNSError{IsNotFound:true}
}
func TestDetect(t *testing.T){
	r:=&fakeResolver{}
	got,err:=Detect(context.Background(),"https://www.example.com/path",r)
	if err!=nil || got.Provider!="beget" || len(r.calls)!=2 {t.Fatalf("%+v %v %v",got,err,r.calls)}
	got,err=Detect(context.Background(),"https://192.0.2.1",r)
	if err!=nil || got.Provider!="" || len(r.calls)!=2 {t.Fatal("IP must not trigger DNS discovery")}
	if _,err=Detect(context.Background(),"ftp://example.com",r);err==nil{t.Fatal("invalid scheme accepted")}
}
