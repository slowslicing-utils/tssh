package session

import "testing"

func TestSessionAddress(t *testing.T) {
	if !validSessionURL("wss://cn-hangzhou.axt.aliyuncs.com/session?token=fake") {
		t.Fatal("应允许加密会话")
	}
	for _, u := range []string{"ws://cn-hangzhou.axt.aliyuncs.com", "wss://a.aliyuncs.com.invalid", "wss://user@a.aliyuncs.com", "wss://a.aliyuncs.com:80", "wrong"} {
		if validSessionURL(u) {
			t.Fatal("会话地址未拦截")
		}
	}
}
