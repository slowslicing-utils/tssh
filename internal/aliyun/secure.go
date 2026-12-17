package aliyun

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/aliyun/alibaba-cloud-sdk-go/sdk"
	"github.com/aliyun/alibaba-cloud-sdk-go/sdk/requests"
)

// SDK 在包初始化时缓存调试开关，之后清空环境变量无法阻止它打印签名和会话令牌。
var unsafeDebug = hasSDKDebug(os.Getenv("DEBUG")) || strings.Contains(os.Getenv("GODEBUG"), "http2debug=1") || strings.Contains(os.Getenv("GODEBUG"), "http2debug=2")

func hasSDKDebug(value string) bool {
	for _, flag := range strings.Split(value, ",") {
		if flag == "sdk" {
			return true
		}
	}
	return false
}

type cloudClient interface {
	GetConfig() *sdk.Config
	SetTransport(http.RoundTripper)
}

func secureClient[T cloudClient](c T, err error) (T, error) {
	if err != nil {
		return c, err
	}
	if unsafeDebug {
		return c, errors.New("已阻止 SDK 输出敏感凭据，请关闭 DEBUG=sdk 和 GODEBUG 的 http2debug 后重试")
	}
	c.GetConfig().WithScheme(requests.HTTPS)
	c.SetTransport(secureTransport{http.DefaultTransport})
	return c, nil
}

type secureTransport struct{ base http.RoundTripper }

func (t secureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || r.URL.User != nil || r.Response != nil || !strings.HasSuffix(strings.ToLower(r.URL.Hostname()), ".aliyuncs.com") {
		return nil, errors.New("已拒绝不安全的云端请求或重定向")
	}
	return t.base.RoundTrip(r)
}

// 网络错误可能带上已签名的完整 URL，不能直接写入终端和后台日志。
func safeError(err error) error {
	if err == nil {
		return nil
	}
	s := strings.ToLower(err.Error())
	for _, marker := range []string{"accesskeyid", "securitytoken", "signature=", "stringtosign", "websocketurl", "token=", "signaturedoesnotmatch"} {
		if strings.Contains(s, marker) {
			return errors.New("阿里云请求失败，已隐藏签名和凭据信息，请检查网络、地域和授权")
		}
	}
	return err
}
