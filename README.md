# Katha

以 Go 實作的共同敘事遊戲。支援最多一名真人與多個 DeepSeek／llama-server 本機玩家，也可用假玩家離線測試。包含隨機角色與發言順序、有限追問、兩種結局、自動存檔與中斷恢復。新局支援機率追問、單一敘事方向與結局封存後共同揭露；劇本可設定基調、主觀看法與提示格式。角色另有私有目標與底線；公開人物、物件的關聯保留原句與來源，不混入其他人的私有資料。

## 設定分工

| 資料 | 放什麼 | 不放什麼 |
| --- | --- | --- |
| `userdata/configs/` LLM 設定 | 供應商、模型、生成與上下文限制 | 玩家數、誰是 AI、角色、性格 |
| 開局參數 | 玩家數、真人座位、自動玩家來源、種子、回合上限 | 故事內容 |
| `userdata/personas/` 可選性格池 | 可供真人或 LLM 使用的性格描述 | 模型、控制方式、固定座位或人數 |
| `userdata/scenarios/` 劇本 | 世界觀、角色位置與私有背景、問題、階段、結局 | API 設定及金鑰 |

本機 `userdata/configs/`、`userdata/personas/`、`userdata/scenarios/` 不受 Git 追蹤。完整可執行範例放在 [docs/examples](docs/examples)，測試只使用這些公開範例。

## 第一次使用

需要 Go 1.27.1 或更新版本。在專案根目錄複製範例；已有自己的檔案時，請選新名稱，不要覆寫：

```powershell
New-Item -ItemType Directory -Force userdata/configs, userdata/personas, userdata/scenarios | Out-Null
Copy-Item docs/examples/llm.yaml userdata/configs/my-llm.yaml
Copy-Item docs/examples/personas.yaml userdata/personas/my-personas.yaml
Copy-Item docs/examples/scenario.yaml userdata/scenarios/my-story.yaml
```

先檢查內容，不需要金鑰、不會建立存檔：

```powershell
go run ./cmd/katha validate -config userdata/configs/my-llm.yaml -personas userdata/personas/my-personas.yaml -scenario userdata/scenarios/my-story.yaml -players 3
```

在 PowerShell 中設定金鑰，再開局：

```powershell
$deepseekKey = Read-Host "DeepSeek API key" -AsSecureString
$env:DEEPSEEK_API_KEY = [System.Net.NetworkCredential]::new("", $deepseekKey).Password
Remove-Variable deepseekKey
go run ./cmd/katha new -config userdata/configs/my-llm.yaml -scenario userdata/scenarios/my-story.yaml -personas userdata/personas/my-personas.yaml -players 3 -human-seat 1 -save saves/game.json
```

`-human-seat 0` 表示全 AI；同一份 LLM 設定可以直接搭配它，不必修改 YAML。`-personas` 可省略，角色仍會根據劇本背景與初始問答形成性格。真人座位編號與發言先後不同：角色與發言順序在開局時各自隨機決定。

不使用 API 的完整流程測試：

```powershell
go run ./cmd/katha new -scenario userdata/scenarios/my-story.yaml -backend fake -human-seat 0 -auto-advance -save saves/offline.json
```

## 使用本機 LLM

若要改用本機測試，先依 [llama-server 指南](docs/local-llm.md) 啟動 server，使用 `provider: localllm` 設定及新存檔：

```powershell
go run ./cmd/katha new -backend localllm -base-url http://127.0.0.1:8080/v1 -model local-model -human-seat 0 -save saves/local-game.json
```

本機來源不需要 DeepSeek 金鑰，不會因失敗轉用付費來源。舊 DeepSeek 存檔的來源保持不變。

## 繼續與匯出

每次接受操作後自動存檔。預設每段按 Enter 繼續；`/quit`、Ctrl+C 或 EOF 可離開，批次執行可加 `-auto-advance`。

```powershell
go run ./cmd/katha resume -save saves/game.json
go run ./cmd/katha export -save saves/game.json -out stories/game.md
```

恢復使用存檔內的設定、性格、劇本、牌序與發言順序，不重新讀取原檔。完成時預設匯出 `<save>.story.md`，可用 `-export` 指定其他路徑。不同內容的既有檔案不覆寫。

目前每名回答者之後，只由下一順位玩家選擇追問或略過，最多一次。角色姓名由 scenario.roles[].name 固定提供，舊劇本開新局前須補齊；舊存檔保留原名。初始問答、角色詳細背景、性格及主觀看法預設私有；其他玩家只知道姓名與公開發言。LLM 在自己發言前更新私有看法，與操作一起保存。公開故事匯出排除私有資料。

## 撰寫及修改指南

- [使用者資源指南與全部開局參數](docs/authoring.md)
- [LLM 設定 v2：模型、限制、覆寫及舊版遷移](docs/llm-config.md)
- [llama-server 本機接口、部署與測試](docs/local-llm.md)
- [獨立性格池：格式、抽選、真人使用方式](docs/personas.md)
- [劇本 v1：完整欄位、卡牌、階段與兩種結局](docs/scenario-format.md)
- [LLM 劇本生成 preset：使用方法與需求範例](docs/scenario-generation.md)

舊存檔可恢復，保留原本的角色與回合規則。舊版「LLM 設定內含 players」的檔案則需按遷移指南拆開；不會默默套用舊的控制方式。

## 驗證與架構

```powershell
go test ./...
go vet ./...
```

測試使用公開文件範例、假玩家與本機 HTTP 模擬伺服器，不使用本機個人設定，也不呼叫付費 API。環境需要允許 loopback 連線。

- `internal/game`：角色、性格、回合、牌序、狀態驗證及恢復；不依賴 UI 或供應商。
- `internal/scenario`、`internal/config`：嚴格 YAML 載入與驗證。
- `internal/session`、`internal/storage`：候選操作、保存成功後提交、完整快照及故事匯出。
- `internal/player`、`internal/llm`：真人／假玩家／LLM 介面與 DeepSeek 轉接層。
- `internal/cli`、`cmd/katha`：操作、資源檢查與啟動入口。

存檔以同目錄暫存檔、Sync 與重新命名替換寫入，配合 `.lock` 與版本檢查防止覆寫。存檔失敗時保留同一份候選回答供重試。輸出格式或必填私有看法欄位錯誤時，預設最多一次針對性補正，保留原有合法故事，並合計額外用量；`-format-repair=false` 可關閉。API 失敗或補正仍無效時保持原回合，由使用者決定重試生成或離開。若強制終止留下鎖檔，確認沒有程序正在寫入後再移除。突然斷電的落盤保證仍取決於作業系統與檔案系統。

遇到 LLM 回答為空或格式錯誤，可用 `go run ./cmd/katha resume -save saves/game.json -debug` 保存私有診斷日誌；詳見[日誌說明](docs/authoring.md#私有診斷日誌)。
