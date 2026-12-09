# docs/deployment

> Level/parent: ../AGENTS.md

## 成員清單
server-deployment-ai-prompt.md: AJO 與共用伺服器部署、端口、frpc、nginx、Supervisor、Docker 與驗收指引。
oss-cdn-letsencrypt-renewal-prompt.md: OSS CDN Let's Encrypt 憑證續期與 HTTPS 驗證指引。

## 架構決策
- 部署文件是高風險操作入口；執行前必須先讀相關部署 prompt，再 SSH 查看現有伺服器配置。
- 不新增與當前部署無關的服務、目錄、反代、端口或自動化；維持已有服務穩定優先。
- AJO 部署以 `docs/deployment/server-deployment-ai-prompt.md` 和根目錄部署腳本為準；不得依賴舊 `doc copy` 路徑作為最新來源。
- AJO Redis 與 PostgreSQL 由同一份伺服器 Docker Compose 管理，只綁定應用伺服器 `127.0.0.1`；Redis 只保存可重建快取，不配置持久化 volume。
- POS 大廈與單位共用目錄使用 Redis 快取 5 分鐘；部署環境以 `POS_DIRECTORY_CACHE_TTL` 控制，會員權限、綁定、目前物業及 relay token 不得進入共用快取。
- iSmart 意見提供及維修個案的提交、列表與詳情使用獨立 `ISMART_SERVICE_CASE_API_BASE_URL`，目前指向 `clouddev`。iSmart 副戶列表、授權與撤銷使用獨立 `ISMART_SUBACCOUNT_API_BASE_URL`，目前暫時指向生產 iSmart。
- iSmart 副戶檢查、註冊、授權與撤銷必須全部使用生產 `https://ismart.ajoliving.com/api/v1/integration`，不得讓註冊與 grant 分別落到 production 和 clouddev。
- AJO 測試環境使用 `test.ajoliving.skylinedances.com` 單一同源入口、獨立目錄、Supervisor、Docker Compose project、PostgreSQL volume、Redis 與密鑰；測試庫只可透過顯式確認由生產邏輯快照重建。
- 測試環境目前公開直接訪問並保持 `noindex`；`noindex` 不等同存取控制。外部服務預設沿用生產配置，只有產品明確指定的接口才隔離；測試資料庫、Redis、JWT 與加密密鑰維持獨立。
- 生產快照恢復至測試庫後，保留的應用密文必須使用測試獨立 `ENCRYPTION_KEY` 重加密；工具不得輸出明文或密鑰，且不得修改生產資料庫。
- 測試部署每次從生產 `.env` 重新繼承外部服務配置，並只覆蓋測試站本地運行配置及回調域名，避免殘留歷史 mock 或不可用地址。
- 測試發布只有在新增 `ajoliving-test-web` FRP 路由時才重啟共用 `frpc`；既有路由不變時不得因一般發布重啟其他站點共用的穿透程序。
- 生產 `.env` 是測試部署的郵件配置繼承來源；生產發布預設保留已有 SMTP 欄位，只補缺失欄位。郵件維護只定點修改已授權的必要欄位，不整份覆蓋配置、不順帶發布程式碼；分別核對兩套實際程序環境與 SMTP，只重啟有變更的服務。2026-10-09 後續授權已涵蓋生產及測試，兩套 `SMTP_USERNAME` 與 `SMTP_FROM` 已一致。
- 郵件驗證中 `AUTH 235`、`MAIL FROM 250` 不等同真實投遞；完整 `SMTP DATA` 結束後的 `250` 只代表服務商接受，收件箱送達須由收件方確認。缺失最終回應時不得盲目重發，文檔不得保存真實郵箱或憑據。
- OSS CDN 媒體域名使用網關 `acme.sh` 的 `dns_ali` 自動簽發及 `ali_cdn` 自動部署；域名續期不得退回無法自動執行的 certbot manual DNS 流程。
- 部署類變更必須回報運行時真相、產品效果、風險、決策點與驗證狀態，不輸出大段命令日誌。

## 變更日誌
2026-12-09: 測試前端 `20261209-weather-nav-v2` 基於後續門鈴管理 release 重新合併首頁天氣與大廈側欄修正；線上資源、大廈 182 項模擬驗收及健康檢查通過。
2026-12-09: 測試前端 release `20261209-weather-nav` 移除我的大廈天氣與待跟進摘要，天氣預報顯示於網站首頁；保留智能門鈴及原版本，未重啟後端，前端建置、相關測試、大廈佈局及公網健康檢查通過。
2026-11-23: 測試 release `20261123-home-life-ui` 統一生活提示右側查詢入口；41 項測試、建置、八組雙語真實公開 API 版面及健康驗證通過，測試資料與舊版本保留，生產及共用 FRP 未變。
2026-11-23: 測試 release `20261123-home-four-1355` 將首頁優惠增至四項；41 項測試、建置及八組雙語真實 API 版面驗證通過，保留測試資料庫及舊版本，生產及共用 FRP 未變。
2026-11-23: 測試 release `20261123-home-cards-1350` 發布共用商品卡及首頁工具列移除；41 項測試、建置、四組真實公開 API 瀏覽器檢查及健康驗證通過，資料庫與舊 release 保留，生產及共用 FRP 未變。
2026-11-23: 測試 release `20261123-cctv-0b2ed9a` 發布監控錯誤顯示修正；健康與產物校驗通過，未驗證真實攝影機播放。
2026-11-20: 城市儀表板上線四個欄目直達連結；測試 release `20261120-home-links-dc50ff5` 接入入口並完成雙視口及健康驗證。
2026-11-20: 測試 release `20261120-home-community-final` 驗證三個公開參考屋苑、四種寬度及兩組 24 並發唯讀請求；保留資料庫與歷史版本，生產及共用 FRP 未變。
2026-11-20: 測試 release `20261120-home-environment-31990` 發布首頁社區環境，通過健康及真實訪客天氣驗證，保留測試庫與舊 release；生產及共用 FRP 不變。
2026-11-19: 測試 release `20261119-home-1738bef` 從 `testMain` 首頁提交 `1738bef` 的獨立快照發布，保留資料庫及全部舊 release；建置、健康、readiness、資料服務、noindex 與四組線上資源瀏覽器驗證通過，生產版本、環境、二進制及 PID、共用 FRP 配置及 PID 未變。
2026-11-11: 測試 release `20261111103516-test-71493` 發布目前工作區前後端，保留測試資料庫及舊 release；建置、健康、資料服務與 noindex 通過，生產後端及共用 frpc 未重啟。
2026-11-11: 測試 release `20261111051947-test-18781` 發布 `testMain` 提交 `bd82b8b`，保留測試資料庫與舊 release；前後端建置、首頁、health、readiness 及資料服務通過，生產後端與共用 frpc 未重啟。
2026-11-05: AJO iCCTV 播放依賴網關 Nginx `/opi/` 反向代理；上游目前只接受 `channel...` 或 `playback_...`，`public-cameras` 返回的 `HKI_MAIN` 等命名通道會觸發 `Invalid stream path`。修復前須核實實際通道映射，且不得未經確認修改或重部署 OrangePi 服務。
2026-10-29: 測試 release `20261029110314-test-90661` 發布大廈手機內容適配、保留橫向選項卡、超市詳情中性底色與手機快捷篩選箭頭間距；保留測試資料庫、獨立密鑰及舊 release。243 項前端測試、Go 測試、建置、公網健康、readiness、資料服務及 `noindex` 通過；已部署資源的大廈 168 項、篩選 24 組與商品詳情雙語六種寬度檢查通過，大廈資料及外部媒體保持模擬。生產版本、環境、二進制、PID 及共用 FRP 配置／PID 未變。
2026-10-20: 測試 release `20261020150156-test-1996` 發布每個物業的解除綁定入口及商品內頁比較字樣清理；保留資料庫和舊 release。31 項相關測試、建置、健康、readiness、資料服務及桌面／手機瀏覽器驗證通過；會員頁以模擬 API 確認不發送解除寫入。生產 release、環境、二進制及 PID、FRP 配置及 PID 未變。
2026-10-20: 測試 release `20261020110722-test-77871` 發布目前工作區與價格情報頁調整，保留測試資料庫及全部舊 release；健康、readiness、Nginx、PostgreSQL 與 Redis 通過。生產 release、二進制、環境檔及程序未改，FRP 配置與 PID 未改；測試部署腳本改為僅新增路由時重啟 `frpc`。
2026-10-10: 明確 iSmart 副戶檢查、註冊、授權與撤銷統一走生產接口；服務個案仍維持獨立 `clouddev`。
2026-10-10: 發布廣告管理彈窗至生產 release `20261010042129-55503` 與測試 release `20261010041907-test-54210`；電腦端保留用途按鈕，手機端改為下拉框，預覽顯示廣告用途名稱。生產建立並校驗 PostgreSQL 備份，未恢復資料庫或修改網絡配置；測試保留既有資料庫，兩套健康、readiness、Supervisor、資料服務與 HTTPS 驗證通過。
2026-10-10: 發布廣告管理 Workbench 布局至生產 release `20261010035710-42216` 與測試 release `20261010035443-test-40920`；廣告用途置於表單頂部，預覽固定於右側，獎勵積分與觀看秒數僅保留於看廣告賺積分任務。生產建立並校驗 PostgreSQL 備份，未恢復資料庫、未修改環境或網絡配置；測試保留既有資料庫，兩套健康、readiness、Supervisor、資料服務、HTTPS 及 Nginx 驗證通過。
2026-10-10: 發布廣告管理表單 UI 更新至生產 release `20261010030844-13570` 與測試 release `20261010030802-test-13122`；看廣告賺積分才顯示獎勵積分與觀看秒數，展示廣告改用廣告標題及整理後的媒體上傳布局。生產建立 PostgreSQL 備份並保留資料庫、環境與網絡配置，測試保留既有資料庫，兩套健康、readiness、Supervisor、PostgreSQL、Redis、HTTPS 及 Nginx 驗證通過。
2026-10-10: 記錄 AJO 生產 release `20261010023358-95312` 與測試 release `20261010023945-test-98411` 分環境部署；測試保留既有資料庫並通過服務、資料庫及 HTTPS 驗證。
2026-10-09: 按後續明確授權同步生產及測試的成功 SMTP 配置；只修正生產登入帳號並重啟既有生產後端，兩套運行配置、SMTP、健康及 readiness 驗證通過。測試收件已確認，生產驗證郵件已獲服務商接受；固定生產保留、測試繼承及禁止盲目重發規則。
2026-09-12: 暫時停用 iSmart 個人檔案、大廈資料與通告 Redis 快取，改每次回源；POS 目錄快取維持不變。
2026-09-10: 副戶列表、授權與撤銷改為暫時走生產 `ISMART_SUBACCOUNT_API_BASE_URL`，方便本機驗證住戶授權。
2026-09-10: 記錄 iSmart 副戶列表、授權與撤銷使用獨立 `ISMART_SUBACCOUNT_API_BASE_URL` 指向 `clouddev`，授權前分別核對手機號與電郵的 `user_id`，且不得回退生產接口。
2026-07-08: 建立部署 prompt 目錄記憶，固定部署前讀取與驗證邊界。
2026-07-08: 補充 POS iSmart relay v2 的實際部署鏈路、Supervisor 名稱、端口與驗證規則。
2026-07-08: 補充 AJO 後端 iSmart integration 與 legacy external app API 並存的生產環境變數。
2026-07-16: 補充 AJO Redis 容器、`6382` 本機端口、5 分鐘 iSmart 大廈快取配置與部署驗收命令。
2026-07-16: 記錄生產 Redis 已通過真實會員大廈請求的 miss、寫入、hit、TTL 倒數及會員資料隔離驗證。
2026-07-17: 補充 POS 大廈與單位共用目錄的 5 分鐘 Redis 快取配置及會員資料排除邊界。
2026-07-17: 記錄 release `20260717094836-3321` 已通過 POS 大廈與單位目錄的快取建立、命中、TTL 及回應驗證。
2026-07-17: 明確 `icctv_orangepi_auth_service` 為已部署 OrangePi 設備端保護項目，未獲明確授權不得修改或重新部署。
2026-07-17: 記錄 release `20260717115200-3302` 以 `BACKUP_DB=0` 發布統一帳戶登入，並通過桌面、手機、路由、服務及 HTTPS 驗收。
2026-07-21: 記錄 Client Ticket Board 的 Docker Compose、SQLite volume、AJO Living OSS `tickets/` 前綴、frpc `:20046`、ACME DNS HTTPS 與續期重載設定。
2026-08-03: 記錄 release `20260803075905-18657` 已發布樓盤卡片展示、草稿物業資料唯讀及現有樓盤免費儲存修改；發布前建立資料庫備份，未修改 FRP、SSL、OSS CORS 或生產環境變數，並通過前後端 HTTPS 驗收。
2026-08-03: 記錄 iSmart 服務個案獨立 `clouddev` 測試地址的部署注入規則，其他 iSmart 接口維持生產配置。
2026-08-03: 記錄 release `20260803085144-47125` 已發布 iSmart 服務個案測試環境隔離；專用地址為 `clouddev`，其他 iSmart 地址維持生產環境，並通過前後端 HTTPS、Supervisor、PostgreSQL 及 Redis 驗收。
2026-08-04: 記錄 release `20260804085952-deploy` 已發布樓盤聯絡人資料一致性及當前工作區版本；發布前建立 PostgreSQL 備份，未同步生產 `.env`、FRP 或 OSS CORS，並將 AJO HTTPS 證書續期至 2026-11-02。
2026-08-05: 記錄 release `20260804171519-contact-final` 已分離發布者身份與逐樓盤聯絡資料；發布前建立 PostgreSQL 備份，未同步生產 `.env`、FRP、SSL 或 OSS CORS，並通過真實公開樓盤頁及服務健康驗收。
2026-08-05: 建立 AJO 獨立測試環境、單域名同源 API、受控生產快照、外部副作用隔離、AliDNS ACME 證書及測試發布驗收規則。
2026-08-05: 以 30 天安全 Cookie access gate 取代不穩定的出口 IP 白名單，保持測試站私有訪問且不佔用 AJO Bearer `Authorization` header。
2026-08-07: 按產品決策移除測試站 Cookie access gate，普通測試網址改為公開直接訪問，並保留 `noindex`、獨立運行資源及外部副作用隔離。
2026-08-07: 測試 release `20260807081910-test-92331` 與生產 release `20260807082205-94112` 已同步發布目前工作區；生產先建立並校驗 PostgreSQL 備份，保留環境與網絡配置，兩套前後端及資料服務均通過驗收。
2026-08-07: 測試 release `20260807083354-test-1100` 與生產 release `20260807083705-3047` 已同步發布樓盤詳情容錯修正；相似樓盤失敗不再遮蔽主詳情，生產備份、兩套 HTTPS、服務及瀏覽器驗收均通過。
2026-08-07: 修復測試快照樓盤聯絡密文與獨立測試密鑰不相容；先備份測試庫，再將目標樓盤密文受控重加密，原 Bearer Token 詳情請求已由 `500` 恢復為 `200`，並將流程固化至測試部署腳本。
2026-08-07: 完成 Good Price 商品審核同步：生產庫下架 28 個商品、修正 6 個名稱或品牌，部署每日 CSV 覆蓋規則；AJO 生產 OSS 導入 335 張商品圖片並登記 `media_assets`，測試環境未寫入生產 OSS。
2026-08-10: 發布 Good Price 商品名稱與副標題資料回填，以及 AJO 測試 release `20260810042405-test-48684` 和生產 release `20260810043333-53744`；兩套同源 API 與真實卡片均驗證為「品牌 + 商品名稱」及獨立副標題，生產 PostgreSQL 備份、Supervisor、Redis 與 HTTPS 均正常，未改寫 FRP、SSL 或 OSS CORS。
2026-08-12: 測試環境改為預設沿用生產外部服務配置，只保留資料、快取與身份密鑰隔離；只有產品明確指定的接口才另行隔離。
2026-08-12: 將 `ajoliving.oss.skylinedances.com` 由已過期的 certbot manual DNS 憑證遷移至 `acme.sh + AliDNS + ali_cdn` 自動續期及 CDN 部署；新憑證有效至 2026-11-10，真實圖片及瀏覽器驗收正常。
2026-08-17: 發布 Good Price 尾端規格自動拆分；每日 CSV 保留人工副標題並自動分離重量、容量、尺寸、數量及包裝規格，歷史回填限定最新兩個資料日。發布前 PostgreSQL 與舊二進制均已備份，Supervisor、公開 Good Price API 及 AJO 測試代理驗證正常。
2026-08-18: 測試 release `20260818111641-test-79673` 發布住戶 iSmart 副戶授權更新；保留測試資料庫，測試前後端、同源 HTTPS、Supervisor、PostgreSQL、Redis、FRP 與 `noindex` 驗證正常，生產健康接口維持 `200`。
2026-10-03: 測試 release `20261003162704-test-19964` 發布目前工作區的 iSmart 副戶註冊與授權、臨時密碼郵件、身份證顯示修正及 Good Price 超市情報 UI；保留測試資料庫，`https://test.ajoliving.skylinedances.com/`、`/api/v1/health`、Nginx、`ajoliving_test_server` 與 `frpc` 驗證正常。

[PROTOCOL]: When changing deployment prompts or server-operation instructions, update this map, `../PROMPT_INDEX.md`, and review the deployment references in the parent `../AGENTS.md`.
