# 用 LLM 輔助設計劇本

[scenario-author preset](../presets/scenario-author.md) 是可直接貼給 LLM 的完整指引，包含目前 YAML 格式、欄位在實際遊戲中的用途、公開／私有資訊邊界、劇情留白、誘導題卡及最終取捨的設計方式。它是編劇用提示，不是遊戲中的玩家提示，也不是引擎可讀的 YAML。

## 使用方式

1. 將 preset 全文貼入你選擇的 LLM 的 system prompt；介面不支援時，作為第一則訊息貼入。
2. 接著提供想創作的需求。可先要概念提案，也可直接要完整 YAML。
3. 確認每個 roles 項目都有固定 name，真人與 AI 不再另取名；缺少時須先補齊。將生成結果另存到 `userdata/scenarios/<id>.yaml`，先驗證格式，再試玩。不要用 preset 本身啟動遊戲。

preset 為自包含版本，不需要把整個 repository、完整遊戲存檔或任何 API 金鑰交給生成模型。個人修改版可複製到 `userdata/presets/scenario-author.md`，放在已忽略版控的 userdata 底下；專案內的 presets 目錄保存公開的標準版本。

可以用以下需求起步，未決定的項目直接刪除，不必填完所有格子：

```text
請依照上述 preset，幫我生成一份可用於 Katha 的 scenario YAML。

主題／類型：日常奇幻，帶一點荒謬與惆悵。
核心：一次延宕多年的公開道歉，不把它擬人化成會下令的存在。
玩家容量：3～4 人，提供至少 4 個可任意抽選的位置。
局長：9～12 個一般回合。
希望的張力：有人想被承認，有人怕另一個人被代替發言；也要容許原諒以外的選擇。
留白：誰欠誰、道歉是否可信、角色曾經做了什麼，由玩家建立。
避免：唯一真兇、最後宣布大家其實都在夢裡、每個人都被預設為受害者。
輸出：只給一份 YAML，不先寫遊玩答案；使用 fixed_turns。
```

核心也可以是人物、物件、空間或關係。提供「這個核心有什麼獨特作用」比只給類型標籤更有幫助，例如「一份能替人洗清嫌疑、但也會暴露別人隱私的錄音」，不只是「神秘物件」。不要把設計需求裡的所有解說原封不動塞進 premise。

## 驗證與試玩

在專案根目錄執行，路徑換成實際生成的檔案：

```powershell
go run ./cmd/katha validate -scenario userdata/scenarios/my-scenario.yaml -players 3
go run ./cmd/katha new -scenario userdata/scenarios/my-scenario.yaml -backend fake -human-seat 0 -seed 101 -auto-advance -save saves/my-scenario-check.json
```

假玩家只檢查流程，不會演出有意義的角色選擇。要試玩實際故事，可使用已配置的本機模型；API 位址由自己的設定檔決定：

```powershell
go run ./cmd/katha new -scenario userdata/scenarios/my-scenario.yaml -config userdata/configs/localllm.yaml -players 3 -human-seat 0 -save saves/my-scenario-play.json
```

save 路徑需尚未存在。若生成的總回合超過預設 LLM 安全上限 24，需明確調整開局的 `-max-turns`，不是在 scenario 新增未知欄位。修改 YAML 後要開新局，resume 使用原快照。

遇到驗證錯誤，把錯誤欄位路徑與相關 YAML 交回生成模型修正。格式驗證不會證明核心鮮明、題目有趣或結局糾結。試玩時另外檢查：角色是否有不同的依賴、問題是否造成可回應的要求與後果，以及最後選擇是否真的犧牲了什麼。

完整格式參考見 [scenario 指南](scenario-format.md)。preset 內也附有一份以公共浴場為空間核心的完整 YAML，供核對格式與設計手法；不應讓所有生成結果都沿用同一種閉館倒數故事。
