# 性格池撰寫指南

性格回答「這個人傾向怎麼觀察、表達與選擇」，劇本角色回答「這個人在故事裡是誰」。同一性格可以用在船員、使者或守衛，也可交給真人或不同 LLM 供應商演繹。

## 完整格式

```yaml
schema_version: 1
personas:
  - id: observant
    title: 謹慎的觀察者
    description: >-
      習慣觀察具體細節，以證據形成判斷，不輕易承認恐懼。
      遇到新證據時可以改變看法。
  - id: empathetic
    title: 重視關係的人
    description: >-
      重視人與人的關係，願意表達感受，但不因此知道別人的秘密。
      動機可以隨經歷逐步浮現。
```

[三種性格的完整範例](examples/personas.yaml) 可複製到 `personas/my-personas.yaml`。資料上限 64 KiB，UTF-8、單份文件；未知欄位與重複鍵會被拒絕。

| 欄位 | 規則 |
| --- | --- |
| schema_version | 必填，1 |
| personas | 至少一筆 |
| personas[].id | 非空，池中唯一，建議穩定的英文識別名稱 |
| personas[].title | 非空，給本人閱讀的性格名稱 |
| personas[].description | 非空，自然語言的傾向、表達方式或價值觀 |

沒有固定玩家數，也不寫玩家 ID、角色 ID、backend、模型或真人標記。兩筆性格仍可提供給五名玩家；每一輪池子先洗牌，不重複抽到全部之後才重新洗牌使用。

## 使用

```powershell
go run ./cmd/katha validate -personas personas/my-personas.yaml
go run ./cmd/katha new -scenario scenarios/my-story.yaml -config configs/my-llm.yaml -personas personas/my-personas.yaml -players 3 -human-seat 1 -save saves/game.json
```

真人與 AI 都會分配性格。真人在建立角色與恢復自己的角色時可看到自己的性格；LLM 收到的是自己的 own_persona。其他玩家不直接看到這份資料，只能從公開發言形成主觀印象。

省略 -personas 時，不強制指定額外性格；玩家依角色背景、初始問答及後續選擇形成個性。相同 seed、相同性格池與相同座位數可重現分配。改變 LLM 供應商或把某座位改為真人，不會改變性格分配；改變池內容或人數則可能改變。

## 如何寫得好用

- 描述傾向並留下改變空間，例如「通常先找證據，但可能為重視的人冒險」。
- 加入取捨比只列形容詞更有幫助，例如「重視承諾，但害怕自己再次失敗」。
- 將具體往事放在劇本背景或玩家初始答案。不要在可重用性格中寫「你曾害死船長的弟弟」。
- 不要賦予全知或讀心能力，也不要寫「知道其他人的所有秘密」。這與知識隔離衝突。
- 不要把 API 指令、格式要求或模型名稱寫進 description。輸出契約由程式負責。

性格不是永久鎖定的主觀看法。LLM 仍會在每次發言前，依公開證據更新對核心人物與他人的看法。性格是看待事件的基礎，不要求無論發生什麼都作同一個決定。

## 修改與保存

已分配的性格是遊戲資料，保存在各座位的 Persona 中，不綁在 LLM profile。修改原性格池只影響新局。公開故事匯出不包含性格原文；完整內部存檔仍包含它，因此不要把整份存檔直接提供給其他玩家。
