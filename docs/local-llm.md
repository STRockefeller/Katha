# llama-server 本機 LLM

此接口使用 llama-server 的 OpenAI 相容 `POST /v1/chat/completions`，不是 Ollama 原生 API。應用程式不下載模型、不啟動 server，也不在本機失敗後轉用 DeepSeek。

## 啟動你自己的 server

準備已下載的聊天模型 GGUF，依你的安裝路徑執行，例如：

```powershell
llama-server -m C:\Models\your-model.gguf --alias local-model --host 127.0.0.1 --port 8080 -c 16384
```

這裡明確指定 8080 與模型 alias，讓 server 與下方設定一致，不依賴不同版本的預設值。GGUF 路徑請換成你的檔案；模型應支援聊天模板。`-c` 請依模型及記憶體容量調整，應足以放入完整故事、角色資料與生成結果。具體參數以你安裝版本的 `llama-server --help` 及 [官方 server 文件](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md) 為準。

server 載入後，檢查模型清單：

```powershell
Invoke-RestMethod http://127.0.0.1:8080/v1/models
```

## 本機設定

複製 [完整範例](examples/localllm.yaml) 到不受版控的本機 userdata/configs 目錄：

```powershell
Copy-Item docs/examples/localllm.yaml userdata/configs/localllm.yaml
```

若已有個人設定檔，請改用另一個名稱，避免覆寫。

```yaml
schema_version: 2
provider: localllm
base_url: http://127.0.0.1:8080/v1
llm:
  model: local-model
  temperature: 0.8
  max_tokens: 2048
  timeout_seconds: 180
  max_input_bytes: 48000
  max_output_chars: 1200
```

- `base_url` 填 OpenAI 相容 API 的根網址，通常包含 `/v1`，不包含 `/chat/completions`，不可放帳密或 query。
- `model` 必須對應 server 提供的模型名稱或 `--alias`。省略時使用 `local-model`，所以上面的 server 命令也指定相同 alias。
- 本機通常不需金鑰。若 server 設定 `--api-key`，可在 YAML 根層加入 `api_key_env: LOCAL_LLM_API_KEY`，再於啟動 Katha 的環境中設定該變數。檔案及存檔只記住變數名稱，不保存值。不會自動使用 `DEEPSEEK_API_KEY`。
- 不會送出 DeepSeek 專用的 thinking 欄位。請在 server／聊天模板端設定模型需要的推理模式；只使用回應的 message.content，不公開 reasoning_content。
- 使用 JSON Output、非串流回應。模型仍需遵守目前階段的操作與 private_views 契約，格式補正策略與雲端來源相同。

## 開始測試

先做靜態檢查，不必先啟動 server：

```powershell
go run ./cmd/katha validate -config userdata/configs/localllm.yaml -scenario userdata/scenarios/last_voyage.yaml
```

全 AI 本機對局：

```powershell
go run ./cmd/katha new -config userdata/configs/localllm.yaml -human-seat 0 -save saves/local-game.json
```

一名真人加本機 AI，並使用獨立性格池：

```powershell
go run ./cmd/katha new -config userdata/configs/localllm.yaml -players 3 -human-seat 1 -personas userdata/personas/my-personas.yaml -save saves/local-mixed.json
```

也可不用 profile，直接指定來源及位址：

```powershell
go run ./cmd/katha new -backend localllm -base-url http://127.0.0.1:8080/v1 -model local-model -human-seat 0 -save saves/local-direct.json
```

恢復本機遊戲：

```powershell
go run ./cmd/katha resume -save saves/local-game.json
```

`base_url`、模型與驗證環境變數名稱都保存在這一局的快照中。resume 不重新讀 profile；修改位址／模型後需開新局，或讓 server 維持存檔中的位址及 alias。**原本的 DeepSeek 存檔仍使用原來源，不會因為新增本機設定就自動轉換**，測試本機時請用新的存檔。

## 排錯與上下文限制

- 連線失敗：確認 server 已啟動，port 與 `/v1` 路徑一致。程式會保留原回合供重試，不改用其他來源。
- HTTP 404：確認模型 alias 與路徑；不要把完整 `/chat/completions` 填到 base_url。
- HTTP 503：模型可能仍在載入，等完成後再重試。
- HTTP 401／403：確認本機金鑰及 api_key_env；不要把金鑰本身寫入 YAML。
- 逾時：CPU 推論或首次載入可能較慢，可調整 timeout_seconds，最大 600 秒。
- 回應未完整結束：檢查 max_tokens、server 的 context 大小及模型聊天模板。截斷的回應不會保存為故事。
- 本機 context 不是無限：max_input_bytes 只是應用程式的位元組上限，不等於模型 token 數。server 也可能依版本與設定裁切輸入；請將其 context 配置足夠、控制局長，並查看 server 日誌。Katha 本身不摘要或裁切故事。

用量取自相容 API 的 prompt_tokens／completion_tokens／total_tokens，無提供時為零；耗時由客戶端量測。成功操作的 metadata 使用 provider: localllm，私有看法、知識隔離及自動存檔與其他來源共用。

## 查看原始模型回應

若反覆遇到 empty_text、輸出欄位不符或 private_views 缺漏，可直接恢復原局並啟用 -debug：

```powershell
go run ./cmd/katha resume -save saves/local-game.json -debug
```

畫面會顯示 logs/ 下的新 JSONL 路徑，包含原始 HTTP body、送入解析器的 Content 與驗證錯誤，方便區分模型輸出問題和接口／解析問題。日誌含角色私有資料，不要直接當公開故事分享。詳見[私有診斷日誌](authoring.md#私有診斷日誌)。
