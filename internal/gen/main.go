// gen 从理杏仁官方文档生成接口代码。
//
// 官方文档与实际响应不一致之处记录在 corrections.txt。
// 文档示例中出现未记录的差异时生成失败，并输出需要补充的行。
package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

const (
	indexURL = "https://www.lixinger.com/api/open-api/url-doc"
	docURL   = "https://www.lixinger.com/api/open-api/html-doc/"
)

// scopes 是已接入的请求名前缀，每个前缀对应一个包，例如 cn/company → cncompany。
var scopes = []string{"cn/company", "cn/index"}

// scopeOf 返回请求名所属的前缀，未接入时返回空。
func scopeOf(name string) string {
	for _, s := range scopes {
		if name == s || strings.HasPrefix(name, s+"/") {
			return s
		}
	}
	return ""
}

func pkgOf(scope string) string { return strings.ReplaceAll(scope, "/", "") }

//go:embed corrections.txt
var correctionsText string

func main() {
	log.SetFlags(0)
	out := flag.String("out", ".", "仓库根目录")
	flag.Parse()
	if err := run(*out); err != nil {
		log.Fatal(err)
	}
}

func run(out string) error {
	index, err := fetch(indexURL)
	if err != nil {
		return err
	}
	var names []string
	for _, m := range regexp.MustCompile(`href="`+regexp.QuoteMeta(docURL)+`([^"]+)"`).FindAllStringSubmatch(index, -1) {
		if name := m[1]; scopeOf(name) != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for _, s := range scopes {
		if !slices.Contains(names, s) {
			return fmt.Errorf("%s 中没有 %s 接口", indexURL, s)
		}
	}

	corrections, err := parseCorrections(correctionsText)
	if err != nil {
		return err
	}
	for name := range corrections {
		if !slices.Contains(names, name) {
			return fmt.Errorf("修正表中的 %s 不在文档目录里", name)
		}
	}
	sources := make([]string, len(names))
	errs := make([]error, len(names))
	limit := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()
			page, err := fetch(docURL + name)
			if err == nil {
				sources[i], err = generate(name, page, corrections)
			}
			errs[i] = err
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return err // 有任何差异都不写文件，避免只更新一半
	}
	for i, name := range names {
		file := strings.NewReplacer("/", "_", "-", "_").Replace(localName(name)) + ".go"
		if err := os.WriteFile(filepath.Join(out, pkgOf(scopeOf(name)), file), []byte(sources[i]), 0o644); err != nil {
			return err
		}
	}
	log.Printf("已生成 %d 个接口", len(names))
	return nil
}

func fetch(url string) (string, error) {
	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", url, resp.Status)
	}
	return string(b), nil
}

// correction 是修正表中的一行。
type correction struct{ path, typ string }

// parseCorrections 解析修正表，每行为「请求名 路径 类型」，# 开头为注释。
func parseCorrections(s string) (map[string][]correction, error) {
	m := map[string][]correction{}
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 3 {
			return nil, fmt.Errorf("修正表应有 3 列: %s", line)
		}
		m[f[0]] = append(m[f[0]], correction{f[1], f[2]})
	}
	return m, nil
}

func generate(name, page string, corrections map[string][]correction) (string, error) {
	doc, err := parse(name, page)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	for _, c := range corrections[name] {
		if err := doc.correct(c); err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}
	}
	if err := doc.checkExamples(); err != nil {
		return "", err
	}
	if len(doc.fields) == 0 {
		return "", fmt.Errorf("%s: 没有返回字段，页面结构可能已变化", name)
	}
	if !doc.hasRows() {
		log.Printf("注意: %s 的文档示例没有数据，返回字段未经核对", name)
	}
	return doc.render()
}
