# 劇本格式 v1

使用 UTF-8 YAML，單一文件，上限 4 MiB。未知欄位與重複鍵會被拒絕；解析錯誤含 YAML 行號，語意錯誤含欄位路徑，例如 `stages[0].deck[1]`。不執行劇本中的程式碼。

| 欄位 | 規則 |
| --- | --- |
| schema_version | 必須為 1 |
| id / version / title / premise | 非空字串；版本建議加引號 |
| focus | 選填，故事核心人物或事物的名稱，例如船長 |
| players.min / max | `2 <= min <= max`；每局最多一名真人 |
| roles | 數量至少為 max；ID 唯一，title 非空，prompts 至少一題且每題非空 |
| roles[].background | 選填，該角色自己的基本立場或背景，不提供給其他玩家 |
| cards | ID 唯一且非空；text 非空；tags 為選用字串陣列 |
| stages | 至少一階段；ID 唯一；依陣列順序進行 |
| stages[].deck | 引用已定義卡牌 ID；同階段及跨階段不得重複引用 |
| stages[].draw | `ordered` 或 `shuffle_without_replacement` |
| stages[].turns | 正整數，不大於該階段 deck 長度 |
| ending.final_question | 非空字串 |

`turns` 為單一玩家完成的一般回合數，追問、補充與結局回答不增加計數。每個階段先排序／洗牌，再取前 turns 張加入本局實際牌序；未取到的題卡本局不使用。不同階段可放置相同文字，但需要不同卡牌 ID。

## 固定回合結局

```yaml
ending:
  mode: fixed_turns
  after_turns: 6
  final_question: 你會留下，還是離開？為什麼？
```

after_turns 必須大於零，且不大於所有階段 turns 總和。完成該回合的追問流程後進入結局，不再抽下一題。after_question_cards 應省略或為零。

## 後段結局卡

```yaml
ending:
  mode: ending_card
  after_question_cards: 3
  final_question: 你會留下，還是離開？為什麼？
```

after_question_cards 是保護前段題目的張數，必須介於零與總 turns 減一之間。引擎把一個結局標記隨機插入該前段之後的任一邊界，包括整副牌最後。以六題、保護三題為例，結局會在第 3、4、5 或 6 個一般回合完成後出現。

結局標記不占一般回合。after_turns 應省略或為零。實際插入位置、各階段洗牌與取牌只在開局時計算一次；相同種子及相同實作可重現牌序，但無法重現 LLM 文字。

## 核心介面

`View` 提供當前座位的角色提示、問題與允許操作。`Snapshot` 包含全部角色私有資料、操作紀錄及未抽牌序，是內部存檔資料，不能直接送給前端或 LLM。玩家上下文必須經過篩選：只取自己的初始問答與背景，其他角色只保留名字及公開發言。

姓名由專用欄位收集，prompts 不要再詢問姓名。可在 prompts 中引導角色形成對 focus 的主觀看法，搭配 background 建立角色基礎；這些初始答案預設私有，日後選擇公開說出的內容才會成為其他玩家可知的紀錄。

命令必須指定 ID、Revision、PlayerID 與 Action。建立角色時提交姓名及逐題答案，其餘發言提交 Text。略過只允許在追問階段，且 Text 必須為空。已接受操作記錄卡牌、階段、玩家、命令 ID 與正文；拒絕的操作不推進狀態。

`game.Restore(scenario, state)` 可從經驗證的實際牌序與操作紀錄恢復引擎；session 會將劇本快照與狀態保存在具版本的 JSON 中。修改原 YAML 只影響新建遊戲。

本格式沒有任意條件運算、投票、私密資訊或自訂腳本。局長與上下文安全上限留待 LLM 協調功能加入時處理；目前只實作劇本定義的終局條件。
