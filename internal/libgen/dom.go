package libgen

import (
	"strings"

	"golang.org/x/net/html"
)

func walkNodes(n *html.Node, visit func(*html.Node) bool) {
	if n == nil {
		return
	}
	if !visit(n) {
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walkNodes(c, visit)
	}
}

func getAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, className string) bool {
	cls := getAttr(n, "class")
	if cls == "" {
		return false
	}
	for _, f := range strings.Fields(cls) {
		if f == className {
			return true
		}
	}
	return false
}

func findElementByID(root *html.Node, id string) *html.Node {
	var found *html.Node
	walkNodes(root, func(n *html.Node) bool {
		if n.Type == html.ElementNode && getAttr(n, "id") == id {
			found = n
			return false
		}
		return true
	})
	return found
}

func findFirstTag(root *html.Node, tag string) *html.Node {
	var found *html.Node
	walkNodes(root, func(n *html.Node) bool {
		if n != root && n.Type == html.ElementNode && n.Data == tag {
			found = n
			return false
		}
		return true
	})
	return found
}

func findFirstClass(root *html.Node, className string) *html.Node {
	var found *html.Node
	walkNodes(root, func(n *html.Node) bool {
		if n != root && n.Type == html.ElementNode && hasClass(n, className) {
			found = n
			return false
		}
		return true
	})
	return found
}

func directChildElements(parent *html.Node, tag string) []*html.Node {
	var out []*html.Node
	for c := parent.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == tag {
			out = append(out, c)
		}
	}
	return out
}

func textContent(n *html.Node) string {
	var sb strings.Builder
	var rec func(*html.Node)
	rec = func(cur *html.Node) {
		if cur == nil {
			return
		}
		if cur.Type == html.TextNode {
			sb.WriteString(cur.Data)
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			rec(c)
		}
	}
	rec(n)
	return sb.String()
}

func extractTextLines(n *html.Node) []string {
	var sb strings.Builder
	var rec func(*html.Node)
	rec = func(cur *html.Node) {
		if cur == nil {
			return
		}
		if cur.Type == html.TextNode {
			sb.WriteString(cur.Data)
		} else if cur.Type == html.ElementNode && (cur.Data == "br" || cur.Data == "p" || cur.Data == "div") {
			sb.WriteByte('\n')
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			rec(c)
		}
	}
	rec(n)
	raw := strings.Split(sb.String(), "\n")
	var lines []string
	for _, line := range raw {
		if s := cleanSpace(line); s != "" {
			lines = append(lines, s)
		}
	}
	return lines
}

func cleanSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
