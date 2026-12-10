# 劇本 v1 撰寫指南

劇本定義世界觀、角色位置、問題卡、故事階段與結局。模型與真人控制方式放在開局參數，性格可用獨立性格池。從 [完整可執行範例](examples/scenario.yaml) 複製到 `userdata/scenarios/my-story.yaml` 再修改，不要把個人劇本放進 docs/examples。

## 先完成最短可玩版本

1. 用 premise 寫出共同處境，給所有人相同的公開起點。
2. 用 focus 指出故事核心人物／事物，例如船長、女王或即將關閉的城市。
3. 決定內容能容納的人數範圍，提供至少 max 個不同角色位置。
4. 每個角色給一段基本背景與一到三個引導問題。姓名由程式另問，不要再問一次。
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
    title: 曾受船長恩惠的人
    public_facts: 艙務員，穿著深藍工作服，負責整理甲板與搬運物資。
    prompts:
      - 船長曾替你做過什麼？
      - 你現在怎麼看待船長？你仍願意同行的原因是什麼？
```

id 必須非空且唯一；title 非空；public_facts 可省略，描述所有玩家可見的外表、工作崗位、裝備等客觀事實；內在性格、價值觀、恐懼與情感傾向放在獨立 persona.description；prompts 至少一題，每題非空。別替其他角色決定無法改變的經歷。玩家會自行回答姓名及所有引導問題，才算完成一次角色建立。

角色位置與未指定的角色分配會在開局時隨機決定，發言順序另作隨機。public_facts 和姓名對所有人公開，LLM 的 players 名單、CLI 建角結果及公開故事匯出都會包含這些事實。title 是分配角色時的標籤；若職位需要共同可見，請明寫在 public_facts。prompts、初始答案與 persona 仍只給本人，其他人不知道問過哪些初始問題。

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
