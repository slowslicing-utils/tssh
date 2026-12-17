package aliyun

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/slowslicing-utils/tssh/internal/model"
)

type fakeCloudTransport func(*http.Request) (*http.Response, error)

func (f fakeCloudTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCloudRequestsHTTPS(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	for _, token := range []string{"", "fake-sts"} {
		calls := 0
		http.DefaultTransport = fakeCloudTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.Scheme != "https" || r.URL.Query().Get("SecurityToken") != token || r.URL.Query().Get("Signature") == "" {
				t.Fatal("请求协议或签名异常")
			}
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		})
		cfg := &model.Config{Region: "cn-hangzhou", AccessKeyID: "fake-id", AccessKeySecret: "fake-secret", SecurityToken: token}
		c, err := NewClient(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = c.FetchAllInstances(); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err = c.StartPortForwardSession("i-fake", 5432); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err = c.StartSession("i-fake"); err != nil {
			t.Fatal(err)
		}
		redis, err := NewRedisClient(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = redis.FetchAllRedisInstances(); err != nil {
			t.Fatal(err)
		}
		rds, err := NewRDSClient(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = rds.FetchAllRDSInstances(); err != nil {
			t.Fatal(err)
		}
		arms, err := armsClientFactory(cfg.Region, cfg.AccessKeyID, cfg.AccessKeySecret, token)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = arms("ListGrafanaWorkspace", nil); err != nil {
			t.Fatal(err)
		}
		if calls != 6 {
			t.Fatalf("请求次数 %d", calls)
		}
	}
}

func TestRejectInsecureRequests(t *testing.T) {
	for _, target := range []string{"https://example.invalid", "http://ecs.cn-hangzhou.aliyuncs.com", "https://user@example.invalid", "https://ecs.cn-hangzhou.aliyuncs.com"} {
		r, _ := http.NewRequest("GET", target, nil)
		if target == "https://ecs.cn-hangzhou.aliyuncs.com" {
			r.Response = &http.Response{}
		}
		if _, err := (secureTransport{}).RoundTrip(r); err == nil {
			t.Fatal(target)
		}
	}
	if !hasSDKDebug("other,sdk") || hasSDKDebug("other") {
		t.Fatal("调试开关判断错误")
	}
	if strings.Contains(safeError(errors.New("Post https://ecs.cn-hangzhou.aliyuncs.com/?SecurityToken=fake")).Error(), "fake") {
		t.Fatal("令牌未隐藏")
	}
	if _, err := PrometheusDirectQuery("http://example.invalid/fake", "up"); err == nil || strings.Contains(err.Error(), "fake") {
		t.Fatal("未拒绝明文或泄露令牌")
	}
}
