package course

import (
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/hangone/WeBan/internal/errs"
)

func CleanText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '_' || (r >= '一' && r <= '龥') || unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func SourceStr(q url.Values) string {
	if q.Get("weiban") != "weiban" {
		if q.Get("lyra") == "lyra" {
			return "LYRA"
		}
		return "PROTEUS"
	}
	if q.Get("source") == "moon" {
		return "MOON"
	}
	return "WEIBAN"
}

type Request struct {
	URL     string
	Header  map[string]string
	Drop    []string
	Timeout time.Duration
}

type Fetcher interface {
	Get(req Request) (status int, body []byte, err error)
}

const (
	fetchTimeout    = 20 * time.Second
	fetchRetryLimit = 2
)

// fetchRetryDelay 是重试基础间隔，第 n 次重试等待 n 倍。
var fetchRetryDelay = time.Second

// FetchText 读取课程页或脚本。网络抖动、429/5xx 会重试，其余错误立即返回。
func FetchText(f Fetcher, rawURL, referer string) (string, error) {
	header := map[string]string{}
	if referer != "" {
		header["Referer"] = referer
	}
	var lastErr error
	for attempt := 0; attempt <= fetchRetryLimit; attempt++ {
		if attempt > 0 && fetchRetryDelay > 0 {
			time.Sleep(fetchRetryDelay * time.Duration(attempt))
		}
		status, body, err := f.Get(Request{
			URL:     rawURL,
			Header:  header,
			Drop:    []string{"X-Token", "Origin", "Content-Type"},
			Timeout: fetchTimeout,
		})
		if err != nil {
			lastErr = err
			continue
		}
		if status == 701 {
			return "", &errs.AccountBlocked{Message: "课程资源请求被限制，已停止当前账号"}
		}
		if status == 429 || status >= 500 {
			lastErr = fmt.Errorf("课程资源读取失败（HTTP %d），跳过本门课程", status)
			continue
		}
		text := string(body)
		if status != 200 || strings.TrimSpace(text) == "" {
			return "", fmt.Errorf("课程资源读取失败（HTTP %d），跳过本门课程", status)
		}
		return text, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("课程资源读取失败（HTTP 0），跳过本门课程")
	}
	return "", lastErr
}
