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

預設使用劇本的最少玩家數，第一個座位由真人操作，其他座位是假玩家，角色按劇本順序分配。可用 `-players 3` 指定人數、`-human-seat 2` 更換真人座位、`-seed 42` 指定牌序種子；`-human-seat 0` 則自動跑完全假玩家對局。假玩家不使用網路或 API。

每次操作接受後自動存檔。輸入 `/quit`、按 Ctrl+C 或輸入結束（EOF）可離開，再從原位置繼續：

```powershell
go run ./cmd/katha resume -save saves/voyage.json
```

`resume` 使用存檔中的劇本快照、座位設定與實際牌序，不需要原 YAML。`new` 不覆寫現有存檔，請選擇新路徑或使用 `resume`。

真人依畫面輸入角色姓名、引導問題答案及故事回答。輪到追問席位時，輸入 `a` 追問、`s` 補充或 `p` 略過；追問後由原回答者回應一次。角色建立以姓名及全部引導答案作為一次操作，輸入到一半離開的草稿不會成為已接受角色；恢復後會重新詢問該角色。

若寫入失敗，CLI 保留本次候選操作，只允許輸入 `retry` 重試寫入或 `/quit` 離開。重試不重新詢問／產生回答。若尚未寫入就離開，CLI 會明確報錯，磁碟仍保留上一筆成功存檔。

完成後自動匯出到 `<save>.story.md`；也可用 `-export stories/voyage.md` 指定完成時的輸出路徑。隨時匯出已接受的故事：

```powershell
go run ./cmd/katha export -save saves/voyage.json -out stories/voyage.md
```

匯出包含角色、問題、回答、追問、補充與結局，不包含未抽牌序。既有輸出內容不同時不覆寫，請指定新路徑；同內容重試匯出可成功。使用 `go run ./cmd/katha new -h` 查看完整選項。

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

核心不讀寫檔案或呼叫模型。`scenario.Load` / `LoadFile` 產生 `game.Scenario`，以 `game.New(scenario, players, seed)` 建立引擎。每個座位必須指定不同的劇本角色；角色位置由呼叫端分配。

以 `Engine.View()` 取得目前玩家、提示與合法操作；呼叫端填入 `Command`，透過 `Apply` 提交。角色建立一次回答該角色所有引導問題，之後依序進入一般回合。每份命令必須有唯一 ID 與目前 Revision。成功後 Revision 增加；失敗則狀態不變。

`Snapshot()` 回傳獨立複本，包含實際牌序、角色、追問排程與已接受操作。`game.Restore()` 核對牌序並重播紀錄，驗證快照內的衍生狀態；只重播已保存資料，不呼叫玩家或模型。引擎由單一 session 依序使用，不提供並行寫入保證。

session 將操作套用到獨立候選引擎，保存成功後才替換目前引擎。存檔包含格式版本、劇本快照及 SHA-256、玩家類型與完整遊戲狀態；載入時驗證版本、角色設定、劇本雜湊及紀錄一致性。雜湊用於偵測意外修改，不是身分驗證。

檔案寫入使用同目錄暫存檔、Sync、關閉，再以重新命名替換，失敗時不先刪除舊檔；另以短期 `.lock` 檔與版本檢查避免不同程序覆寫彼此的存檔。若程序被強制終止留下 `.lock`，請確認沒有遊戲程序正在寫入後，再移除該存檔旁的鎖檔。這裡處理程序中斷；突然斷電時的最終落盤仍取決於作業系統與檔案系統。

## 規則流程

角色建立 → 抽題並回答 → 一名其他玩家追問／補充／略過 → 如有追問，由原回答者回應一次 → 下一回合。結局時每位玩家依座位順序回答最終問題，不再追問。

追問者排除當前回答者，優先選擇累計獲得機會最少的人；平手時從獨立游標開始依座位順序選擇。分配後推進游標，略過也消耗本次機會。真人與 LLM 適用相同規則。

## 劇本格式 v1

詳見 [欄位與限制](docs/scenario-format.md) 及 [完整範例](scenarios/last_voyage.yaml)。內容及規則放在劇本；未來的模型、金鑰與生成參數放在執行設定。
