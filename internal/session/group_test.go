package session

import (
	"net"
	"testing"

	"github.com/slowslicing-utils/tssh/internal/model"
)

func TestGroupRollbackAndClose(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	cfg := &model.Config{AccessKeyID: "fake", AccessKeySecret: "fake", Region: "cn-hangzhou"}
	m := Mapping{Local: port, Remote: 22}
	if g, err := BindForwards(cfg, "i-test", []Mapping{m, m}, PrintForwardError); err == nil {
		g.Close()
		t.Fatal("重复绑定应失败")
	}
	for range 2 {
		g, err := BindForwards(cfg, "i-test", []Mapping{m}, PrintForwardError)
		if err != nil {
			t.Fatal(err)
		}
		g.Close()
		g.Close()
	}
}
