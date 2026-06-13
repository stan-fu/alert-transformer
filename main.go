// Package main 实现智研告警回调中转服务。
//
// 参考文档：https://iwiki.woa.com/p/4007004460
//
// 协议要点：
//   - 请求方式：POST
//   - 请求体：JSON（曲线告警 event_type=curve / 事件告警 event_type=event）
//   - 响应体：{"msg":"ok","code":0,"data":{...}}   code=0 表示成功
//
// 当前版本职责：
//  1. 始终返回成功响应（code=0），保证不阻塞告警链路；
//  2. 完整打印请求方法、URL、Header、Body（原始 JSON + 美化 JSON），
//     便于了解实际请求协议格式以便后续按需扩展。
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// callbackResponse 是按文档要求的回调返回结构。
// 仅保留必填字段；其他可选字段（isSendAlarm/receivers/customize_data 等）
// 在需要业务定制时再在 Data 中添加。
type callbackResponse struct {
	Msg  string                 `json:"msg"`
	Code int                    `json:"code"`
	Data map[string]interface{} `json:"data,omitempty"`
}

func main() {
	addr := flag.String("addr", ":9000", "HTTP listen address")
	path := flag.String("path", "/callback", "callback endpoint path")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc(*path, handleCallback)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})

	srv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("callback-server listening on %s, endpoint=%s", *addr, *path)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server exited: %v", err)
	}
}

// handleCallback 接收智研告警回调请求，打印完整请求信息并返回成功响应。
func handleCallback(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	// 限制 body 大小，防止恶意大包导致内存占满（10 MiB 足够）。
	const maxBody = 10 << 20
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	if err != nil {
		log.Printf("[callback] read body error: %v", err)
		writeJSON(w, http.StatusBadRequest, callbackResponse{
			Msg:  fmt.Sprintf("read body error: %v", err),
			Code: 1,
		})
		return
	}
	_ = r.Body.Close()

	printRequest(r, body)

	// 默认响应：成功，按正常告警流程处理。
	// 如需修改发送策略、接收人等，向 Data 写入对应字段即可。
	writeJSON(w, http.StatusOK, callbackResponse{
		Msg:  "ok",
		Code: 0,
	})

	log.Printf("[callback] handled in %s", time.Since(start))
}

// printRequest 将请求方法、URL、Header、Body 完整打印到日志。
// Body 若为合法 JSON 会同时输出美化版本，方便观察协议字段。
func printRequest(r *http.Request, body []byte) {
	var buf bytes.Buffer
	buf.WriteString("\n========== Incoming Callback ==========\n")
	fmt.Fprintf(&buf, "Time      : %s\n", time.Now().Format(time.RFC3339))
	fmt.Fprintf(&buf, "RemoteAddr: %s\n", r.RemoteAddr)
	fmt.Fprintf(&buf, "Method    : %s\n", r.Method)
	fmt.Fprintf(&buf, "URL       : %s\n", r.URL.String())
	fmt.Fprintf(&buf, "Proto     : %s\n", r.Proto)
	fmt.Fprintf(&buf, "Host      : %s\n", r.Host)
	fmt.Fprintf(&buf, "ContentLen: %d\n", r.ContentLength)

	buf.WriteString("Headers   :\n")
	for k, v := range r.Header {
		fmt.Fprintf(&buf, "  %s: %s\n", k, strings.Join(v, ", "))
	}

	if len(r.URL.RawQuery) > 0 {
		fmt.Fprintf(&buf, "Query     : %s\n", r.URL.RawQuery)
	}

	buf.WriteString("Body (raw):\n")
	if len(body) == 0 {
		buf.WriteString("  <empty>\n")
	} else {
		buf.Write(body)
		buf.WriteString("\n")

		var pretty bytes.Buffer
		if err := json.Indent(&pretty, body, "  ", "  "); err == nil {
			buf.WriteString("Body (pretty JSON):\n  ")
			buf.Write(pretty.Bytes())
			buf.WriteString("\n")
		}
	}
	buf.WriteString("=======================================\n")

	log.Print(buf.String())
}

// writeJSON 写出 JSON 响应，统一设置头与状态码。
func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("[callback] write response error: %v", err)
	}
}
