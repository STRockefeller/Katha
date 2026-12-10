# LLM 執行設定 v1

執行設定控制座位與生成方式，劇本 YAML 控制故事及規則。用 `new -config <path>` 載入，不能與 `-players`、`-human-seat`、`-backend` 或 `-model` 混用；可與 `-scenario`、`-save`、`-seed` 及 `-export` 搭配。

完整範例見 [configs/deepseek.yaml](../configs/deepseek.yaml)。檔案上限為 64 KiB，拒絕未知欄位、多份文件與不支援的格式版本。金鑰只能從 `DEEPSEEK_API_KEY` 環境變數讀取；沒有 `api_key` 設定欄位。

## 共用 LLM 預設值

| llm 欄位 | 預設 | 意義 |
| --- | --- | --- |
| model | deepseek-flash | DeepSeek 模型名稱，實際可用性由供應商決定 |
| temperature | 0.8 | 0～2，允許 0 |
| max_tokens | 2048 | 單次生成 token 上限，1～393216 |
| timeout_seconds | 90 | 整次 HTTP 呼叫時限，1～600 秒 |
| max_input_bytes | 128000 | system 與 user 訊息內容的 UTF-8 位元組合計上限，最高 4 MiB |
| max_output_chars | 1200 | 正文或角色姓名與所有引導答案的 Unicode 字元合計上限，最高 20000 |
| max_turns | 24 | 一般回合安全上限，1～1000；開局須足以涵蓋劇本最晚可能的結局 |

缺少欄位時使用預設值。max_input_bytes 是本地大小限制，不是精確 token 計算；模型自己的上下文限制仍可能先到。完整紀錄超出本地上限時會在送出前暫停，供應商拒絕過長上下文時也不推進遊戲。程式不截斷、不摘要，也不默默更換模型。

## 每位玩家

players 陣列決定座位順序。id 必須非空且唯一；backend 可為 manual、fake、deepseek，最多一名 manual。role_id 指定劇本角色位置，省略時按座位使用對應角色；每位玩家須分配不同角色。人數須符合劇本限制。

deepseek 玩家可另指定 model、temperature、max_tokens，覆寫共用預設；instructions 為該玩家的額外演繹指示。0 溫度有效；max_tokens 省略或為 0 時繼承共用值。每個玩家的完整有效設定會保存於本局存檔。修改原設定檔只影響新局。

## 上下文與操作驗證

每次生成提供世界觀、所有已分配的公開角色位置及角色介紹、完整已接受故事、目前座位、目前問題與合法操作。角色指示放在 system 訊息；故事放在 user 訊息的 JSON 資料中。未抽出的卡牌文字、實際牌序、存檔雜湊與 API 金鑰不送給模型。

使用 Chat Completions、JSON Output、非串流模式，並明確關閉 thinking。參數及支援模型依 [DeepSeek 官方文件](https://api-docs.deepseek.com/api/create-chat-completion/) 核對。

模型只能回傳目前允許的操作 JSON。程式驗證操作、空白、欄位、角色答案數量及長度，再由遊戲核心驗證狀態轉移。未完整結束、拒答或無效的回答不會存為故事。JSON Output 不能取代本地語意驗證。

## 用量、恢復與錯誤

API 回應可取得的輸入／輸出 token 數與耗時會顯示於 CLI。成功接受的操作會在存檔 generations 中保存命令 ID、玩家、供應商、模型及用量；它們與操作本身在同一次存檔提交。無效／失敗嘗試的可用用量僅顯示在 CLI，不會被記成已接受操作；供應商仍可能對這些嘗試計費。

逾時、HTTP 錯誤、拒答與格式錯誤不會重抽卡或消耗發言機會。retry 是使用者明確要求的重新呼叫，不做背景自動重試。存檔寫入失敗時保留候選回答及用量，retry 只寫入同一份候選結果。

存檔包含有效的生成設定，不含 API 金鑰、供應商原始錯誤本文、推理內容或原始 HTTP 回應。恢復時只重播已接受操作來驗證狀態，不呼叫模型；繼續到下一個尚未回答的 LLM 操作才生成新內容。舊版假玩家存檔仍可載入。

整合測試以本機模擬 DeepSeek 驗證一名真人＋兩名 LLM、全 LLM、兩種結局、錯誤重試、存檔失敗與恢復。真實連線與故事品質需要使用自己的 API 金鑰實際試玩確認。
