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
	scope    = "cn/company" // 当前接入的接口范围
)

//go:embed corrections.txt
var correctionsText string

func main() {
	log.SetFlags(0)
	out := flag.String("out", ".", "输出目录")
	cache := flag.String("cache", "", "文档缓存目录，已有的页面不再下载")
	flag.Parse()
	if err := run(*out, *cache); err != nil {
		log.Fatal(err)
	}
}

func run(out, cache string) error {
	index, err := fetch(indexURL, "url-doc", cache)
	if err != nil {
		return err
	}
	var names []string
	for _, m := range regexp.MustCompile(`href="`+regexp.QuoteMeta(docURL)+`([^"]+)"`).FindAllStringSubmatch(index, -1) {
		if name := m[1]; (name == scope || strings.HasPrefix(name, scope+"/")) && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return fmt.Errorf("%s 中没有 %s 接口", indexURL, scope)
	}

	corrections := parseCorrections(correctionsText)
	sources := make([]string, len(names))
	errs := make([]error, len(names))
	limit := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()
			page, err := fetch(docURL+name, name, cache)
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
		file := strings.NewReplacer("/", "_", "-", "_").Replace(name) + ".go"
		if err := os.WriteFile(filepath.Join(out, file), []byte(sources[i]), 0o644); err != nil {
			return err
		}
	}
	log.Printf("已生成 %d 个接口", len(names))
	return nil
}

func fetch(url, name, cache string) (string, error) {
	file := filepath.Join(cache, strings.ReplaceAll(name, "/", "__")+".html")
	if cache != "" {
		if b, err := os.ReadFile(file); err == nil {
			return string(b), nil
		}
	}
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
	if cache != "" {
		if err := os.WriteFile(file, b, 0o644); err != nil {
			return "", err
		}
	}
	return string(b), nil
}

// correction 是修正表中的一行。
type correction struct{ path, typ string }

// parseCorrections 解析修正表，每行为「请求名 字段路径 类型」，# 开头为注释。
func parseCorrections(s string) map[string][]correction {
	m := map[string][]correction{}
	for line := range strings.Lines(s) {
		if f := strings.Fields(line); len(f) == 3 && f[0] != "#" {
			m[f[0]] = append(m[f[0]], correction{f[1], f[2]})
		}
	}
	return m
}

func generate(name, page string, corrections map[string][]correction) (string, error) {
	doc, err := parse(name, page)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	for _, c := range corrections[name] {
		doc.correct(c)
	}
	if err := doc.checkExamples(); err != nil {
		return "", err
	}
	return doc.render()
}
