package hvapi

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const timeLayout = "2006-01-02 15:04:05"

type MaxTimestampResponse struct {
	MaxCreatedAt string `json:"max_created_at"`
}

type LoginResponse struct {
	AccessToken string `json:"accessToken"`
}

// Login authenticates against the HMS API and returns an access token.
func Login(baseURL, username, password string) (string, error) {
	body, err := json.Marshal(struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}{username, password})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/auth/login", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := newHTTPClient(10 * time.Second).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("login failed: %s, Details: %s", resp.Status, string(bodyBytes))
	}
	var result LoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if result.AccessToken == "" {
		return "", fmt.Errorf("login response did not contain an access token")
	}
	return result.AccessToken, nil
}

// FetchMaxFileCreatedAt obtains the newest game video file timestamp.
func FetchMaxFileCreatedAt(url, token string) (time.Time, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return time.Time{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := newHTTPClient(5 * time.Second).Do(req)
	if err != nil {
		return time.Time{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return time.Time{}, fmt.Errorf("API error: %s, Details: %s", resp.Status, string(bodyBytes))
	}
	var result struct {
		FileCreatedAt *time.Time `json:"fileCreatedAt"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return time.Time{}, err
	}
	if result.FileCreatedAt == nil {
		return time.Unix(0, 0), nil
	}
	return *result.FileCreatedAt, nil
}

func newHTTPClient(timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}

// FetchMaxTimestamp は指定されたURLから最新の時刻を取得します
func FetchMaxTimestamp(url string) (time.Time, error) {
	client := newHTTPClient(5 * time.Second)
	resp, err := client.Get(url)
	if err != nil {
		return time.Time{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return time.Time{}, fmt.Errorf("status error: %d", resp.StatusCode)
	}

	var result MaxTimestampResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return time.Time{}, err
	}

	if result.MaxCreatedAt == "" {
		return time.Unix(0, 0), nil
	}

	return time.Parse(timeLayout, result.MaxCreatedAt)
}

// SendToAPI は任意の構造体データをJSONとして指定されたURLにPOSTします (ジェネリクス使用)
func SendToAPI[T any](url string, data T) error {
	return SendToAPIWithToken(url, data, "")
}

// SendToAPIWithToken posts JSON to an API, optionally using bearer auth.
func SendToAPIWithToken[T any](url string, data T, token string) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	client := newHTTPClient(10 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("API error: %s, Details: %s", resp.Status, string(bodyBytes))
	}

	return nil
}

func UploadFile(url string, filePath string) (string, error) {
	// 1. ファイルを開く
	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	// 2. multipart/form-data の作成
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// "myImage" フィールドを作成 (handler.go の r.FormFile("myImage") に対応)
	part, err := writer.CreateFormFile("myImage", filepath.Base(filePath))
	if err != nil {
		return "", fmt.Errorf("failed to create form file: %w", err)
	}

	// ファイルの中身を part にコピー
	if _, err = io.Copy(part, file); err != nil {
		return "", fmt.Errorf("failed to copy file content: %w", err)
	}

	// フォームの書き込みを完了させて、バウンダリを閉じます
	if err := writer.Close(); err != nil {
		return "", fmt.Errorf("failed to close writer: %w", err)
	}

	// 3. POST送信
	req, err := http.NewRequest("POST", url, body)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}
	// multipart の Content-Type (バウンダリを含む) を設定
	req.Header.Set("Content-Type", writer.FormDataContentType())

	client := newHTTPClient(0)
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("bad status: %s", resp.Status)
	}

	// 4. レスポンスボディ (変換後のファイル名) を文字列として読み取って返す
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	return string(respBody), nil
}
