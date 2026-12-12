# 劇本 v1 撰寫指南

劇本定義世界觀、角色位置、問題卡、故事階段與結局。模型與真人控制方式放在開局參數，性格可用獨立性格池。從 [完整可執行範例](examples/scenario.yaml) 複製到 `userdata/scenarios/my-story.yaml` 再修改，不要把個人劇本放進 docs/examples。

## 先完成最短可玩版本

1. 用 premise 寫出共同處境，給所有人相同的公開起點。
2. 用 focus 指出故事核心人物／事物，例如船長、女王或即將關閉的城市。
3. 決定內容能容納的人數範圍，提供至少 max 個不同角色位置。
4. 每個角色填固定 name、公開背景與一到三個私有引導問題。姓名由程式帶入，不要在 prompts 再問一次。
5. 寫六張左右、能讓玩家創作關係與選擇的問題卡。
6. 先用一或兩階段與固定回合結局。能玩完後再試隨機結局卡。
7. validate，跑一場假玩家流程，再用真人／LLM 試玩問題是否能接續故事。

```powershell
go run ./cmd/katha validate -scenario userdata/scenarios/my-story.yaml -players 3
go run ./cmd/katha new -scenario userdata/scenarios/my-story.yaml -players 3 -backend fake -human-seat 0 -auto-advance -save saves/test.json
```

## 檔案與必填欄位

使用 UTF-8 YAML，以空白縮排、單份文件，上限 4 MiB。未知欄位、重複鍵、多份文件會被拒絕。解析錯誤提供 YAML 行號；語意錯誤提供欄位路徑，例如 stages[0].deck[1]。

| 欄位 | 規則與意義 |
| --- | --- |
| schema_version | 必須為 1 |
| id | 非空，劇本識別名稱，建議英文與底線 |
| version | 非空版本字串，建議寫成 "1.0"；改題目或規則時也更新 |
| title | 非空標題 |
| premise | 非空，所有玩家共同知道的公開世界觀 |
| focus | 選填，核心人物／事物名稱，供角色形成主觀看法 |
| players.min / max | 整數，2 <= min <= max；只是劇本範圍，本局人數用 -players 決定 |
| roles | 至少 max 筆不同角色位置 |
| cards | 題卡定義，至少能滿足各階段實際消耗數 |
| stages | 至少一個階段，依陣列順序進行 |
| ending | 結局種類、觸發條件及最終問題 |

## 角色位置與私有初始問答

```yaml
roles:
  - id: debtor
    name: 林海生
    title: 曾受船長恩惠的人
    public_facts: 艙務員，穿著深藍工作服，負責整理甲板與搬運物資。
    prompts:
      - 船長曾替你做過什麼？
      - 你現在怎麼看待船長？你仍願意同行的原因是什麼？
```

id 必須非空且唯一；name 是必填非空的固定個人姓名，AI 與真人都不能在建角時改名；title 非空，仍是角色位置標籤；public_facts 可省略，描述所有玩家可見的外表、工作崗位、裝備等客觀事實；內在性格、價值觀、恐懼與情感傾向放在獨立 persona.description；prompts 至少一題，每題非空。別替其他角色決定無法改變的經歷。玩家只回答引導問題、私有目標與底線，姓名由程式依角色帶入。LLM 的 character 輸出提供 answers、goal、boundary，不需 name；不同姓名會被拒絕。

角色位置與未指定的角色分配會在開局時隨機決定，發言順序另作隨機。public_facts 和姓名對所有人公開，LLM 的 players 名單、CLI 建角結果及公開故事匯出都會包含這些事實。title 是分配角色時的標籤；若職位需要共同可見，請明寫在 public_facts。prompts、初始答案與 persona 仍只給本人，其他人不知道問過哪些初始問題。

新局會檢查每個 roles[].name，缺少時回報 roles[index].name；舊劇本須先補齊姓名。舊存檔使用自己的劇本快照與原姓名，重播不改名；尚未完成建角且沒有固定姓名的舊存檔仍使用原有取名流程。

舊欄位 background 僅供相容舊劇本與存檔，仍維持私有，不要用它撰寫新的公開資料。遷移時逐項檢查：客觀外在內容移到 public_facts，內在描寫移到 persona.description；勿直接將含秘密的 background 整段複製成公開資訊。舊存檔保留原劇本快照，修改 YAML 只影響新局。

premise 是公開資料，不要把「只有某角色知道的真相」寫進 premise。若角色後來選擇在一般回答中揭露自己的過去，這段公開發言就會成為其他人可用的資訊。

## 問題卡

```yaml
cards:
  - id: promise
    text: 船長答應過你什麼，而你開始不相信？
    tags: [trust, promise]
  - id: price
    text: 要讓船順利離開，你願意犧牲什麼？
```

每張 id 必須非空且唯一，text 非空。tags 是可選字串陣列，供整理內容，目前不自動啟用抽卡條件。問句可以讓回答者創作事件，但不要把只屬於另一個人的秘密當成已知前提。

新局每個一般回合完成後，只詢問下一順位玩家是否追問。追問最多一次，也可略過；被追問者回應後才完成回合，不再追第二層。問題卡不需要自己描述這段流程。

## 階段與抽卡

```yaml
stages:
  - id: departure
    deck: [promise, price]
    draw: shuffle_without_replacement
    turns: 2
```

| 欄位 | 規則 |
| --- | --- |
| id | 非空，階段間唯一 |
| deck | cards 中已存在的 ID 清單；同階段與跨階段都不能重複引用同一 ID |
| draw | ordered 或 shuffle_without_replacement |
| turns | 正整數，不超過本階段 deck 的卡數 |

ordered 按 deck 順序，shuffle_without_replacement 在該階段內洗牌。先排好整個階段牌組，再取前 turns 張加入本局實際牌序；其餘卡本局不使用。不同階段的卡不會混洗。相同文字需要使用兩次時，建立兩個不同 ID。

turns 是「一名玩家完成的一次一般回合」，不是全員各回答一次。三個玩家、六回合表示每人通常回答兩次；追問、回應追問與結局回答不增加 turns。階段消耗完指定張數後進入下一階段。

## 固定回合結局

```yaml
ending:
  mode: fixed_turns
  after_turns: 6
  final_question: 船長選擇留在島上。你會留下，還是離開？為什麼？
```

after_turns 必須大於零，不超過所有 stages.turns 總和。完成該一般回合的追問流程後就進入結局；可提早結束，不一定用完所有階段。不要同時設定非零 after_question_cards。

## 後段結局卡

```yaml
ending:
  mode: ending_card
  after_question_cards: 3
  final_question: 船長選擇留在島上。你會留下，還是離開？為什麼？
```

after_question_cards 必須介於 0 與所有 stages.turns 總和減一之間。它是保護前段的題數，不是固定結束回合：先保留這幾張題目，再把一張結局標記隨機插入後方任一邊界，包含整副牌末尾。

以六題、保護三題為例，可能完成 3、4、5 或 6 回合後結束。設為 0 時，結局可能在角色建立後立即觸發。結局標記不消耗一般回合。不要同時設定非零 after_turns。

兩種結局都需要非空 final_question。觸發後，每名玩家依本局發言順序回答一次，不再追問，然後完成遊戲並匯出故事。

## 人數、回合與性格的關係

players.min/max 由劇本作者決定，因為內容與角色位置有實際容量。本局要玩幾人、哪個座位由真人控制，則用 -players／-human-seat，不寫入劇本。獨立性格池的筆數不限制劇本人數，性格也不需要對應固定角色。

LLM 的安全上限是開局參數 -max-turns，預設 24，不是這份劇本的結局條件。如果兩者不相容，validate／開局會報錯，不會偷偷改變結局。

## 驗證、修改及不支援的規則

開局前會檢查格式版本、唯一 ID、角色容量、題目空白、題卡引用、重複引用、抽卡種類、牌數與結局是否可達。先按錯誤的欄位路徑修正，再執行 validate。

劇本在開局時保存快照、雜湊及實際牌序；修改原檔只影響新局。既有遊戲請 resume，不要修改完整存檔來強行套用新劇本。舊局維持其原有回合規則。

目前支援的是有限流程配置，不執行 YAML 內的程式碼；沒有任意條件腳本、投票、數值資源消耗、卡片特效或自訂玩家行動。需要新機制時，應先擴充規則核心與格式版本，再由文件說明。

## 公開人物與物件的關聯

可在角色位置設定 public_entities，將已公開的外在資訊登錄成結構資料：

```yaml
roles:
  - id: navigator
    name: 簡若舟
    title: 領航員
    public_facts: 領航員，隨身攜帶航圖筒。
    public_entities:
      - name: 航圖筒
        kind: object
        relation: 攜帶
    prompts:
      - 這趟你必須帶回誰或什麼？
```

public_entities 可省略，每個角色最多 16 筆；name、relation 必須非空且直接出現在該角色的 public_facts 中，kind 只接受 person 或 object，同一角色內的 kind＋name 不可重複。分配角色後，程式自動關聯該玩家 ID。若這是秘密親人或隱藏物品，不能寫在此處；應由初始私有問答建立，等角色真的公開說出才有機會登錄。

遊戲中，LLM 可用 entity_mentions 附上公開人物／物件記錄。relation 應逐字摘錄最短完整的關係片語，不寫整句動機、交易條件或事件摘要；目前仍保留 120 字驗證上限，沒有新增 6 字硬限制。僅提及核心人物或描述其行動不足以建立玩家關係；明確公開的關係仍可記錄。每筆包含 name、kind、player_id、relation、evidence、source_revision；name 和 relation 都須直接出現在 evidence，evidence 必須是對應公開發言的連續原文。每次最多八筆，可為空。若關聯玩家不是原句發言者，引用還須直接包含該玩家的公開姓名或 ID；否則不接受把第一人稱原句改掛到另一位玩家名下。來源可為本次公開陳述或先前的公開陳述，但不能是建角問答、追問、略過、私有看法或未來回合。有效記錄與操作一起通過驗證、存檔；不另呼叫抽取模型。之後的 LLM 也可引用真人或其他玩家先前已公開的原句，不需要讀取對方的私有資料。

public_entity_ledger 是給模型閱讀的來源清單，與模型輸出的 entity_mentions 分開。speaker_id 是原句發言者，player_id 是被記錄的關聯玩家，兩者不一定相同。relation 是關聯，不一定表示所有權，例如同一人物可能同時是甲的親人、乙想救的人。同名項與多位玩家有關時標示 multiple_players，保留每項來源，不直接判定誰對誰錯、不讓新說法自動覆蓋舊說法。名字比對目前使用 kind＋完整名稱，沒有自動別名合併或物件轉移裁定。

模型附帶的註記若缺乏有效公開來源或格式不合法，會被丟棄並在 CLI 顯示警告，合法正文保留，不為這類註記額外重試；規則核心仍拒絕任何試圖直接提交的無效註記。欄位型別錯誤造成整個 JSON 無法解析時，仍適用原有的一次格式補正。

驗證能確認來源與格式，不能證明模型抽出的關聯一定符合原意。原文證據保留下來供核對；不把這份清單當成全知、不可反駁的世界真相。公開故事匯出會附上清單與來源，初始目標與底線不會因此公開。

## 回合敘事選項 play

play 不依賴模型供應商；省略時，新局採以下預設。所有抽選用獨立的遊戲種子亂數流，在初次存檔時建立整局計畫；模型只收到當前回合的指引，不收到未來計畫。失敗重試、存檔失敗重存、resume 都不重抽。

```yaml
play:
  follow_up_probability: 0.5
  connections: [core, core, other_player, history, direct, direct]
  tones: []
  private_views: true
  prompt_format: xml
  history_format: attributed
```

| 欄位 | 可用值與行為 |
| --- | --- |
| follow_up_probability | 0～1，預設 0.5；0 完全跳過追問，1 每次給追問機會 |
| connections | core、other_player、history、direct；每個一般回答只抽一項，重複項目增加權重；空或省略使用預設清單 |
| tones | light、gray、shadow；空或省略不抽基調，重複項目增加權重 |
| private_views | true 保留每回合主觀看法，false 不讀取、不要求輸出、不更新這份記錄；初始問答、目標與底線仍保留 |
| prompt_format | xml 或 plain；改變 system 提示的分區，資料輸入仍是 JSON |
| history_format | attributed 明示每段引文的第一人稱指向誰，raw 省略額外標示；兩者都保留原文與發言者 ID |

追問機會統一適用真人與 AI，仍由下一順位玩家獲得，最多一次，且都可以略過。未抽中時不呼叫追問玩家、不要求提交 pass。觸發時只給一種方向：質疑動機、揭露代價、檢視公開矛盾；沒有矛盾可問取捨，不強迫指控。機率控制的是機會數量，不保證每個問句都有價值。

連結優先序是回答題目、遵守自身處境與既有事實，最後才嘗試抽中的方向；不合適可直接回答。第一個一般回合沒有前文可接，若抽到 history，計畫會固定改成 direct；只有一名玩家時 other_player 也改成 direct。

基調只在一般回答提供，追問、回應與結局不另抽。啟用 tones 後，後一回合有 60% 機率延續上一段，其餘重新依清單抽選，減少每段情緒跳換。light 可以讓犧牲帶有溫暖，但不能消除代價；shadow 不代表角色必須變壞；抽到的基調若不合題目，可以降低強度。

建議先只改一項設定試玩，例如關閉主觀看法時先保持其他選項不變；之後再啟用 tones: [light, gray, shadow]。這些設定是可控的演繹指引，沒有自動判定故事是否精彩，也不為文風額外重試。XML 是排版分區，不是權限或知識隔離機制。

## 結局封存與共同揭露

新局的最終回答會依序生成、保存，但在所有人提交前不給其他玩家讀取。CLI 只顯示已封存；resume、提前 export 與模型的公開歸屬清單也不包含未揭露結局。全部提交後，CLI 與匯出一次揭露所有回答。各人的共同故事固定在最終問答前，仍可讀自己的私有角色資料。

完整 JSON 存檔仍包含封存回答，供中斷恢復使用；它是本機管理資料，不能直接當玩家公開上下文。舊存檔保留原有的追問和結局揭露規則，不在 resume 時自動加入新抽選或封存；若要使用這套流程，請開新局。
