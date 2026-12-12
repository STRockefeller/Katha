# LLM 設定 v2

LLM profile 描述「向哪個供應商、用哪種生成參數發出請求」，不描述「有幾個人、誰是真人、個性如何」。同一份 profile 可用於不同劇本、人數、真人座位與性格池。

## 完整範例

```yaml
schema_version: 2
provider: deepseek
llm:
  model: deepseek-flash
  temperature: 0.8
  max_tokens: 2048
  timeout_seconds: 90
  max_input_bytes: 128000
  max_output_chars: 1200
```

可複製 [完整檔案](examples/llm.yaml) 到 `userdata/configs/deepseek.yaml`。本機 userdata/configs 目錄不受版控追蹤。使用 UTF-8，縮排用空白；上限 64 KiB，只接受一份 YAML 文件，未知欄位與重複鍵會被拒絕。

## 欄位

| 欄位 | 必要性／預設 | 限制與用途 |
| --- | --- | --- |
| schema_version | 必填，2 | 舊版 1 需遷移 |
| provider | 必填 | deepseek 或 localllm（llama-server 相容接口） |
| base_url | localllm 選填 | 預設 http://127.0.0.1:8080/v1，保存於本局快照 |
| api_key_env | localllm 選填 | 本機驗證金鑰的環境變數名稱，省略時不送 Authorization |
| llm | 可省略，套用程式預設 | 其中每個省略的欄位也各自使用預設 |
| llm.model | 依來源 | deepseek-flash 或本機 local-model；實際模型／alias 由服務決定 |
| llm.temperature | 0.8 | 0～2，0 是有效覆寫 |
| llm.max_tokens | 2048 | 1～393216，單次生成 token 上限 |
| llm.timeout_seconds | 90 | 1～600，包含讀取回應的 HTTP 呼叫時限 |
| llm.max_input_bytes | 128000 | 1～4194304，system 與 user 訊息內容的 UTF-8 位元組合計 |
| llm.max_output_chars | 1200 | 1～20000，故事正文，或引導答案、goal 與 boundary 合計字元數；固定姓名不計入 |

max_input_bytes 不是精確的 token 數；模型的實際上下文限制仍可能先到。超限時暫停，不截斷或摘要。私有看法另外有合計 2000 字的限制，不占故事正文的 max_output_chars，但仍占 API 生成 token。

不要加入 players、human_seat、role_id、instructions、personas、max_turns 或 api_key。這些不是 profile 欄位：控制方式與回合上限使用開局參數；性格另寫 [性格池](personas.md)；角色背景與問答放 [劇本](scenario-format.md)。

目前每局所有新建 LLM 座位使用同一份有效 profile。支援 DeepSeek 與 [llama-server 本機接口](local-llm.md)；localllm 的模型預設為 local-model，對應 server alias，不會套用 DeepSeek 模型。換來源時劇本、性格池與玩家數設定不需要改寫。其他來源仍需新增對應轉接層。

## 使用與覆寫

```powershell
# 一名真人，其餘使用此 profile
go run ./cmd/katha new -config userdata/configs/deepseek.yaml -players 3 -human-seat 1 -scenario userdata/scenarios/my-story.yaml -save saves/mixed.json
# 全 AI，不需改 profile
go run ./cmd/katha new -config userdata/configs/deepseek.yaml -players 3 -human-seat 0 -scenario userdata/scenarios/my-story.yaml -save saves/all-ai.json
# 開局時指定另一個模型
go run ./cmd/katha new -config userdata/configs/deepseek.yaml -model deepseek-flash -scenario userdata/scenarios/my-story.yaml -save saves/other.json
# 回合上限屬於這局遊戲
go run ./cmd/katha validate -config userdata/configs/deepseek.yaml -scenario userdata/scenarios/my-story.yaml -max-turns 30
```

明確的 -model 覆寫 YAML 模型；-backend fake 可保留檔案供離線測試，但不會呼叫模型。省略 -backend 時，提供 profile 就用其 provider，沒有 profile 就用假玩家。人數仍受劇本 min/max 限制。

## API 金鑰與錯誤處理

DeepSeek 金鑰由啟動程序的 DEEPSEEK_API_KEY 環境變數取得，不寫入 YAML、存檔或故事。具體設定方式見 [README](../README.md)。串接使用 [DeepSeek 官方 Chat Completions API](https://api-docs.deepseek.com/api/create-chat-completion/)，非串流、JSON Output，並關閉 thinking。

每次只呼叫有權發言的玩家。提示只提供當前階段的一份完整 JSON 範例，所有範例都包含必填 private_views，避免模型照著不完整的操作範例輸出。JSON Output 約束 JSON 語法，不代替本地的欄位、操作與故事驗證。

解析先在本地處理無歧義的格式差異：完整 Markdown JSON 外框，或「一份操作物件＋一份僅包含 private_views 的物件」。不從多個衝突操作中挑一個，也不忽略未知欄位或放寬遊戲規則。錯誤會附上簡短代碼，區分缺欄位、JSON 語法、衝突物件及非法操作。

預設遇到可補正的格式／私有看法欄位錯誤時，最多額外呼叫一次。這次使用溫度 0，附上原回應、確切驗證錯誤及相同的完整格式要求。原本合法的 action、text、character 必須保留；補正若改寫這些內容就拒絕。只有補正與所有驗證成功後，才會提交故事與私有看法。

額外呼叫的 token 與耗時會合計顯示，成功操作的用量另記錄 FormatRepairs（0 或 1）。CLI 會明確顯示正在補正。可在 new 或 resume 加上 `-format-repair=false` 關閉額外呼叫。這個選項是本次執行的錯誤處理策略，不改動已保存的模型設定。

逾時、HTTP 錯誤、拒答、未完整結束、越權操作及衝突回應不自動重試。一次補正仍失敗時，也保留原回合，交由使用者輸入 retry 或 /quit。手動 retry 代表再次生成，可能再次計費。存檔失敗時，retry 只重寫同一份候選回答與用量，不再呼叫模型。

CLI 顯示 API 可取得的用量及耗時。已接受操作的模型與用量保存於 generations；失敗嘗試的用量只顯示，不記成已接受故事。保存的有效參數是本局快照，resume 不重新讀取 profile。

## 知識隔離

LLM 取得世界觀、自己的角色與性格、自己的初始問答與私有看法，以及所有人的姓名與公開發言。其他人的角色、性格、初始問答及看法不會送入。每次發言前，以最新公開發言更新對核心與他人的看法，與本次操作一起生成並保存。

追問資料明確標示被追問者與其剛才的公開回答。初始私有資訊只有在玩家自行公開說出後，才成為別人可用的發言紀錄。完整存檔不能直接當 LLM 輸入。

## 從舊版遷移

舊版 schema_version: 1 把 llm、players、backend、instructions 混在同一檔。新程式會明確拒絕此格式，不會默默沿用其中的座位設定。

1. 將模型參數搬到上面的 v2 profile，新增 provider: deepseek。
2. 刪除整個 players 清單。以 -players 決定本局人數，以 -human-seat 決定真人／全 AI。
3. 將通用的性格 instructions 改寫為獨立性格池的 description；不要搬入 persona 的是模型名稱或 backend。
4. 與劇本密切相關的過去、角色關係或初始問題，放回劇本 roles.background／prompts，不要放入模型 profile。
5. 將 llm.max_turns 移到開局的 -max-turns。
6. 執行 validate，再使用新存檔開局。

舊存檔仍可恢復，既有控制方式與演繹指示保留作為該局快照；移除的是個人 profile 的座位耦合，不是清除進行中遊戲的資料。
