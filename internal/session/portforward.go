package session

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
	"github.com/slowslicing-utils/tssh/internal/aliyun"
	"github.com/slowslicing-utils/tssh/internal/model"
)

type Mapping struct {
	Local  int `json:"local"`
	Remote int `json:"remote"`
}

// 先完成全部绑定再开始接收连接，任意一个失败都释放本组已占用的端口。
type ForwardGroup struct {
	listeners []net.Listener
	cancel    context.CancelFunc
	once      sync.Once
	done      chan error
}

func BindForwards(cfg *model.Config, id string, ports []Mapping, onError func(int, string)) (*ForwardGroup, error) {
	if len(ports) == 0 || id == "" {
		return nil, errors.New("缺少实例或端口映射")
	}
	if _, err := aliyun.NewClient(cfg); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	g := &ForwardGroup{cancel: cancel, done: make(chan error, 1)}
	for _, m := range ports {
		if m.Local < 1 || m.Local > 65535 || m.Remote < 1 || m.Remote > 65535 {
			g.Close()
			return nil, errors.New("端口必须在 1 到 65535 之间")
		}
		l, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", m.Local))
		if err != nil {
			g.Close()
			return nil, fmt.Errorf("端口 %d 监听失败，已撤销整组映射: %w", m.Local, err)
		}
		g.listeners = append(g.listeners, l)
	}
	for i, m := range ports {
		l := g.listeners[i]
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					if ctx.Err() == nil {
						select {
						case g.done <- err:
						default:
						}
						g.Close()
					}
					return
				}
				go forwardConnection(ctx, c, cfg, id, m, onError)
			}
		}()
	}
	return g, nil
}

func (g *ForwardGroup) Close() {
	g.once.Do(func() {
		g.cancel()
		for _, l := range g.listeners {
			l.Close()
		}
	})
}

func (g *ForwardGroup) Wait(ctx context.Context) error {
	defer g.Close()
	select {
	case <-ctx.Done():
		return nil
	case err := <-g.done:
		return err
	}
}

func forwardConnection(ctx context.Context, local net.Conn, cfg *model.Config, id string, m Mapping, report func(int, string)) {
	defer local.Close()
	defer context.AfterFunc(ctx, func() { local.Close() })()
	// SDK 客户端在发送请求时修改内部状态，不跨并发连接共用。
	client, err := aliyun.NewClient(cfg)
	if err != nil {
		report(m.Local, "客户端初始化失败")
		return
	}
	raw, _, _, err := client.StartPortForwardSession(id, m.Remote)
	if err != nil {
		report(m.Local, "无法创建转发会话，请检查授权、云助手和端口")
		return
	}
	if ctx.Err() != nil {
		return
	}
	ws, err := dialSession(raw)
	if err != nil {
		report(m.Local, err.Error())
		return
	}
	defer ws.Close()
	defer context.AfterFunc(ctx, func() { ws.Close() })()
	bridgeForward(ws, local, func(msg string) { report(m.Local, msg) })
}

// 每条 TCP 连接独享一个云助手通道。只有输出帧中的载荷属于本地应用。
func bridgeForward(ws *websocket.Conn, local net.Conn, report func(string)) {
	const channelReady = 3
	defer ws.Close()
	var mu sync.Mutex
	var input, output uint32
	var channel string
	send := func(kind uint32, data []byte) error {
		mu.Lock()
		defer mu.Unlock()
		if kind == MsgInput && len(data) > 0 {
			input++
		}
		packet := encodeAxtMessage(&AxtMessage{
			MsgType: kind, Version: "1.02", ChannelID: channel,
			Timestamp: uint64(time.Now().UnixMilli()), InputSeq: input, OutputSeq: output,
			MsgLength: uint16(len(data)), Payload: data,
		})
		return ws.WriteMessage(websocket.BinaryMessage, packet)
	}
	started := false
	ws.SetReadDeadline(time.Now().Add(15 * time.Second))
	for {
		kind, raw, err := ws.ReadMessage()
		if err != nil {
			if !started {
				report("等待云助手通道就绪失败")
			}
			return
		}
		msg, err := decodeAxtMessage(raw)
		if kind != websocket.BinaryMessage || err != nil || int(msg.MsgLength) != len(msg.Payload) {
			report("云助手消息格式错误")
			return
		}
		mu.Lock()
		if channel == "" {
			channel = msg.ChannelID
		}
		if msg.MsgType == MsgOutput {
			output = msg.OutputSeq
		}
		mu.Unlock()
		switch msg.MsgType {
		case MsgStatus:
			if len(msg.Payload) != 1 {
				report("云助手返回会话错误")
				return
			}
			switch msg.Payload[0] {
			case 5, 6:
				if !started {
					report("远端通道已关闭，请检查服务端口")
				}
				return
			case channelReady:
			default:
				continue
			}
		case MsgSync:
			if send(MsgSync, nil) != nil {
				return
			}
			continue
		case MsgOutput:
			if _, err := local.Write(msg.Payload); err != nil {
				return
			}
		case MsgClose:
			return
		default:
			continue
		}
		if !started {
			started = true
			ws.SetReadDeadline(time.Time{})
			report("")
			go func() {
				defer ws.Close()
				buf := make([]byte, 16384)
				for {
					n, err := local.Read(buf)
					if n > 0 && send(MsgInput, buf[:n]) != nil {
						return
					}
					if err != nil {
						return
					}
				}
			}()
		}
	}
}

func PrintForwardError(port int, msg string) {
	if msg != "" {
		fmt.Fprintf(os.Stderr, "本地端口 %d：%s\n", port, msg)
	}
}

func Foreground(cfg *model.Config, id string, ports []Mapping) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	g, err := BindForwards(cfg, id, ports, PrintForwardError)
	if err != nil {
		return err
	}
	for _, m := range ports {
		fmt.Printf("127.0.0.1:%d → %s:%d\n", m.Local, id, m.Remote)
	}
	fmt.Println("已监听，按 Ctrl+C 关闭全部映射")
	return g.Wait(ctx)
}

func PortForward(cfg *model.Config, id string, lp, rp int) error {
	return Foreground(cfg, id, []Mapping{{lp, rp}})
}
func StartNativePortForward(cfg *model.Config, id string, lp, rp int) error {
	return PortForward(cfg, id, lp, rp)
}
func StartNativePortForwardBg(cfg *model.Config, id string, lp, rp int) (func(), error) {
	return StartPortForwardBgWithCancel(cfg, id, lp, rp)
}
func StartPortForwardBgWithCancel(cfg *model.Config, id string, lp, rp int) (func(), error) {
	g, err := BindForwards(cfg, id, []Mapping{{lp, rp}}, PrintForwardError)
	if err != nil {
		return nil, err
	}
	return g.Close, nil
}
