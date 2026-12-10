# 使用者資源撰寫指南

先決定要改的是「模型怎麼生成」、「誰來玩」、「玩家的性格」，還是「故事與規則」。四者分開，換模型不需要重新撰寫性格或劇本，改成全 AI 也不需要修改 LLM 設定。

## 檔案位置與版控

| 位置 | 用途 | 預設追蹤 |
| --- | --- | --- |
| `configs/*.yaml` | 個人 LLM 連線／生成設定 | 否 |
| `personas/*.yaml` | 個人性格池 | 否 |
| `scenarios/*.yaml` | 個人劇本 | 否 |
| `saves/` | 完整內部存檔，含私有角色資料 | 否 |
| `stories/` | 公開故事匯出 | 否 |
| `docs/examples/` | 專案提供的公開範例與測試資料 | 是 |

忽略規則只涵蓋上述根目錄。在其他位置存個人檔案時，需自行確認該位置的版控規則。`docs/examples/` 是發佈範例，個人內容請先複製到本機目錄再修改。移除追蹤不會抹除過去的 Git 提交。

## 建立一套自己的遊戲

1. 複製 [LLM 範例](examples/llm.yaml) 到 `configs/my-llm.yaml`。只調整供應商、模型、溫度、token、時間或長度限制。
2. 複製 [劇本範例](examples/scenario.yaml) 到 `scenarios/my-story.yaml`。先修改 id、版本、標題、世界觀及核心人物，再修改角色與題卡。
3. 如果要加入可重用的性格，複製 [性格範例](examples/personas.yaml) 到 `personas/my-personas.yaml`。不要把座位、模型或真人標記寫進去；不需要這層時可省略。
4. 使用 validate 檢查，接著用假玩家跑完流程，最後才用真實 API 試玩故事品質。

```powershell
go run ./cmd/katha validate -scenario scenarios/my-story.yaml -config configs/my-llm.yaml -personas personas/my-personas.yaml -players 3
go run ./cmd/katha new -scenario scenarios/my-story.yaml -backend fake -players 3 -human-seat 0 -personas personas/my-personas.yaml -auto-advance -save saves/test.json
```

validate 也可只檢查其中一種檔案：

```powershell
go run ./cmd/katha validate -config configs/my-llm.yaml
go run ./cmd/katha validate -personas personas/my-personas.yaml
go run ./cmd/katha validate -scenario scenarios/my-story.yaml
```

它會檢查格式、引用與靜態限制；不呼叫 API，不能驗證帳戶餘額、模型實際可用性或敘事品質。

## 每局由命令列決定的項目

| new 參數 | 預設 | 說明 |
| --- | --- | --- |
| `-scenario` | scenarios/last_voyage.yaml | 本局劇本；乾淨下載後請先複製範例，或明確指定路徑 |
| `-config` | 不讀設定檔 | LLM profile；提供時自動玩家預設使用其 provider |
| `-backend` | 無 config 時為 fake | 自動玩家來源；明確指定時覆寫 profile，支援 fake、deepseek、localllm |
| `-model` | 依來源 | deepseek-flash 或 local-model；明確指定時覆寫 profile 的模型 |
| `-base-url` | localllm 為 http://127.0.0.1:8080/v1 | 只供本機相容接口使用，覆寫 profile 位址 |
| `-players` | 劇本 players.min | 本局人數，必須在劇本允許範圍 |
| `-human-seat` | 1 | 真人座位，1 起算；0 為全 AI／假玩家 |
| `-personas` | 不使用性格池 | 可選，從獨立池抽選，真人與 AI 都適用 |
| `-max-turns` | 24 | LLM 一般回合安全上限，須涵蓋劇本最晚結局 |
| `-seed` | 每局新亂數 | 明確指定可重現角色、性格、發言順序與牌序，不保證模型文字相同 |
| `-save` | saves/game.json | 新遊戲不得覆寫既有存檔 |
| `-export` | `<save>.story.md` | 完成時匯出公開故事 |
| `-auto-advance` | false | true 時省略段落等待，仍會等待真人輸入與錯誤重試選擇 |
| `-format-repair` | true | 可補正的輸出格式錯誤最多額外呼叫一次，保留合法故事；false 可關閉，resume 同樣適用 |

優先順序是程式預設 → LLM profile → 明確提供的命令列覆寫。人數與控制方式只有命令列選擇，不再從 LLM profile 推導。真人座位是控制方式的編號，不是第一位發言者。

```powershell
# 同一套檔案，真人＋兩名 LLM
go run ./cmd/katha new -scenario scenarios/my-story.yaml -config configs/my-llm.yaml -players 3 -human-seat 1 -save saves/mixed.json
# 同一套檔案，全 LLM
go run ./cmd/katha new -scenario scenarios/my-story.yaml -config configs/my-llm.yaml -players 3 -human-seat 0 -save saves/all-ai.json
# 保留性格與劇本，改用離線假玩家
go run ./cmd/katha new -scenario scenarios/my-story.yaml -config configs/my-llm.yaml -personas personas/my-personas.yaml -backend fake -human-seat 0 -save saves/offline.json
```

劇本的 min/max 是內容能支援的人數範圍，仍需要定義；它不是這一局固定要用的人數。想玩五人時，劇本必須允許五人並提供至少五個角色位置。

## 修改後如何生效

新局會複製本次使用的劇本、控制方式、有效生成參數、已分配性格與牌序到存檔。修改原 YAML 只影響新局。resume 保留進度與當時的設定，不支援中途用另一份設定改寫已有故事。

劇本、角色問答及性格可以包含私有資訊。公開匯出只包含姓名與已公開的發言；完整 JSON 存檔包含所有角色私有資料與看法，不能直接拿來當某位 LLM 的上下文。

## 常見錯誤

- `field players not found` 或設定 v2 錯誤：使用了舊版混合設定，請依 [遷移步驟](llm-config.md#從舊版遷移) 拆開。
- `players must be between ...`：修改開局人數，或補足劇本角色後調整劇本 min/max。
- `max-turns must cover ...`：設定的回合上限太低；增加 CLI 上限，或縮短劇本，不要改成另一種結局來掩蓋錯誤。
- `unknown card ID`：檢查 stages.deck 與 cards.id 是否一致，大小寫也必須一致。
- `card already referenced`：同一張卡不能在同階段或跨階段重複引用。需要相同文字時建立另一個 ID。
- 找不到預設劇本：個人檔案不隨 Git 發佈，先複製範例或指定 `-scenario`。
- 修改 YAML 後 resume 仍是原內容：這是存檔快照的預期行為；請開新局。
- API 錯誤：validate 不會驗證帳戶與網路；先檢查環境變數、餘額與模型名稱。不要把金鑰貼進 YAML。
