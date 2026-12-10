# Katha

多個 LLM 與最多一名真人共同編織故事的敘事遊戲。後端使用 Go，劇本以 YAML 定義。

目前已實作里程碑 3：DeepSeek 玩家。支援一名真人與多個 LLM 的角色建立、回答、有限追問及結局，也保留全 LLM 與假玩家模式。自動保存已接受回答、模型設定及用量，並可中斷恢復。

## 與 DeepSeek 一起遊玩

先在啟動 CLI 的 PowerShell 中設定 `DEEPSEEK_API_KEY`。可用隱藏輸入避免把金鑰直接寫在命令歷史中：

```powershell
$deepseekKey = Read-Host "DeepSeek API key" -AsSecureString
$env:DEEPSEEK_API_KEY = [System.Net.NetworkCredential]::new("", $deepseekKey).Password
Remove-Variable deepseekKey
go run ./cmd/katha new -config configs/deepseek.yaml -save saves/deepseek-voyage.json
```

這份 [執行設定範例](configs/deepseek.yaml) 為一名真人與兩名 DeepSeek 玩家，兩位 LLM 使用不同演繹指示。模型預設為 `deepseek-flash`，可在設定中修改；欄位與限制見 [LLM 設定文件](docs/llm-config.md)。API 串接依據 [DeepSeek 官方 Chat Completions 文件](https://api-docs.deepseek.com/api/create-chat-completion/)。

不使用設定檔也可直接選擇 LLM；以下以一名真人與其餘 DeepSeek 玩家開局：

```powershell
go run ./cmd/katha new -backend deepseek -model deepseek-flash -save saves/llm-game.json
go run ./cmd/katha resume -save saves/llm-game.json
```

加上 `-human-seat 0` 可跑全 LLM 對局，會實際呼叫付費 API。每次只呼叫當前有權發言的玩家，不自動重試 HTTP 呼叫。逾時、拒答、空白、過長或格式錯誤時停在原回合，可輸入 `retry` 重新呼叫，或 `/quit` 退出。重試生成可能再次計費；存檔失敗時的 `retry` 則只重試寫入，不重新生成。

恢復時使用本局已保存的模型、演繹指示與限制，不重新讀取原執行設定；API 金鑰仍需從環境提供。完成存檔的閱讀與故事匯出不需金鑰，也不呼叫 LLM。

## 開始遊玩

在專案根目錄執行：

```powershell
go run ./cmd/katha new -scenario scenarios/last_voyage.yaml -save saves/voyage.json
```

預設使用劇本的最少玩家數，第一個座位由真人操作，其他座位是假玩家。未指定角色的座位會隨機分配角色，發言順序也會隨機決定，因此真人不一定先開始。問題依各階段的抽卡設定洗牌；隨機結果仍可能碰巧與原順序相同。未指定 `-seed` 時每局使用新種子，指定 `-seed 42` 可重現角色、順序及牌序。

可用 `-players 3` 指定人數、`-human-seat 2` 更換真人座位；`-human-seat 0` 為全假玩家。預設每個已保存的段落後等待按 Enter 才繼續，全 AI 也一樣。批次測試可加 `-auto-advance` 略過段落停頓。假玩家不使用網路或 API。

每次操作接受後自動存檔。輸入 `/quit`、按 Ctrl+C 或輸入結束（EOF）可離開，再從原位置繼續：

```powershell
go run ./cmd/katha resume -save saves/voyage.json
```

`resume` 使用存檔中的劇本快照、座位設定與實際牌序，不需要原 YAML。`new` 不覆寫現有存檔，請選擇新路徑或使用 `resume`。

真人依畫面輸入角色姓名、引導問題答案及故事回答；姓名有專用欄位，劇本無須重複詢問。初始問答是角色私有資料，其他人只會看到姓名。新局只由發言順序中的下一位選擇 `a` 追問或 `p` 略過，最多追問一次，由原回答者回應後換人。角色建立以姓名及全部引導答案作為一次操作，輸入到一半離開的草稿不會成為已接受角色；恢復後會重新詢問該角色。

若寫入失敗，CLI 保留本次候選操作，只允許輸入 `retry` 重試寫入或 `/quit` 離開。重試不重新詢問／產生回答。若尚未寫入就離開，CLI 會明確報錯，磁碟仍保留上一筆成功存檔。

完成後自動匯出到 `<save>.story.md`；也可用 `-export stories/voyage.md` 指定完成時的輸出路徑。隨時匯出已接受的故事：

```powershell
go run ./cmd/katha export -save saves/voyage.json -out stories/voyage.md
```

匯出包含姓名與公開問題、回答、追問及結局，不包含初始問答、角色背景、私有看法或未抽牌序。恢復畫面也只顯示公開故事，另為真人顯示他自己的角色資料。既有輸出內容不同時不覆寫，請指定新路徑；同內容重試匯出可成功。使用 `go run ./cmd/katha new -h` 查看完整選項。

## 驗證

需要 Go 1.27 或更新版本。第一次執行會下載 go.mod 指定的 YAML 套件。

```powershell
go test ./...
go vet ./...
```

測試使用假玩家與本機模擬 HTTP 伺服器，不需真實 API 金鑰，也不呼叫外部／付費 API。執行環境需允許測試程序連線到本機 loopback。

## 套件

- `internal/game`：劇本資料、語意驗證、牌序、角色建立、回合、追問、結局、命令及事件。
- `internal/scenario`：嚴格 YAML 載入器，拒絕未知欄位、重複鍵及多份文件。
- `internal/session`：玩家設定、候選操作、保存成功後提交、存檔版本及故事匯出。
- `internal/player`：玩家轉接介面與可重現的假玩家。
- `internal/llm`、`internal/llm/deepseek`：中立生成介面與 DeepSeek HTTP 轉接層。
- `internal/config`：執行設定 YAML 驗證，與劇本分開。
- `internal/storage`：JSON 存檔、檔案替換與衝突保護。
- `internal/cli`、`cmd/katha`：CLI 操作與啟動入口。
- `scenarios/last_voyage.yaml`：可載入的三人、六回合原創測試劇本。

核心不讀寫檔案或呼叫模型。`scenario.Load` / `LoadFile` 產生 `game.Scenario`，以 `game.New(scenario, players, seed)` 建立引擎。座位可明確指定不同的 RoleID，省略的角色從剩餘角色中隨機分配。TurnOrder 與實際牌序一併保存，恢復時不重新隨機。

以 `Engine.View()` 取得目前玩家、提示與合法操作；呼叫端填入 `Command`，透過 `Apply` 提交。角色建立一次回答該角色所有引導問題，之後依序進入一般回合。每份命令必須有唯一 ID 與目前 Revision。成功後 Revision 增加；失敗則狀態不變。

`Snapshot()` 回傳獨立複本，包含實際牌序、角色、追問排程與已接受操作。`game.Restore()` 核對牌序並重播紀錄，驗證快照內的衍生狀態；只重播已保存資料，不呼叫玩家或模型。引擎由單一 session 依序使用，不提供並行寫入保證。

session 將操作套用到獨立候選引擎，保存成功後才替換目前引擎。存檔包含格式版本、劇本快照及 SHA-256、玩家類型與完整遊戲狀態；載入時驗證版本、角色設定、劇本雜湊及紀錄一致性。雜湊用於偵測意外修改，不是身分驗證。

檔案寫入使用同目錄暫存檔、Sync、關閉，再以重新命名替換，失敗時不先刪除舊檔；另以短期 `.lock` 檔與版本檢查避免不同程序覆寫彼此的存檔。若程序被強制終止留下 `.lock`，請確認沒有遊戲程序正在寫入後，再移除該存檔旁的鎖檔。這裡處理程序中斷；突然斷電時的最終落盤仍取決於作業系統與檔案系統。

## 規則流程

角色建立 → 抽題並回答 → 下一順位玩家追問／略過 → 如有追問，由原回答者回應一次 → 下一回合。結局時每位玩家依本局發言順序回答最終問題，不再追問。

舊存檔保留原來的順序、角色與公平輪替／補充規則，以便核對既有操作紀錄；新的隨機順序與簡化追問適用新局。知識隔離與段落停頓也適用載入舊局後的後續操作。

每位 LLM 只取得自己的角色位置、背景、初始問答、演繹指示與私有看法，以及所有人的姓名與完整公開發言。發言前依新紀錄更新對故事核心及每位其他玩家的看法，和本次操作一起存檔；這些主觀看法不會傳給其他角色，也不會自動公開。玩家可以在一般回答中選擇揭露自己的背景。

## 劇本格式 v1

詳見 [欄位與限制](docs/scenario-format.md) 及 [完整範例](scenarios/last_voyage.yaml)。內容及規則放在劇本；未來的模型、金鑰與生成參數放在執行設定。
