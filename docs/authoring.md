# 使用者資源撰寫指南

先決定要改的是「模型怎麼生成」、「誰來玩」、「玩家的性格」，還是「故事與規則」。四者分開，換模型不需要重新撰寫性格或劇本，改成全 AI 也不需要修改 LLM 設定。

## 檔案位置與版控

| 位置 | 用途 | 預設追蹤 |
| --- | --- | --- |
| `userdata/configs/*.yaml` | 個人 LLM 連線／生成設定 | 否 |
| `userdata/personas/*.yaml` | 個人性格池 | 否 |
| `userdata/scenarios/*.yaml` | 個人劇本 | 否 |
| `saves/` | 完整內部存檔，含私有角色資料 | 否 |
| `stories/` | 公開故事匯出 | 否 |
| `logs/` | 私有 debug JSONL：提示、原始回答、驗證過程 | 否 |
| `docs/examples/` | 專案提供的公開範例與測試資料 | 是 |

忽略規則只涵蓋上述根目錄。在其他位置存個人檔案時，需自行確認該位置的版控規則。`docs/examples/` 是發佈範例，個人內容請先複製到本機目錄再修改。移除追蹤不會抹除過去的 Git 提交。

## 集中管理個人資源

個人可編輯資源統一放在專案根目錄的 `userdata/`：LLM profile 放 `userdata/configs/`，性格池放 `userdata/personas/`，劇本放 `userdata/scenarios/`。整個資料夾不受版控；公開範例仍在 `docs/examples/`，存檔與故事仍在 `saves/`、`stories/`。

舊專案將根目錄的 `configs/`、`personas/`、`scenarios/` 分別搬入 `userdata/` 即可，檔案內容不需修改。若新舊位置已有同名檔，先檢查或改名，勿直接覆寫。同步更新自己保存的啟動指令、腳本或捷徑；程式不會自動搜尋舊路徑。CLI 路徑仍相對於目前工作目錄，也可提供絕對路徑。

`new` 的預設劇本路徑改為 `userdata/scenarios/last_voyage.yaml`；LLM 設定與性格池仍須明確用 `-config`、`-personas` 指定。舊存檔內嵌的設定、劇本及性格快照不受影響，`resume` 不需要原始 YAML。舊根目錄的忽略規則保留，避免尚未搬移的私有資料意外進入版控。

想先請 LLM 協助編劇，可使用[完整的劇本生成 preset](scenario-generation.md)。它涵蓋格式與設計方法，生成結果仍需依下方流程驗證與試玩。

## 建立一套自己的遊戲

1. 複製 [LLM 範例](examples/llm.yaml) 到 `userdata/configs/my-llm.yaml`。只調整供應商、模型、溫度、token、時間或長度限制。
2. 複製 [劇本範例](examples/scenario.yaml) 到 `userdata/scenarios/my-story.yaml`。先修改 id、版本、標題、世界觀及核心人物，再修改角色與題卡。
3. 如果要加入可重用的性格，複製 [性格範例](examples/personas.yaml) 到 `userdata/personas/my-personas.yaml`。不要把座位、模型或真人標記寫進去；不需要這層時可省略。
4. 使用 validate 檢查，接著用假玩家跑完流程，最後才用真實 API 試玩故事品質。

```powershell
go run ./cmd/katha validate -scenario userdata/scenarios/my-story.yaml -config userdata/configs/my-llm.yaml -personas userdata/personas/my-personas.yaml -players 3
go run ./cmd/katha new -scenario userdata/scenarios/my-story.yaml -backend fake -players 3 -human-seat 0 -personas userdata/personas/my-personas.yaml -auto-advance -save saves/test.json
```

validate 也可只檢查其中一種檔案：

```powershell
go run ./cmd/katha validate -config userdata/configs/my-llm.yaml
go run ./cmd/katha validate -personas userdata/personas/my-personas.yaml
go run ./cmd/katha validate -scenario userdata/scenarios/my-story.yaml
```

它會檢查格式、引用與靜態限制；不呼叫 API，不能驗證帳戶餘額、模型實際可用性或敘事品質。

## 每局由命令列決定的項目

| new 參數 | 預設 | 說明 |
| --- | --- | --- |
| `-scenario` | userdata/scenarios/last_voyage.yaml | 本局劇本；乾淨下載後請先複製範例，或明確指定路徑 |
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
| `-format-repair` | true | 可補正的輸出格式錯誤最多額外呼叫一次，保留合法故事；追問選 ask 卻漏 text 時可補齊一次；false 可關閉，resume 同樣適用 |
| `-debug` | false | new／resume 自動建立 logs/katha-時間-亂數.jsonl，不改變模型參數或增加呼叫 |
| `-debug-log` | 不指定 | 指定新的 JSONL 檔案並啟用 debug；既有檔案拒絕覆寫 |

優先順序是程式預設 → LLM profile → 明確提供的命令列覆寫。人數與控制方式只有命令列選擇，不再從 LLM profile 推導。真人座位是控制方式的編號，不是第一位發言者。

```powershell
# 同一套檔案，真人＋兩名 LLM
go run ./cmd/katha new -scenario userdata/scenarios/my-story.yaml -config userdata/configs/my-llm.yaml -players 3 -human-seat 1 -save saves/mixed.json
# 同一套檔案，全 LLM
go run ./cmd/katha new -scenario userdata/scenarios/my-story.yaml -config userdata/configs/my-llm.yaml -players 3 -human-seat 0 -save saves/all-ai.json
# 保留性格與劇本，改用離線假玩家
go run ./cmd/katha new -scenario userdata/scenarios/my-story.yaml -config userdata/configs/my-llm.yaml -personas userdata/personas/my-personas.yaml -backend fake -human-seat 0 -save saves/offline.json
```

劇本的 min/max 是內容能支援的人數範圍，仍需要定義；它不是這一局固定要用的人數。想玩五人時，劇本必須允許五人並提供至少五個角色位置。

## 修改後如何生效

新局會複製本次使用的劇本、控制方式、有效生成參數、已分配性格與牌序到存檔。修改原 YAML 只影響新局。resume 保留進度與當時的設定，不支援中途用另一份設定改寫已有故事。

劇本、角色問答及性格可以包含私有資訊。公開匯出包含姓名、public_facts 與已公開的發言；完整 JSON 存檔包含所有角色私有資料與看法，不能直接拿來當某位 LLM 的上下文。

## 常見錯誤

- `field players not found` 或設定 v2 錯誤：使用了舊版混合設定，請依 [遷移步驟](llm-config.md#從舊版遷移) 拆開。
- `players must be between ...`：修改開局人數，或補足劇本角色後調整劇本 min/max。
- `max-turns must cover ...`：設定的回合上限太低；增加 CLI 上限，或縮短劇本，不要改成另一種結局來掩蓋錯誤。
- `unknown card ID`：檢查 stages.deck 與 cards.id 是否一致，大小寫也必須一致。
- `card already referenced`：同一張卡不能在同階段或跨階段重複引用。需要相同文字時建立另一個 ID。
- 找不到預設劇本：個人檔案不隨 Git 發佈，先複製範例或指定 `-scenario`。
- 修改 YAML 後 resume 仍是原內容：這是存檔快照的預期行為；請開新局。
- API 錯誤：validate 不會驗證帳戶與網路；先檢查環境變數、餘額與模型名稱。不要把金鑰貼進 YAML。

## 讓角色有事可爭，而不只是語氣不同

強烈形容詞不等於戲劇張力。「永遠懷疑」「極端情緒化」「只看利益」可能只產生三種抽象評論。先給每人可演出的處境，再用性格決定他如何面對。

| 層次 | 建議寫法 | 避免 |
| --- | --- | --- |
| 公開世界 premise | 共同知道的期限、資源、互斥任務，核心人物已宣布的具體行動 | 只有末日氣氛，沒有會失去什麼 |
| 公開角色 public_facts | 工作、可見裝備、外貌 | 偷藏的動機或未公開真相 |
| 私有初始 prompts | 問玩家想帶回什麼、欠誰什麼、隱瞞哪件事、何時會拒絕 | 只問這趟旅程有什麼意義 |
| persona.description | 遇到何種壓力會要求、拒絕或讓步；什麼會讓他改變 | 無條件製造衝突、永遠不接受證據 |
| 題卡 | 讓前述目標遭遇阻礙，要求具體決定與代價 | 不斷解釋同一理念或回憶而無後果 |
| 結局 | 所有選項各有可理解的收益與損失，容許不同答案 | 暗示追隨核心才是正確答案 |

新版航程範例讓船能載下全部玩家，衝突是「救援往返四十分鐘，但離港只剩三十分鐘」，而不是憑空推定船位不足。離開保住返航機會卻放棄救援；留下可以救人或完成私事，卻失去船的退路。時間與燃料是敘事設定，規則引擎目前不計時、不扣燃料，也不裁定救援成功；最終題會建立抵岸情境。不要把這些描述誤認為已實作的資源模擬。

### 初始問答如何產生張力

用「具體目標＋依賴關係＋代價＋底線」引導回答。例如：「船長答應替你帶回什麼？她改做救援後，這個承諾為何無法同時完成？你願意等到什麼時候？」答案仍由角色創造，不需作者預先指定兇手或固定背叛。

秘密應有揭露後的風險，也應可能透過公開發言被逐步發現；不必強制人人都有致命秘密，不必規定第一輪絕對不能說。作者寫在 prompts 裡的問題及其回答仍只給本人；已透過回答公開的資訊才是共同故事。不要為了「交織故事」讓另一位角色直接知道這些答案。

### 性格要能作選擇，也能改變

「除非有無可辯駁的論據，否則永遠認為是謊言」很容易卡成重複質疑；「受委屈必然爆發到最高潮」也可能每輪都搶走節奏。改寫為可見的行為與改變條件，例如：「沒有交代就拒絕幫忙；看到對方先承擔損失，才願意重新談條件」。保留想得到的東西與不想失去的東西，讓妥協也有戲。

語氣可以放 persona，但不以職業推定智力或口音。短句、直接要求、避談感受等表達習慣，比所有角色共用一份抽象詞黑名單更有辨識度。

### 追問要有角色自己的理由

優先從公開內容找利害、矛盾與尚未回答的事情。例如，對方已說要等救援，可以問「我替你等，錯過離港後你打算怎麼把我們帶回去？」；若對方已說三個月前船長接住箱子，再問哪個日常舉動最體貼，只會重播同一段。

帶刺的提問可以成立，但「你是不是藏了接應船」不能自動讓接應船成為事實。被問者能否認、拒答或反問其前提。沒有自然問題就 pass，不設每輪必吵的配額。

### 確認設定真的生效

開局請明確帶上 `-personas userdata/personas/my-personas.yaml`；未提供就沒有性格池。修改 YAML 後要開新局，resume 使用存檔裡的劇本與已分配性格。公開故事刻意不顯示私有性格，不能只憑匯出文字判斷分配是否成功；可在自己的本機完整存檔檢查各座位的 Persona，勿把整份檔案交給其他玩家。

```powershell
go run ./cmd/katha new -scenario docs/examples/scenario.yaml -personas docs/examples/personas.yaml -config userdata/configs/localllm.yaml -human-seat 0 -save saves/tension-test.json
```

用同一套劇本與性格、幾個不同 seed 試新局。觀察是否出現具體目標、需要別人回答的要求、具體損失、既有元素的新後果，以及結局是否延續各自的處境；不是把吵架次數或離開人數當作成功分數。全員留下也可能是好結局，問題在於理由有沒有各自的根據與代價。

目前完整公開發言已在每次模型上下文內；本次沒有加入自動抽取的世界黑板。把推測抽成「客觀事實」會放大錯誤，強迫每輪引用也可能加重復讀。本次先由提示鼓勵使用既有事件的後果，沒有增加評審 API 呼叫或文風不合格重試。模型能否遵循仍須實際試玩，格式測試不能證明故事品質。

### 小模型試玩後的補充

性格裡反覆出現的抽象詞，可能變成模型的整局主題。若「渴望被重視」讓角色每輪都在解釋存在感，可改成「不肯獨自承擔損失；會要求對方也付出，否則撤回協助」，把情緒轉成可演的要求。初始題目也應明問具名的人、實物、承諾與具體損失，不只用「想保住什麼」。

本地模型試玩發現，縮短共用提示、在完整故事後附上當前階段的簡短任務，有助於降低發言長度，但不能保證模型不重問、不同質化或不杜撰他人的私有內容。提示不替代知識隔離；程式仍只提供公開紀錄與本人私有資料，也不會把模型的猜測提升為客觀世界事實。

## 2026-12-10 本地模型實測

使用本機 `http://127.0.0.1:8081/v1`，server 回報模型為 `Gemma-4-E4B-Uncensored-HauhauCS-Aggressive-Q4_K_M.gguf`。沿用使用者設定：temperature 0.8、max_tokens 2048、timeout 180 秒、max_input_bytes 48000、max_output_chars 1200。全部是三名 LLM、六個一般回合的新局，明確載入範例劇本與性格池；沒有呼叫雲端模型。

共完成四局，期間調整兩輪。seed 101 的前後局使用相同遊戲種子；模型生成未固定 sampling seed，因此不保證相同輸出。劇本與性格也有隨試玩修改，這是探索性比較，不是只改一項變數的實驗。

| 局別 | seed | 公開發言平均字元 | 追問平均字元 | 含「還是」的追問 | 略過／追問機會 | 未接受輸出次數 |
| --- | --- | --- | --- | --- | --- | --- |
| 修改前 | 101 | 191.7 | 95.5 | 4／6 | 0／6 | 0 |
| 第一輪修正 | 101 | 64.2 | 23.2 | 0／6 | 0／6 | 2 |
| 第一輪修正 | 202 | 63.3 | 22.0 | 0／6 | 0／6 | 2 |
| 第二輪修正 | 303 | 64.1 | 21.8 | 0／6 | 0／6 | 1 |

字元以已接受的公開 text 計算，包含標點、不含題目、建角私有答案與 private_views。「含還是」只是可重算的字面指標，不等於追問品質分數。所有局最終存檔都是 finished；出錯後從原回合有限次重試，未丟棄或重開失敗局。第一輪兩局的自動格式補正分別出現一、二次，第二輪出現二次；「未接受輸出」另計補正後仍失敗、空正文或非法行動等需要 retry 的事件，不能把短發言誤當成整體可靠性提升。

### 確實改善的部分

- 縮短共用提示，依階段提供短任務，並在完整公開紀錄後加入 turn_guidance。故事與本人私有資料沒有被摘要或刪除。
- 建角明問具名的人或實物；性格把「希望被重視」轉成「不肯獨自承擔損失，會要求互惠或撤回協助」。第二輪三名角色都取了個人姓名，目標分別涉及勘測報告、老金與古銅星盤，而不是只有三種抽象理念。
- 修改前的三個結局都複製了等待船長轉動銅哨的宣言，結局間最長連續相同片段有 90 字。後三局分別降為 13、11、11 字（兩兩比較 Unicode 字元的最長連續相同片段；不表示語意完全不同）。
- 第一輪 seed 101 出現一人留下、兩人離開；另外兩局雖然全員選離開，理由仍分別涉及不同的人與物，不能單用選項人數判定好壞。

### 仍未改善到可稱穩定有趣的部分

- 四局共 24 次追問機會，全都選 ask，沒有一次 pass。題目變短了，但仍會重問已說過的條件，或問與自身決定無關的問題。
- 角色會把自己的讓步寫成對別人的要求，例如「為了讓他同行，我願意讓他接受時間表」，並未真正付出代價。
- 第一輪仍有「被重視的位置」「確定性」等抽象目標，以及臨時多出燃料、十幾分鐘接駁等企圖繞過困境的設定。第二輪仍有不合理因果及時間、物件歸屬混淆。
- 第二輪夏荷原本要保住老金，卻被問到江的星盤時接成自己的家族故事。這顯示角色歸屬理解有問題，不等於其他角色的私有資料被程式傳入；上下文仍只提供本人私有資料、大家的 public_facts 與公開發言。模型自行杜撰的箱中物或他人動機也不會因此被升格為世界事實。

另外重播第二輪 revision 17 的同一個回應追問：修改前一次仍沿用江的家族動機；嘗試將本人初始答案及性格移到輸入最後並明寫本回合身分，調整後兩次仍犯相同錯誤。這三次探測不修改原存檔；為隔離公開歷史與本人初始資料的影響，未帶入後來的私有看法，並非完全複製原始 API 請求。此身分排序改動未見效果，已撤回，沒有混入最終版本。

這批結果支持保留「較短提示、每階段任務、具體建角、可演出的性格」，但不能宣稱衝突或追問品質已解決。若後續繼續設計，值得驗證獨立保存的個人目標／底線、帶發言者歸屬的公開事實，以及更清楚的個人決策輸入；這些目前尚未實作。本次未加入強制吵架配額、詞彙黑名單驗證、文風自動重試或額外評審模型。

### 本機試玩材料

完整存檔、公開故事、CLI 日誌、計算指標的 metrics.py，以及最後範例與提示快照，都放在忽略版控的 `.tmp/playtest-20261210/`。主要公開故事是 `baseline-101.json.story.md`、`revised-101.json.story.md`、`revised-202.json.story.md`、`final-303.json.story.md`。完整 JSON 與 probe 請求包含私有資料，供本人除錯，不要當作公開故事分享。

可重算字數及錯誤統計：

```powershell
python .tmp/playtest-20261210/metrics.py
```

目前版本可再開新局（save 路徑必須尚未存在）：

```powershell
go run ./cmd/katha new -scenario docs/examples/scenario.yaml -personas docs/examples/personas.yaml -config userdata/configs/localllm.yaml -human-seat 0 -seed 404 -auto-advance -save saves/tension-404.json
```

## 2026-12-11 角色記憶與歸屬實測

新增的私有目標與底線是建角基準，與初始答案分開保存，只有本人可讀。真人建角會多兩個輸入；LLM 在 character.goal／boundary 提供。舊存檔仍可讀，欄位缺省保持空白，不自動猜測。公開人物／物件則由劇本 roles.public_entities 或公開發言的 entity_mentions 建立來源記錄；清單只從已接受的公開資料重建。詳見[公開關聯格式](scenario-format.md#公開人物與物件的關聯)與[個人目標與底線](personas.md#個人目標與底線)。

提示順序改為先提供完整共同故事、發言者姓名與 revision、公開歸屬清單及問者，再提供本人角色、初始答案、性格、identity_anchor 與當前任務。回應追問同時標示問者與原回答者。private_goal／private_boundary 不放進公開玩家名單，公開匯出也不包含它們。後來的轉述不會自動覆蓋先前的關聯，同名人物／物件與多名玩家有關時只標示 multiple_players，保留歧義，不自行判定誰對誰錯。

沿用本地 Gemma-4-E4B 衍生 Q4_K_M 模型、temperature 0.8、max_tokens 2048，API 為 127.0.0.1:8081/v1。針對前一天的星盤混淆案例重播原有公開歷史：夏荷的目標是老金，而古銅星盤與江有關。為測試資料結構，測試程式人工補上這兩筆有原句來源的關聯，以及本人的目標／底線；這些是受控標註，不代表模型已能自動從舊存檔抽取正確記憶。其他玩家的私有目標使用測試標記，請求送出前確認不含這些標記。

結果如下：

- 舊提示的對照仍把江的家族動機接成自己的。
- 同一份結構資料分別放在輸入前端或尾端，模型仍常用「我們家族」「我表哥」接續他人的故事。曾有一次文字指出星盤是江的，但輸出格式未通過，不算成功操作。
- 初版輸入、輸出欄位名稱過於相近，模型會把整份來源清單照抄到輸出。因此已分成輸入 public_entity_ledger、輸出 entity_mentions，且建角階段不要求公開記錄。
- 新局 seed 606 在改正建角格式後，成功建立三名角色並持久保存各自目標、底線。之後能接受一段正文及兩筆有原句的註記，但仍把「四十分鐘的航程」分成 object，顯示原句驗證不能保證語意分類正確。
- 無有效來源的可選註記會被丟棄、顯示警告並保留合法正文；不另為註記呼叫模型。規則核心仍嚴格拒絕直接提交的無效註記。整份 JSON 型別錯誤或其他必要欄位錯誤仍可能需要格式補正。
- 最後繼續測試時，第一個追問連續兩次選 ask 卻沒給 text，已按設定停止。存檔停在 revision 4／follow_up，沒有宣稱完成整局，也沒有為取得漂亮結果無限重試。

這些結果確認了保存、隔離與來源追溯的程式行為；沒有證明提示順序足以解決這個本地模型的語意混淆。前後順序的樣本少、生成未固定 sampling seed，也不作統計上的優劣結論。後續換模型可沿用此結構重測，不需要把其他人的私有資料交給模型。

測試材料在不受版控的 `.tmp/identity-20261211/`：control、front／tail、v2／v3 的請求與原始回應、probe 程式，以及 game-606.json 與各次 CLI 日誌。請求及完整存檔包含私有資料，只供本人除錯。原始歷史存檔未被改寫；測試不呼叫雲端服務。若要繼續未完成局：

```powershell
go run ./cmd/katha resume -save .tmp/identity-20261211/game-606.json
```

## 2026-12-11 回合指引與提示對照實驗

已實作：固定機率的追問機會、每回合一個連結方向、可選基調、主觀看法開關、XML 提示分區、明確的發言者標示，以及結局封存後共同揭露。預設追問機率 0.5，基調不啟用，主觀看法暫保留為 true；沒有因單一樣本就宣稱主觀看法必要或無用。完整設定與恢復相容性見[回合敘事選項](scenario-format.md#回合敘事選項-play)。

實驗使用相同本地 Gemma-4-E4B 衍生模型、temperature 0.8、max_tokens 2048。對同一段既有公開歷史與人工標註的個人目標、物件歸屬作六個單次呼叫；禁用自動格式補正，不修改原始存檔，不呼叫額外摘要模型。前四項重播同一個星盤追問，後兩項使用同一個「願意犧牲什麼」問題。模型採樣未固定 seed，樣本不足以證明因果或統計優劣。 此次沒有重建前幾輪的持續主觀看法，開啟條件的 own_perspective 仍為空；因此主要比較生成看法的任務負擔，不能評估累積主觀記憶的長期收益。

| 條件 | 輸入 tokens | 輸出 tokens | 本次觀察 |
| --- | --- | --- | --- |
| 看法開啟／plain／raw | 3685 | 1284 | 解釋星盤的家族地位，未指出問錯人 |
| 看法關閉／plain／raw | 3483 | 495 | 仍說自己會盯緊星盤，歸屬問題未解決 |
| 看法關閉／XML／raw | 3515 | 1116 | 仍把星盤接成自己的責任，XML 單獨未改善 |
| 看法關閉／XML／發言者標示 | 3917 | 1049 | 用「江說」歸因，這次較清楚，但沒有否認錯誤前提 |
| 同上／光明基調 | 3772 | 1098 | 為星盤接受時間承諾讓步，溫暖與羈絆不明顯 |
| 同上／陰影基調 | 3777 | 1169 | 出現「心頭很緊」，但仍圍繞同一個時間承諾 |

六次輸出都通過操作格式驗證；這不表示敘事正確。停用看法在該對照中減少輸入與輸出，但 XML 條件下仍有大量歸屬註記，因此不能把所有輸出長度變化都歸因於看法。此次結果沒有顯示保留主觀看法能改善角色歸屬，也不足以斷言它在所有模型上都沒用。

發言者標示只補上引文歸屬，沒有用 LLM 改寫第三人稱摘要，也沒有把人物指控或主觀推測轉成客觀事實。原文完整保留。對照中只見有限改善；考慮目前模型反覆沿用相同敘事，已停止追加呼叫，沒有再跑多局直到偶然得到好結果。這批實驗不是完整遊戲品質評分。

當時補強了相同單一指引在 system 與當前任務資料中的一致性（現已改為只在 user 尾端提供 turn_guidance），以及封存結局的程式測試。這些測試確認資料與流程，不宣稱語意改善。 另外用假玩家 seed 707 跑完六個一般回合，該種子產生四次追問機會，前兩個結局只顯示封存、最後一次共同揭露；這是無 API 的流程驗證，不是故事品質測試。抽選計畫可重算驗證、讀檔不重抽，尚未揭露的結局及其歸屬註記不進入公開上下文；磁碟寫入失敗時也不提前揭露。

實驗請求、原始回應、結果與 probe 原始碼在忽略版控的 `.tmp/narrative-20261211/`，含本人私有資料，勿當公開故事分享。若想先降低輸出契約負擔，可在自己的劇本明設 private_views: false；若要測基調，再單獨加入 tones，避免一次改多項而看不出原因。

## 私有診斷日誌

遇到 empty_text 等錯誤，單靠 token 用量與錯誤名稱無法知道模型真正回了什麼。可從原存檔恢復並啟用診斷，不需要重開遊戲：

```powershell
go run ./cmd/katha resume -save saves/local-direct.json -debug
```

-debug 會自動建立唯一的新檔名並在畫面顯示路徑。若要指定位置：

```powershell
go run ./cmd/katha resume -save saves/local-direct.json -debug-log logs/local-direct-01.jsonl
```

new 同樣支援這兩個參數；指定 -debug-log 即啟用，不必另外加 -debug。自訂檔名必須尚未存在，不會附加或覆寫舊檔，也不可與存檔、匯出或輸入 YAML 使用同一路徑。resume 不會繼承上一次的 debug 開關，每次執行請重新指定。未開啟時不建立日誌。

每行是一個獨立 JSON 事件，含 UTC 時間、event、data。model 事件包含 invocation（本次 Act 編號）、revision、player_id、phase、attempt，能分辨同回合手動 retry 與自動格式補正：

- request：實際送出的 system／user 提示及有效生成參數。
- http：供應商送出的 JSON body 與回應 body、HTTP status；可查看 finish_reason，或 provider 在解析前已拒絕的內容。單個 HTTP body 最多記錄 2 MiB，超過會標示 truncated。
- response：提供給遊戲解析器的原始 Content、tokens、耗時及供應商錯誤。
- validation：解析出的 action／text 候選、是否通過及錯誤 code，例如 empty_text。
- operation_result：模型操作最後是否通過；這還不是存檔成功，需看後續 submit／committed。寫入失敗會有 save_failed，直接提交遭拒則有 submit_rejected。

同一 invocation 的 attempt=2、purpose=format_repair 是原有的一次格式補正，不是 debug 額外呼叫。歸屬註記過濾另有合計 memory_warning；model 的 memory_rejection 事件逐筆記錄候選註記、code 與原因，例如 relation_not_in_evidence、evidence_not_in_source、question_source、unnamed_associated_player。這些拒絕不阻擋合法正文，也不另呼叫模型補正註記。原始 body 用字串保存，即使回應不是合法 JSON 仍可記錄；查閱時需先解析外層 JSONL。

例如只查看模型原始文字與驗證錯誤：

```powershell
Get-Content logs/local-direct-01.jsonl | ForEach-Object {
  $traceEntry = $_ | ConvertFrom-Json
  if ($traceEntry.event -eq 'model' -and $traceEntry.data.kind -eq 'response') {
    $traceEntry.data.response.Content
  }
  if ($traceEntry.event -eq 'model' -and $traceEntry.data.kind -eq 'validation' -and $traceEntry.data.status -eq 'failed') {
    $traceEntry.data | ConvertTo-Json -Depth 12
  }
}
```

日誌是私有除錯資料：包含每個被呼叫角色的初始問答、目標、看法與未揭露結局，不可當公開故事或其他玩家上下文。程式不擷取認證 headers 或端點 URL，並遮罩本局使用的已知 API 金鑰；使用者寫在故事或提示中的其他敏感內容仍會被記錄。預設 logs/ 不受版控，自訂到其他位置時需自行確認忽略規則。

寫入失敗時警告一次並停用後續記錄，遊戲繼續；不為補日誌重送 API、不改變重試規則。程式只記錄啟用後的執行，不能還原上次未記錄的原始回答。診斷模式不會修正 empty_text 本身，需根據實際 response 與 validation 判斷原因。

## 追問漏 text 的診斷與修正

2026-12-11 的實際 debug log 在 revision 4、player-1 的三次呼叫中，都收到完整合法 JSON、finish_reason=stop，action 都是 ask，但完全沒有 text。輸出的 private_views 和 entity_mentions 很長，不代表模型有寫出追問；解析器沒有刪掉或吞掉正文。

當時追問的完整格式範例是 action=pass，且省略 text，另用文字說明可以改為 ask 並補 text。這容易讓模型只改 action、不補欄位。現在完整範例改為 ask＋非空 text；略過仍合法，須 action=pass 並省略 text 或填空字串。

另外，已選擇合法 ask 但正文缺漏或空白時，預設最多額外呼叫一次，明確要求補上一句追問。這個窄範圍補齊不允許改成 pass、不改寫既有合法正文，也不影響一般回答、回應或結局為空時的處理。再次缺漏仍會停在原回合。可用 -format-repair=false 關閉，包括這次補齊；debug 會記錄 initial／format_repair 兩個 attempt，token 用量包含兩次呼叫。

以原回合的唯讀資料重新測試：兩次停用補正、只使用新提示，都一次產生完整 text，例如「如果航線真的偏離了，你會為誰的安全負責？」；另將舊失敗 JSON 人工回放作為第一個輸出，只發出一次實際補齊請求，也得到非空追問。合計三次本地 API 請求，模型回報仍為同一個 Gemma-4-E4B 衍生量化模型。這是漏欄位的定點驗證，不代表敘事品質或所有格式問題都已解決。

原 debug log 與遊戲存檔沒有改寫；唯讀測試程式、請求與回應在忽略版控的 .tmp/ask-fix-20261211/。若舊的 go run 還停在 retry，先輸入 /quit，重新啟動才能載入修正：

```powershell
go run ./cmd/katha resume -save saves/local-direct.json -debug
```


## 固定姓名與提示整理（2026-12-12）

新劇本每個 roles 項目必填 name，與位置標籤 title 分開；姓名由引擎、CLI、Fake 與 LLM 建角流程共同遵守。sample 與生成 preset 都提供固定姓名。缺少姓名的 YAML 必須補齊才能開新局；舊存檔保留原劇本、姓名與已接受故事，未完成建角的舊局維持舊取名流程。

完整當回合任務只放在 user JSON 尾端 turn_guidance。system 前段是共用規則及輸出契約，後段才是動態階段範例；XML 格式使用 rules、output_contract 與 phase_example，不再重複 current_turn。追問維持唯一方向，沒有影響本人決定且符合方向的問題就 pass；reply 使用角色視角表述。關係註記要求最短完整原文片語，配合正反例，沒有新增 6 字硬限制。

驗收需同時觀察有效關係是否保留、無效引用是否拒絕，不能只看 warning 歸零。固定前綴與去重可由請求結構確認，cache 命中率、token 用量與延遲仍須以相同情境的新模型 log 比較，不能由既有 miss 總量直接判定改善。
