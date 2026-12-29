package pageaudit

import (
 "strings"

 "golang.org/x/net/html"
)

// Keep the collection bounded even on pages with huge navigation menus.
// The limits apply to distinct destination URLs, not anchor occurrences.
const (
 MaxPageLinks = 200
 MaxLinkURLBytes = 2048
 MaxLinkAnchorBytes = 256
 MaxPageLinkBytes = 32 << 10
)

type DiscoveredLink struct {
 URL, Anchor string
 Internal bool
}

type LinkSnapshot struct {
 ResponseURL string
 Links []DiscoveredLink
 Truncated bool
}

// collectPageLinks reuses the already parsed HTML document. It never makes
// network requests. Only navigational HTML links are included.
func collectPageLinks(doc *html.Node, siteURL, responseURL, baseHref string) *LinkSnapshot {
 site, err := NormalizePageURL(siteURL)
 if err != nil { return nil }
 page, err := NormalizePageURL(responseURL)
 if err != nil { return nil }
 out := &LinkSnapshot{ResponseURL: page.URL, Links: []DiscoveredLink{}}
 seen := make(map[string]int)
 used := 0
 var visit func(*html.Node)
 visit = func(n *html.Node) {
  if n.Type == html.ElementNode {
   if n.Namespace != "" { return }
   switch n.Data {
   case "template", "noscript", "script", "style":
    return
   case "a", "area":
    href := nodeAttr(n, "href")
    if href != "" {
     target, err := ResolveCanonical(responseURL, baseHref, href)
     if err == nil && !(strings.HasPrefix(href, "#") && target.URL == page.URL) {
      anchor := ""
      if n.Data == "area" { anchor = nodeAttr(n, "alt") } else { anchor = headingText(n) }
      anchor = limitText(strings.Join(strings.Fields(anchor), " "), MaxLinkAnchorBytes)
      if i, ok := seen[target.URL]; ok {
       if out.Links[i].Anchor == "" && anchor != "" && used+len(anchor) <= MaxPageLinkBytes {
        out.Links[i].Anchor = anchor
        used += len(anchor)
       }
      } else if len(target.URL) > MaxLinkURLBytes || len(out.Links) >= MaxPageLinks || used+len(target.URL)+len(anchor) > MaxPageLinkBytes {
       out.Truncated = true
      } else {
       seen[target.URL] = len(out.Links)
       out.Links = append(out.Links, DiscoveredLink{URL:target.URL, Anchor:anchor, Internal:target.Host == site.Host})
       used += len(target.URL)+len(anchor)
      }
     } else if len(href) > MaxLinkURLBytes {
      out.Truncated = true
     }
    }
   }
  }
  for child := n.FirstChild; child != nil; child = child.NextSibling { visit(child) }
 }
 // An unsupported base must not silently turn relative links into guessed
 // destinations. Absolute references can still be collected.
 if baseHref != "" {
  if _, err := ResolveCanonical(responseURL, baseHref, "."); err != nil { out.Truncated = true }
 }
 visit(doc)
 return out
}
