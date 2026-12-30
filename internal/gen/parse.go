package main

import (
	"encoding/json/v2"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// 字段类型，沿用官方文档的写法；Object 和 Envelope 是修正表补充的类型。
const (
	typeArray    = "Array"    // 字符串数组；有子字段时为对象数组
	typeObject   = "Object"   // 单个对象
	typeEnvelope = "Envelope" // 位于响应顶层、不在 data 行内，目前只有 total
)

type document struct {
	name     string // 请求名
	title    string
	desc     []string
	notes    []string
	params   []param
	fields   []*field
	rowNote  string   // 返回数据表表头的补充说明
	total    []string // 响应顶层 total 的说明，nil 表示没有
	examples []example
}

type param struct {
	name     string
	required bool
	typ      string // 文档原文，例如 String: YYYY-MM-DD(北京时间)
	desc     []string
}

func (p param) requirement() string {
	if p.required {
		return "必选"
	}
	return "可选"
}

type field struct {
	name     string
	typ      string
	desc     []string
	children []*field
	inferred bool // 没有见过对应的响应，类型为推断
}

type example struct{ request, response map[string]any }

func (d *document) hasRows() bool {
	return slices.ContainsFunc(d.examples, func(e example) bool {
		rows, _ := e.response["data"].([]any)
		return len(rows) > 0
	})
}

func (d *document) hasMetrics() bool {
	return slices.ContainsFunc(d.params, func(p param) bool { return p.name == "metricsList" })
}

func parse(name, page string) (*document, error) {
	root, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil, err
	}
	d := &document{name: name}
	if h1 := find(root, tag("h1")); h1 != nil {
		d.title = text(h1)
	}
	d.desc = items(find(root, class("api-description")))
	d.notes = items(find(root, class("api-instructions")))

	for _, c := range cells(find(root, class("api-request-params"))) {
		if len(c) != 4 {
			return nil, fmt.Errorf("参数表应有 4 列，实际 %d 列", len(c))
		}
		if n := text(c[0]); n != "token" {
			d.params = append(d.params, param{n, text(c[1]) == "Yes", text(c[2]), describe(c[3])})
		}
	}
	table := find(root, class("api-response-instruction"))
	if small := find(table, tag("small")); small != nil {
		d.rowNote = text(small)
	}
	for _, c := range cells(table) {
		if len(c) != 3 {
			return nil, fmt.Errorf("返回数据表应有 3 列，实际 %d 列", len(c))
		}
		path := text(c[0])
		f := d.field(path)
		f.typ = text(c[1])
		for _, line := range describe(c[2]) {
			// 有的子字段不在表格中单独成行，而是写在说明里，例如「- 排名: rank: (Number)」。
			if m := subfield.FindStringSubmatch(line); m != nil {
				sub := d.field(path + ".$." + m[2])
				sub.typ, sub.desc = m[3], []string{m[1]}
			} else if line != "子字段:" {
				f.desc = append(f.desc, line)
			}
		}
	}
	if d.title == "" || len(d.desc) == 0 || len(d.params) == 0 {
		return nil, fmt.Errorf("页面结构已变化，没有找到标题、描述或参数")
	}

	trials := findAll(root, class("skill-trial"))
	if len(trials) == 0 {
		return nil, fmt.Errorf("页面结构已变化，没有找到示例")
	}
	for _, trial := range trials {
		pre := findAll(trial, tag("pre"))
		if len(pre) != 2 {
			return nil, fmt.Errorf("示例应包含请求和返回结果，实际 %d 段", len(pre))
		}
		var e example
		response := text(pre[1])
		if strings.HasPrefix(response, "请求失败") {
			continue
		}
		if err := json.Unmarshal([]byte(text(pre[0])), &e.request); err != nil {
			return nil, fmt.Errorf("解析示例请求: %w", err)
		}
		if err := json.Unmarshal([]byte(response), &e.response); err != nil {
			return nil, fmt.Errorf("解析示例返回结果: %w", err)
		}
		d.examples = append(d.examples, e)
	}
	return d, nil
}

// field 返回路径对应的字段，不存在时创建。路径形如 dataList.$.ratio。
func (d *document) field(path string) *field {
	siblings := &d.fields
	var f *field
	for part := range strings.SplitSeq(path, ".") {
		if part == "$" {
			continue
		}
		i := slices.IndexFunc(*siblings, func(f *field) bool { return f.name == part })
		if i < 0 {
			i = len(*siblings)
			*siblings = append(*siblings, &field{name: part, typ: typeArray})
		}
		f = (*siblings)[i]
		siblings = &f.children
	}
	return f
}

// requestPrefix 是修正表中请求参数的路径前缀。
const requestPrefix = "request."

func (d *document) correct(c correction) error {
	if name, ok := strings.CutPrefix(c.path, requestPrefix); ok {
		if d.param(name) != nil {
			return fmt.Errorf("参数 %s 已在文档中，不能用修正表补充", name)
		}
		d.params = append(d.params, param{name, false, c.typ, []string{"文档参数表未列出，见于文档示例。"}})
		return nil
	}
	typ, inferred := strings.CutSuffix(c.typ, "?")
	f := d.field(c.path)
	if typ == typeEnvelope {
		if c.path != "total" {
			return fmt.Errorf("不支持顶层字段 %s", c.path)
		}
		d.total = append([]string{}, f.desc...)
		d.fields = slices.DeleteFunc(d.fields, func(o *field) bool { return o == f })
		return nil
	}
	switch {
	case inferred:
		if f.desc != nil || f.children != nil {
			return fmt.Errorf("字段 %s 已在文档中，不能用 ? 标记", c.path)
		}
		f.desc = []string{"文档字段表未列出，也没有示例，类型为推断。"}
		f.inferred = true
	case f.desc == nil && f.children == nil:
		f.desc = []string{"文档字段表未列出，见于实际响应。"}
	case f.typ != typ:
		f.desc = append(f.desc, "", fmt.Sprintf("文档标注类型为 %s，实际为 %s。", f.typ, typ))
	}
	f.typ = typ
	return nil
}

func (d *document) param(name string) *param {
	for i := range d.params {
		if d.params[i].name == name {
			return &d.params[i]
		}
	}
	return nil
}

var subfield = regexp.MustCompile(`^` + bullet + `(.*?)\s*:\s*(\w+): \((\w+)\)$`)

type match func(*html.Node) bool

func tag(name string) match {
	return func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == name }
}

func class(name string) match {
	return func(n *html.Node) bool { return slices.Contains(strings.Fields(attr(n, "class")), name) }
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func findAll(n *html.Node, m match) []*html.Node {
	var found []*html.Node
	if n != nil {
		for c := range n.Descendants() {
			if m(c) {
				found = append(found, c)
			}
		}
	}
	return found
}

func find(n *html.Node, m match) *html.Node {
	if found := findAll(n, m); len(found) > 0 {
		return found[0]
	}
	return nil
}

func cells(table *html.Node) [][]*html.Node {
	var rows [][]*html.Node
	for _, tr := range findAll(table, tag("tr")) {
		if td := findAll(tr, tag("td")); len(td) > 0 {
			rows = append(rows, td)
		}
	}
	return rows
}

func items(n *html.Node) []string {
	var s []string
	for _, li := range findAll(n, tag("li")) {
		s = append(s, text(li))
	}
	return s
}

func text(n *html.Node) string {
	var b strings.Builder
	for c := range n.Descendants() {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

const bullet = "  - "

// describe 把说明单元格转成注释行，列表项以 bullet 开头。
func describe(n *html.Node) []string {
	var lines []string
	line := ""
	flush := func() {
		if s := strings.Join(strings.Fields(line), " "); s != "" {
			lines = append(lines, s)
		}
		line = ""
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for c := range n.ChildNodes() {
			switch {
			case c.Type == html.TextNode:
				line += c.Data
			case c.Type != html.ElementNode:
			case c.Data == "ul":
				flush()
				lines = append(lines, list(c, "")...)
			case c.Data == "br":
				flush()
			case c.Data == "span" && strings.HasPrefix(attr(c, "class"), "skill-"), c.Data != "span" && c.Data != "a" && c.Data != "strong" && c.Data != "small":
				flush()
				walk(c)
				flush()
			default:
				walk(c)
			}
		}
	}
	walk(n)
	flush()
	return lines
}

var labelValue = regexp.MustCompile(`^(.*?)\s*:\s*(\S+(?: \(.*\))?)$`)

// list 把嵌套列表压成一层：只含叶子的子列表并入上级一行，财报指标表则逐项列出。
func list(ul *html.Node, prefix string) []string {
	var lines []string
	for li := range ul.ChildNodes() {
		if !tag("li")(li) {
			continue
		}
		sub := find(li, tag("ul"))
		if sub == nil {
			lines = append(lines, bullet+prefix+labelValue.ReplaceAllString(text(li), "$1: $2"))
			continue
		}
		label := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(strings.TrimSuffix(text(li), text(sub))), ":"))
		switch {
		case class("skill-fs-table-item")(sub):
			lines = append(append(lines, label), list(sub, "")...)
		case find(sub, tag("ul")) != nil:
			lines = append(lines, list(sub, prefix+label+" ")...)
		default:
			var leaves []string
			for _, l := range list(sub, "") {
				leaves = append(leaves, strings.TrimPrefix(l, bullet))
			}
			lines = append(lines, bullet+prefix+label+": "+strings.Join(leaves, "；"))
		}
	}
	return lines
}
