// cmd/mockpay 生成本地 Mock 支付回调报文，并可一键发送到回调接口。
package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

type callbackPayload struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	OrderNo     string `json:"order_no"`
	PaymentNo   string `json:"payment_no"`
	AmountCents int64  `json:"amount_cents"`
}

func main() {
	orderNo := flag.String("order-no", "", "订单号")
	paymentNo := flag.String("payment-no", "", "支付单号")
	amount := flag.Int64("amount", 0, "支付金额（分）")
	eventID := flag.String("event-id", "", "回调事件 ID（默认自动生成）")
	callbackURL := flag.String("url", "http://127.0.0.1:8080/api/v1/payments/callback/mock", "回调地址")
	secret := flag.String("secret", envOr("JWT_SECRET", "dev-secret-change-me"), "HMAC 签名密钥")
	send := flag.Bool("send", true, "签名后直接 POST 回调接口")
	flag.Parse()

	if *orderNo == "" || *paymentNo == "" || *amount <= 0 {
		flag.Usage()
		os.Exit(2)
	}
	if *eventID == "" {
		*eventID = fmt.Sprintf("evt-%d", time.Now().UnixNano())
	}

	payload := callbackPayload{
		ID:          *eventID,
		Type:        "payment.succeeded",
		OrderNo:     *orderNo,
		PaymentNo:   *paymentNo,
		AmountCents: *amount,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal payload: %v\n", err)
		os.Exit(1)
	}
	mac := hmac.New(sha256.New, []byte(*secret))
	mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))

	fmt.Println(string(body))
	fmt.Println(sig)
	if !*send {
		return
	}

	req, err := http.NewRequest(http.MethodPost, *callbackURL, bytes.NewReader(body))
	if err != nil {
		fmt.Fprintf(os.Stderr, "build request: %v\n", err)
		os.Exit(1)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Pay-Signature", sig)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "send callback: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	fmt.Printf("callback -> HTTP %d %s\n", resp.StatusCode, string(respBody))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		os.Exit(1)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
