package video

import (
	"fmt"
	"home/internal/hvapi"
	"log"
	"time"
)

// APIに送信するデータ構造体
type VideoRequest struct {
	Title         string        `json:"title"`
	Name          string        `json:"name,omitempty"`
	FileName      string        `json:"fileName"`
	FileCreatedAt hvapi.APITime `json:"fileCreatedAt"`
}

const (
	apiBaseURL    = "https://api.hms.home.arpa"
	apiStoreURL   = apiBaseURL + "/api/game-videos"
	apiMaxTimeURL = apiBaseURL + "/api/game-videos/max-file-created-at"
)

// SyncVideosToAPI はフォルダを走査し、各ファイル情報をAPIにPOST送信します。
func SyncVideosToAPI(token string) {
	fmt.Printf("--- ログ: 最新タイムスタンプの取得を開始します ---\n")

	// 1. 最新の時刻をAPIから取得
	maxTime, err := hvapi.FetchMaxFileCreatedAt(apiMaxTimeURL, token)
	if err != nil {
		log.Printf("最新時刻の取得に失敗したため、全件送信を試みます: %v", err)
		// 失敗時に中断するか、古い時刻(1970年など)にするか選べます
		maxTime = time.Unix(0, 0)
	}

	fmt.Printf("最新の同期済み時刻: %v\n", hvapi.APITime(maxTime))
	fmt.Printf("--- ログ: APIへのデータ送信を開始します ---\n")

	// WalkAndParse 関数に処理ロジックを渡す
	WalkAndParse("./", func(info VideoInfo) error {

		// 3. 比較: ファイル時刻 > DB最新時刻 の場合のみ送信
		if info.FileTime.After(maxTime) {

			hvApiTime := hvapi.APITime(info.FileTime)
			// JSON用の構造体を作成
			payload := VideoRequest{
				Title:         info.Title,
				FileName:      info.FileName,
				FileCreatedAt: hvApiTime,
			}

			// API呼び出しの実行
			apiErr := hvapi.SendToAPIWithToken(apiStoreURL, payload, token)
			if apiErr != nil {
				log.Printf("API送信エラー (%s): %v", info.FileName, apiErr)
			} else {
				fmt.Printf("送信成功: %s\n", info.FileName)
			}
		}
		return nil
	})

	fmt.Printf("--- ログ: 全ての処理が完了しました。---\n")
}
