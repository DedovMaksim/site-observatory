// Package hosting provides advisory hosting-provider detection and billing adapters.
package hosting

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strings"
	"time"
)

type Suggestion struct {
	Provider string
	Evidence string
	DNSProvider string
}

// Nameservers indicate DNS hosting, not necessarily the origin web server.
// Mixed or unrecognized delegations are deliberately inconclusive.
func FromNameservers(names []string) Suggestion {
	if len(names)==0 { return Suggestion{} }
	beget,cloudflare:=0,0
	for _,name:=range names {
		name=strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name),"."))
		switch name {
		case "ns1.beget.com","ns2.beget.com","ns1.beget.pro","ns2.beget.pro":
			beget++
		default:
			if strings.HasSuffix(name,".ns.cloudflare.com"){cloudflare++}
		}
	}
	if beget==len(names){return Suggestion{Provider:"beget",DNSProvider:"beget",Evidence:"beget_nameservers"}}
	if cloudflare==len(names){return Suggestion{DNSProvider:"cloudflare",Evidence:"cloudflare_nameservers"}}
	return Suggestion{}
}

type NSResolver interface {
	LookupNS(context.Context,string)([]*net.NS,error)
}

// Detect performs DNS-only discovery on demand. It never writes account bindings.
// Parent labels are checked to support www and delegated subdomains.
func Detect(ctx context.Context, rawURL string, resolver NSResolver)(Suggestion,error) {
	u,err:=url.Parse(rawURL)
	if err!=nil || u.Hostname()=="" || u.User!=nil || (u.Scheme!="http" && u.Scheme!="https"){
		return Suggestion{},errors.New("invalid monitor URL")
	}
	host:=strings.ToLower(strings.TrimSuffix(u.Hostname(),"."))
	if net.ParseIP(host)!=nil || !strings.Contains(host,".") {return Suggestion{},nil}
	if resolver==nil {resolver=net.DefaultResolver}
	ctx,cancel:=context.WithTimeout(ctx,5*time.Second)
	defer cancel()
	for i:=0;i<8 && strings.Contains(host,".");i++ {
		ns,e:=resolver.LookupNS(ctx,host+".")
		if e!=nil {
			if ctx.Err()!=nil{return Suggestion{},ctx.Err()}
			var dnsErr *net.DNSError
			if !errors.As(e,&dnsErr)||!dnsErr.IsNotFound{return Suggestion{},e}
		} else if len(ns)>0 {
			names:=make([]string,0,len(ns))
			for _,n:=range ns {if n!=nil {names=append(names,n.Host)}}
			return FromNameservers(names),nil
		}
		host=host[strings.IndexByte(host,'.')+1:]
	}
	return Suggestion{},nil
}
