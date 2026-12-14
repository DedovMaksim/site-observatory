package pageaudit

import (
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

type SEO struct {
	Title, Canonical, Robots string
	Description string
	DescriptionCount, DescriptionLength int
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

// ParseSEO extracts metadata from the HTML5 document tree without executing JS.
// Only actual HTML elements are considered, not comments or template contents.
func ParseSEO(body string, header http.Header) SEO {
	s := SEO{}
	var robots []string
	doc, err := html.Parse(strings.NewReader(body))
	if err == nil {
		var titleSeen bool
		var visit func(*html.Node)
		visit = func(n *html.Node) {
			if n.Type == html.ElementNode {
				if n.Namespace != "" || n.Data == "template" || n.Data == "noscript" {
					return
				}
				switch n.Data {
				case "title":
					if !titleSeen {
						s.Title = nodeText(n)
						titleSeen = true
					}
				case "link":
					if s.Canonical == "" {
						for _, token := range strings.Fields(strings.ToLower(nodeAttr(n, "rel"))) {
							if token == "canonical" {
								s.Canonical = nodeAttr(n, "href")
								break
							}
						}
					}
				case "meta":
					name := strings.ToLower(nodeAttr(n, "name"))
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
