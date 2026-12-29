package pageaudit

import (
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// HTMLCanonical describes a declared link, including empty and oversized hrefs.
type HTMLCanonical struct {
 Href string
 Oversized bool
}

const maxHTMLCanonicals = 32

type SEO struct {
 Links *LinkSnapshot
 MetaRobots MetaRobotsResult
 HeaderRobots HeaderRobots
 HeaderCanonicals HeaderCanonicalResult
 HTMLCanonicals []HTMLCanonical
 HTMLCanonicalCount, HTMLCanonicalOutsideHead int
 HTMLCanonicalsTruncated bool
 HTMLBaseHref string
 HTMLBaseSeen bool
	Title, Canonical, Robots string
	Description string
	DescriptionCount, DescriptionLength int
	H1 string
	HeadingCounts [6]int
	EmptyHeadings, HeadingLevelSkips int
}

var noindexPattern = regexp.MustCompile(`(?i)(^|[^a-z])noindex([^a-z]|$)`)

// limitText preserves UTF-8 while keeping the existing byte limits.
func limitText(s string, max int) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max]
}

func nodeAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == key {
			return strings.TrimSpace(a.Val)
		}
	}
	return ""
}

func nodeText(n *html.Node) string {
	var b strings.Builder
	for child := range n.Descendants() {
		if child.Type == html.TextNode {
			b.WriteString(child.Data)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// headingText excludes non-content subtrees and includes image alternative
// text. This is a static HTML heuristic, not a browser accessibility tree.
func headingText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(c *html.Node) {
		if c.Type == html.ElementNode {
			if c.Namespace != "" {
				return
			}
			switch c.Data {
			case "script", "style", "template", "noscript":
				return
			case "br":
				b.WriteByte(' ')
				return
			case "img":
				b.WriteString(nodeAttr(c, "alt"))
				return
			}
		}
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
		for child := c.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

// ParseSEO extracts metadata from the HTML5 document tree without executing JS.
// Only actual HTML elements are considered, not comments or template contents.
func ParseSEO(body string, header http.Header) SEO {
 return parseSEO(body, header, "", "")
}

// ParseSEOWithLinks collects link inventory using the same HTML parse as SEO.
func ParseSEOWithLinks(body string, header http.Header, siteURL, responseURL string) SEO {
 return parseSEO(body, header, siteURL, responseURL)
}

func parseSEO(body string, header http.Header, siteURL, responseURL string) SEO {
	s := SEO{HeaderCanonicals: ParseCanonicalLinks(header), HeaderRobots: ParseHeaderRobots(header)}
	var robots []string
	doc, err := html.Parse(strings.NewReader(body))
	if err == nil {
		var titleSeen bool
		var previousHeading int
		var visit func(*html.Node)
		visit = func(n *html.Node) {
			if n.Type == html.ElementNode {
				if n.Namespace != "" || n.Data == "template" || n.Data == "noscript" {
					return
				}
				switch n.Data {
				case "h1", "h2", "h3", "h4", "h5", "h6":
					level := int(n.Data[1] - '0')
					s.HeadingCounts[level-1]++
					value := headingText(n)
					if value == "" {
						s.EmptyHeadings++
					}
					if level == 1 && s.HeadingCounts[0] == 1 {
						s.H1 = limitText(value, 1024)
					}
					// Descending into a subsection should not skip levels.
					// Returning to a higher level is allowed.
					if previousHeading != 0 && level > previousHeading+1 {
						s.HeadingLevelSkips++
					}
					previousHeading = level
				case "title":
					if !titleSeen {
						s.Title = nodeText(n)
						titleSeen = true
					}
				case "base":
					if n.Parent != nil && n.Parent.Data == "head" && !s.HTMLBaseSeen {
						for _, a := range n.Attr {
							if a.Namespace == "" && a.Key == "href" {
								s.HTMLBaseSeen = true
								s.HTMLBaseHref = strings.TrimSpace(a.Val)
								break
							}
						}
					}
				case "link":
					for _, token := range strings.Fields(strings.ToLower(nodeAttr(n, "rel"))) {
						if token != "canonical" {
							continue
						}
						href := nodeAttr(n, "href")
						// Preserve the legacy first nonempty value for existing consumers.
						if s.Canonical == "" {
							s.Canonical = href
						}
						if n.Parent == nil || n.Parent.Data != "head" {
							s.HTMLCanonicalOutsideHead++
							break
						}
						s.HTMLCanonicalCount++
						if len(s.HTMLCanonicals) < maxHTMLCanonicals {
							oversized := len(href) > 2048
							s.HTMLCanonicals = append(s.HTMLCanonicals, HTMLCanonical{Href: limitText(href, 2048), Oversized: oversized})
						} else {
							s.HTMLCanonicalsTruncated = true
						}
						break
					}
				case "meta":
					name := strings.ToLower(nodeAttr(n, "name"))
                    s.MetaRobots.add(name, nodeAttr(n, "content"), n.Parent != nil && n.Parent.Data == "head")
					if name == "description" {
						s.DescriptionCount++
						// Keep the first tag, even if it is empty; additional
						// tags are counted separately for diagnostics.
						if s.DescriptionCount == 1 {
							value := strings.Join(strings.Fields(nodeAttr(n, "content")), " ")
							value = strings.ToValidUTF8(value, "\uFFFD")
							s.DescriptionLength = utf8.RuneCountInString(value)
							s.Description = limitText(value, 2048)
						}
					}
					if name == "robots" || name == "googlebot" || name == "yandex" {
						if content := nodeAttr(n, "content"); content != "" {
							robots = append(robots, name+": "+content)
						}
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				visit(c)
			}
		}
		visit(doc)
  if siteURL != "" && responseURL != "" {
   s.Links = collectPageLinks(doc, siteURL, responseURL, s.HTMLBaseHref)
  }
	}
	if x := header.Values("X-Robots-Tag"); len(x) > 0 {
		robots = append(robots, "X-Robots-Tag: "+strings.Join(x, ", "))
	}
	s.Title = limitText(s.Title, 400)
	s.Canonical = limitText(s.Canonical, 2048)
	allRobots := strings.Join(robots, "; ")
	s.Robots = limitText(allRobots, 1000)
	// Preserve the existing Noindex(Robots) contract even if the directive
	// appears after the display limit.
	if Noindex(allRobots) && !Noindex(s.Robots) {
		s.Robots = limitText(allRobots, 991) + "; noindex"
	}
	return s
}

func Noindex(robots string) bool {
	return noindexPattern.MatchString(robots)
}
